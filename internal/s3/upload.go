package s3

import (
	"context"
	"encoding/xml"
	"errors"
	"io/fs"
	"net/http"
	"net/url"
	"strconv"
	"time"
)

const (
	// pieceSize is the one of every piece but the last: some storages want them all
	// alike. Two pieces are in memory at most.
	pieceSize = 64 << 20
	maxPieces = 10_000 // that S3 accepts in one file

	// MaxFile is the biggest file that Create can write.
	MaxFile = pieceSize * maxPieces
)

// Upload writes one file, which only exists once Commit has worked.
type Upload struct {
	ctx    context.Context //nolint:containedctx // an io.Writer has no other way
	c      *Client
	name   string
	size   int // of a piece
	piece  []byte
	id     string // of the upload in pieces, once there is one
	pieces []piece
	going  chan error // the piece that is on its way, nil without one
	failed error
}

type piece struct {
	Number int    `xml:"PartNumber"`
	Tag    string `xml:"ETag"`
}

// Create starts to write a file. Either Commit or Abandon must end it.
func (c *Client) Create(ctx context.Context, name string) *Upload {
	return &Upload{ctx: ctx, c: c, name: name, size: pieceSize}
}

// Write implements io.Writer.
func (u *Upload) Write(p []byte) (int, error) {
	written := 0
	for len(p) > 0 {
		if u.failed != nil {
			return written, u.failed
		}
		n := min(len(p), u.size-len(u.piece))
		u.piece = append(u.piece, p[:n]...)
		p, written = p[n:], written+n
		if len(u.piece) == u.size {
			u.failed = u.flush()
		}
	}
	return written, u.failed
}

// settle waits for the piece that is on its way.
func (u *Upload) settle() error {
	if u.going == nil {
		return nil
	}
	err := <-u.going
	u.going = nil
	return err
}

// flush sends the piece while the next one fills.
func (u *Upload) flush() error {
	if err := u.settle(); err != nil {
		return err
	}
	if u.id == "" {
		var got struct {
			XMLName  xml.Name `xml:"InitiateMultipartUploadResult"`
			UploadID string   `xml:"UploadId"`
		}
		if _, err := u.c.call(u.ctx, request{method: http.MethodPost, name: u.name, query: url.Values{"uploads": {""}}}, &got); err != nil {
			return u.c.noBucket(err)
		}
		u.id = got.UploadID
	}
	number := len(u.pieces) + 1
	if number > maxPieces {
		return invalid("%s is too big for S3: %d GB at most, once compressed", u.name, MaxFile/1_000_000_000)
	}
	data := u.piece
	u.piece = nil
	u.pieces = append(u.pieces, piece{Number: number})
	at := &u.pieces[number-1]
	going := make(chan error, 1)
	u.going = going
	// at stays right: nothing is added to the list before settle.
	go func() {
		header, err := u.c.call(u.ctx, request{
			method: http.MethodPut, name: u.name, body: data, slow: true,
			query: url.Values{"partNumber": {strconv.Itoa(number)}, "uploadId": {u.id}},
		}, nil)
		if err == nil {
			at.Tag = header.Get("ETag")
		}
		going <- err
	}()
	return nil
}

// Commit makes the file exist.
func (u *Upload) Commit(ctx context.Context) error {
	if u.failed != nil {
		return u.failed
	}
	if u.id == "" {
		return u.c.Put(ctx, u.name, u.piece)
	}
	if len(u.piece) > 0 {
		if err := u.flush(); err != nil {
			return err
		}
	}
	if err := u.settle(); err != nil {
		return err
	}
	body, err := xml.Marshal(struct {
		XMLName xml.Name `xml:"CompleteMultipartUpload"`
		Pieces  []piece  `xml:"Part"`
	}{Pieces: u.pieces})
	if err != nil {
		return err
	}
	return u.join(ctx, body)
}

// join asks the storage to put the pieces together. It may say that all is well, then
// change its mind in the answer.
func (u *Upload) join(ctx context.Context, body []byte) error {
	var said struct {
		XMLName xml.Name
		Code    string
		Message string
	}
	_, err := u.c.call(ctx, request{
		method: http.MethodPost, name: u.name, query: url.Values{"uploadId": {u.id}}, body: body, stall: joinStall,
		header: map[string]string{"Content-Type": "application/xml"},
	}, &said)
	if err == nil && said.XMLName.Local == "Error" {
		err = u.c.explain(&refusal{status: http.StatusInternalServerError, code: said.Code, message: said.Message})
	}
	if errors.Is(err, fs.ErrNotExist) { // a first request may have worked, whose answer was lost
		if there, failed := u.c.Has(ctx, u.name); failed == nil && there {
			err = nil
		}
	}
	if err == nil {
		u.id = ""
	}
	return err
}

// Abandon leaves nothing of a file that was not committed.
func (u *Upload) Abandon(ctx context.Context) error {
	_ = u.settle()
	u.piece = nil
	if u.id == "" {
		return nil
	}
	err := u.c.drop(ctx, u.name, u.id)
	u.id = ""
	return err
}

func (c *Client) drop(ctx context.Context, name, id string) error {
	_, err := c.call(ctx, request{method: http.MethodDelete, name: name, query: url.Values{"uploadId": {id}}}, nil)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	return err
}

// Pending is a file whose pieces were never put together. Nothing lists them among the
// files, but they take room.
type Pending struct {
	Name    string
	ID      string
	Started time.Time
}

// Pendings gives those whose name starts like this.
func (c *Client) Pendings(ctx context.Context, start string) ([]Pending, error) {
	var out []Pending
	query := url.Values{"uploads": {""}, "prefix": {c.key(start)}}
	for range maxPages {
		var got struct {
			XMLName xml.Name `xml:"ListMultipartUploadsResult"`
			Upload  []struct {
				Key       string
				UploadID  string `xml:"UploadId"`
				Initiated time.Time
			}
			IsTruncated        bool
			NextKeyMarker      string
			NextUploadIDMarker string `xml:"NextUploadIdMarker"`
		}
		if _, err := c.call(ctx, request{method: http.MethodGet, query: query}, &got); err != nil {
			return nil, c.noBucket(err)
		}
		for _, p := range got.Upload {
			if len(p.Key) >= len(c.key("")) && p.Key[:len(c.key(""))] == c.key("") {
				out = append(out, Pending{p.Key[len(c.key("")):], p.UploadID, p.Initiated})
			}
		}
		if !got.IsTruncated || got.NextKeyMarker == "" {
			return out, nil
		}
		query.Set("key-marker", got.NextKeyMarker)
		query.Set("upload-id-marker", got.NextUploadIDMarker)
	}
	return out, nil
}

// Drop deletes the pieces of a file that will never be.
func (c *Client) Drop(ctx context.Context, p Pending) error { return c.drop(ctx, p.Name, p.ID) }
