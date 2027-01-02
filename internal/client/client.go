// Package client connects to a VirtualFleet server, for the CLI.
package client

import (
	"bufio"
	"bytes"
	"context"
	"crypto/sha256"
	"crypto/subtle"
	"crypto/tls"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"maps"
	"net"
	"net/http"
	"strings"
	"time"

	apiv1 "github.com/DIGYSKY/virtualfleet/internal/api/v1"
	"github.com/DIGYSKY/virtualfleet/internal/version"
)

const (
	basePath    = "/api/v1/"
	dialTimeout = 5 * time.Second
	maxEvent    = 1 << 20 // a line of logs has at most 16 KiB, more once in JSON
)

// userAgent tells the audit log of the server that a request comes from the CLI.
var userAgent = "vfctl/" + version.Version()

// Client is the generated client, plus the event stream and the consoles.
type Client struct {
	apiv1.ClientWithResponsesInterface

	base   string
	http   *http.Client
	header http.Header // who makes the requests
}

// Error is a failure reported by the server.
type Error struct {
	Code    apiv1.ErrorCode
	Message string
	Details map[string]string
}

func (e *Error) Error() string { return e.Message }

// ErrUnreachable means that no server answered.
var ErrUnreachable = errors.New("cannot reach the VirtualFleet server")

// Unix connects through the local socket, which gives every right unless there is a token.
func Unix(path, token string) (*Client, error) {
	var header http.Header
	if token != "" {
		header = http.Header{"Authorization": {"Bearer " + token}}
	}
	return build("http://virtualfleet", &http.Transport{
		DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
			d := net.Dialer{Timeout: dialTimeout}
			return d.DialContext(ctx, "unix", path)
		},
	}, header)
}

// HTTPS connects over the network. With a fingerprint (SHA-256 of the
// certificate, in hexadecimal), that certificate is the only one accepted;
// without it, the system's authorities decide.
func HTTPS(server, token, fingerprint string) (*Client, error) {
	if !strings.HasPrefix(server, "https://") {
		return nil, fmt.Errorf("server %q must start with https://", server)
	}
	config := &tls.Config{MinVersion: tls.VersionTLS13}
	if fingerprint != "" {
		want, err := hex.DecodeString(strings.ReplaceAll(strings.TrimPrefix(strings.ToLower(fingerprint), "sha256:"), ":", ""))
		if err != nil || len(want) != sha256.Size {
			return nil, errors.New("the fingerprint must be a SHA-256 in hexadecimal")
		}
		config.InsecureSkipVerify = true //nolint:gosec // replaced by the exact comparison below
		config.VerifyConnection = func(state tls.ConnectionState) error {
			got := sha256.Sum256(state.PeerCertificates[0].Raw)
			if subtle.ConstantTimeCompare(got[:], want) != 1 {
				return errors.New("the server's certificate does not match the configured fingerprint")
			}
			return nil
		}
	}
	return build(server, &http.Transport{
		Proxy:               http.ProxyFromEnvironment,
		DialContext:         (&net.Dialer{Timeout: dialTimeout}).DialContext,
		TLSClientConfig:     config,
		TLSHandshakeTimeout: dialTimeout,
	}, http.Header{"Authorization": {"Bearer " + token}})
}

func build(server string, transport http.RoundTripper, header http.Header) (*Client, error) {
	return connect(strings.TrimSuffix(server, "/")+basePath, &http.Client{Transport: transport}, header)
}

func connect(base string, with *http.Client, header http.Header) (*Client, error) {
	out := &Client{base: base, http: with, header: header}
	c, err := apiv1.NewClientWithResponses(out.base,
		apiv1.WithHTTPClient(out.http),
		apiv1.WithRequestEditorFn(func(_ context.Context, r *http.Request) error {
			r.Header.Set("User-Agent", userAgent)
			maps.Copy(r.Header, header)
			return nil
		}))
	if err != nil {
		return nil, err
	}
	out.ClientWithResponsesInterface = c
	return out, nil
}

// maxRaw is more than any answer of the API that is not a file.
const maxRaw = 8 << 20

// Raw makes any request to the API. path starts after the root of the API.
func (c *Client) Raw(ctx context.Context, method, path string, body []byte) (status int, answer []byte, err error) {
	req, err := http.NewRequestWithContext(ctx, method, strings.TrimSuffix(c.base, "/")+path, bytes.NewReader(body))
	if err != nil {
		return 0, nil, err
	}
	req.Header.Set("User-Agent", userAgent)
	maps.Copy(req.Header, c.header)
	if len(body) > 0 {
		req.Header.Set("Content-Type", "application/json")
	}
	resp, err := c.http.Do(req)
	if err != nil {
		return 0, nil, Check(err, nil, nil)
	}
	defer func() { _ = resp.Body.Close() }()
	answer, err = io.ReadAll(io.LimitReader(resp.Body, maxRaw))
	return resp.StatusCode, answer, err
}

const logoutTimeout = 5 * time.Second

// LogIn opens a session for an account, on the same server. The caller must end
// it. Neither the token nor the socket may change the password of a person.
func (c *Client) LogIn(ctx context.Context, who apiv1.SessionOpen) (*Client, func(), error) {
	nobody, err := connect(c.base, c.http, nil)
	if err != nil {
		return nil, nil, err
	}
	resp, err := nobody.OpenSessionWithResponse(ctx, who)
	if err != nil {
		return nil, nil, Check(err, nil, nil)
	}
	if err := Check(nil, resp.HTTPResponse, resp.JSONDefault); err != nil {
		return nil, nil, err
	}
	cookies := resp.HTTPResponse.Cookies()
	if len(cookies) == 0 {
		return nil, nil, errors.New("the server gave an unexpected answer")
	}
	in, err := connect(c.base, c.http, http.Header{"Cookie": {cookies[0].Name + "=" + cookies[0].Value}})
	if err != nil {
		return nil, nil, err
	}
	return in, func() {
		ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), logoutTimeout)
		defer cancel()
		_, _ = in.CloseSessionWithResponse(ctx) // else, it expires
	}, nil
}

// Check turns the outcome of a generated call into one error. body is the
// JSONDefault field of the response, nil when the call itself failed.
func Check(err error, resp *http.Response, body *apiv1.Error) error {
	switch {
	case err != nil:
		var netErr *net.OpError
		if errors.As(err, &netErr) && netErr.Op == "dial" {
			return fmt.Errorf("%w: %w", ErrUnreachable, err)
		}
		return err
	case resp.StatusCode < http.StatusBadRequest:
		return nil
	case body != nil && body.Code != "":
		return &Error{Code: body.Code, Message: body.Message, Details: body.Details}
	default:
		return fmt.Errorf("the server answered %s", resp.Status)
	}
}

// Events calls ready once subscribed, then handle for each event. It returns
// nil when ctx ends, or the reason why the stream broke.
func (c *Client) Events(ctx context.Context, ready func(), handle func(apiv1.Event)) error {
	raw, ok := c.ClientWithResponsesInterface.(*apiv1.ClientWithResponses)
	if !ok {
		return errStream
	}
	resp, err := raw.StreamEvents(ctx) //nolint:bodyclose // read closes it
	ended, err := read(resp, err, ready, func(_, _ string, data []byte) error {
		var event apiv1.Event
		if err := json.Unmarshal(data, &event); err != nil {
			return fmt.Errorf("read event: %w", err)
		}
		handle(event)
		return nil
	})
	switch {
	case ctx.Err() != nil:
		return nil //nolint:nilerr // the caller has ended it
	case err == nil && ended:
		return errEnded
	default:
		return err
	}
}

// Logs calls handle for each line of the logs of an instance, from the latest
// ones on. It returns nil when ctx ends, or the reason why the stream broke.
func (c *Client) Logs(ctx context.Context, name string, params apiv1.GetLogsParams, handle func(apiv1.LogLine)) error {
	raw, ok := c.ClientWithResponsesInterface.(*apiv1.ClientWithResponses)
	if !ok {
		return errStream
	}
	params.Follow = true
	resp, err := raw.GetLogs(ctx, name, &params) //nolint:bodyclose // read closes it
	ended, err := read(resp, err, func() {}, func(kind, _ string, data []byte) error {
		var line apiv1.LogLine
		if kind != "log" {
			return nil
		}
		if err := json.Unmarshal(data, &line); err != nil {
			return fmt.Errorf("read the logs: %w", err)
		}
		handle(line)
		return nil
	})
	switch {
	case ctx.Err() != nil:
		return nil //nolint:nilerr // the caller has ended it
	case err == nil && ended:
		return errEnded
	default:
		return err
	}
}

// Download copies all the logs that the engine has kept.
func (c *Client) Download(ctx context.Context, name string, kind apiv1.InstanceType, to io.Writer) error {
	raw, ok := c.ClientWithResponsesInterface.(*apiv1.ClientWithResponses)
	if !ok {
		return errStream
	}
	resp, err := raw.GetLogs(ctx, name, &apiv1.GetLogsParams{Type: kind, Tail: 1, Download: true})
	if err != nil {
		return Check(err, nil, nil)
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		return refused(resp)
	}
	_, err = io.Copy(to, resp.Body)
	return err
}

// DownloadState copies the state of VirtualFleet, encrypted.
func (c *Client) DownloadState(ctx context.Context, to io.Writer) (int64, error) {
	raw, ok := c.ClientWithResponsesInterface.(*apiv1.ClientWithResponses)
	if !ok {
		return 0, errStream
	}
	return download(to, func() (*http.Response, error) { return raw.DownloadState(ctx) })
}

// DownloadExport copies the export of a backup.
func (c *Client) DownloadExport(ctx context.Context, backup string, to io.Writer) (int64, error) {
	raw, ok := c.ClientWithResponsesInterface.(*apiv1.ClientWithResponses)
	if !ok {
		return 0, errStream
	}
	return download(to, func() (*http.Response, error) { return raw.DownloadBackupExport(ctx, backup) })
}

// DownloadFile copies a file of a backup, or a directory in a tar archive.
func (c *Client) DownloadFile(ctx context.Context, backup, path string, to io.Writer) (int64, error) {
	raw, ok := c.ClientWithResponsesInterface.(*apiv1.ClientWithResponses)
	if !ok {
		return 0, errStream
	}
	return download(to, func() (*http.Response, error) {
		return raw.DownloadBackupFile(ctx, backup, &apiv1.DownloadBackupFileParams{Path: path})
	})
}

func download(to io.Writer, ask func() (*http.Response, error)) (int64, error) {
	resp, err := ask()
	if err != nil {
		return 0, Check(err, nil, nil)
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		return 0, refused(resp)
	}
	n, err := io.Copy(to, resp.Body)
	if err != nil {
		return n, fmt.Errorf("the copy was cut: %w", err)
	}
	return n, nil
}

func refused(resp *http.Response) error {
	var body apiv1.Error
	_ = json.NewDecoder(resp.Body).Decode(&body)
	return Check(nil, resp, &body)
}

// ReleaseLog calls handle for each line of the log of a release, after the one
// with the ID last, until the release ends.
func (c *Client) ReleaseLog(ctx context.Context, app string, number int, last string, handle func(id string, line apiv1.LogLine)) error {
	return c.followLog(last, handle, func(raw *apiv1.ClientWithResponses, after apiv1.RequestEditorFn) (*http.Response, error) {
		return raw.GetReleaseLog(ctx, app, number, &apiv1.GetReleaseLogParams{Follow: true}, after)
	})
}

// ScriptLog does the same for a script of a VM.
func (c *Client) ScriptLog(ctx context.Context, vm string, number int, last string, handle func(id string, line apiv1.LogLine)) error {
	return c.followLog(last, handle, func(raw *apiv1.ClientWithResponses, after apiv1.RequestEditorFn) (*http.Response, error) {
		return raw.GetScriptLog(ctx, vm, number, &apiv1.GetScriptLogParams{Follow: true}, after)
	})
}

// ExecutionLog follows the log of an execution of a routine, the same way.
func (c *Client) ExecutionLog(ctx context.Context, routine string, number int, last string, handle func(id string, line apiv1.LogLine)) error {
	return c.followLog(last, handle, func(raw *apiv1.ClientWithResponses, after apiv1.RequestEditorFn) (*http.Response, error) {
		return raw.GetExecutionLog(ctx, routine, number, &apiv1.GetExecutionLogParams{Follow: true}, after)
	})
}

func (c *Client) followLog(last string, handle func(id string, line apiv1.LogLine), ask func(*apiv1.ClientWithResponses, apiv1.RequestEditorFn) (*http.Response, error)) error {
	raw, ok := c.ClientWithResponsesInterface.(*apiv1.ClientWithResponses)
	if !ok {
		return errStream
	}
	after := func(_ context.Context, req *http.Request) error {
		if last != "" {
			req.Header.Set("Last-Event-ID", last)
		}
		return nil
	}
	resp, err := ask(raw, after) //nolint:bodyclose // read closes it
	over := false
	_, err = read(resp, err, func() {}, func(kind, id string, data []byte) error {
		if kind == "end" {
			over = true
		}
		if kind != "log" {
			return nil
		}
		var line apiv1.LogLine
		if err := json.Unmarshal(data, &line); err != nil {
			return fmt.Errorf("read the log: %w", err)
		}
		handle(id, line)
		return nil
	})
	if err == nil && !over {
		err = errEnded
	}
	return err
}

var (
	errStream = errors.New("this client cannot stream")
	errEnded  = errors.New("the event stream ended")
)

// read goes through a stream of events. It says whether the server ended it.
func read(resp *http.Response, err error, ready func(), handle func(kind, id string, data []byte) error) (ended bool, _ error) {
	if err != nil {
		return false, Check(err, nil, nil)
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		return false, refused(resp)
	}
	ready()
	lines := bufio.NewScanner(resp.Body)
	lines.Buffer(nil, maxEvent)
	kind, id := "", ""
	for lines.Scan() {
		switch key, value, _ := strings.Cut(lines.Text(), ": "); key {
		case "event":
			kind, id = value, ""
		case "id":
			id = value
		case "data":
			if err := handle(kind, id, []byte(value)); err != nil {
				return false, err
			}
		}
	}
	return true, lines.Err()
}

// Site is the address of the web interface, empty through the local socket.
func (c *Client) Site() string {
	site := strings.TrimSuffix(c.base, basePath)
	if !strings.HasPrefix(site, "https://") {
		return ""
	}
	return site
}
