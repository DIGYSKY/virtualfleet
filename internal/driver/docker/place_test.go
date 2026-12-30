package docker

import (
	"archive/tar"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

// Docker answers once it has read everything, or as soon as it sees the end of the
// archive: the files are there in both cases.
func TestPlaceWhateverDockerReads(t *testing.T) {
	broken := errors.New("the backup is broken")
	for name, tt := range map[string]struct {
		all    bool // it reads to the end before it answers
		status int
		fill   error
		want   string
	}{
		"to the end":               {all: true, status: http.StatusOK},
		"to the end of the files":  {status: http.StatusOK},
		"then the backup breaks":   {status: http.StatusOK, fill: broken, want: broken.Error()},
		"and refuses at the end":   {all: true, status: http.StatusForbidden, want: "cannot overwrite"},
		"and refuses before it":    {status: http.StatusForbidden, want: "cannot overwrite"},
		"of a backup that is lost": {all: true, status: http.StatusOK, fill: broken, want: broken.Error()},
	} {
		t.Run(name, func(t *testing.T) {
			got := make(chan string, 1)
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.Header().Set("Api-Version", "1.52")
				w.Header().Set("Content-Type", "application/json")
				switch {
				case strings.HasSuffix(r.URL.Path, "/containers/json"):
					_, _ = fmt.Fprint(w, `[{"Id":"c1","Names":["/web"],"State":"running",`+mine+`}]`)
				case r.Method == http.MethodPut:
					files := tar.NewReader(r.Body)
					if h, err := files.Next(); err == nil {
						text, _ := io.ReadAll(files)
						got <- h.Name + " " + string(text)
					}
					_, _ = files.Next()
					if tt.all {
						_, _ = io.Copy(io.Discard, r.Body)
					}
					w.WriteHeader(tt.status)
					if tt.status != http.StatusOK {
						_, _ = fmt.Fprint(w, `{"message":"cannot overwrite"}`)
					}
				case strings.HasSuffix(r.URL.Path, "/containers/create"):
					w.WriteHeader(http.StatusCreated)
					_, _ = fmt.Fprint(w, `{"Id":"made"}`)
				default:
					_, _ = fmt.Fprint(w, `{"Id":"c1","Image":"sha256:1","Mounts":[{"Type":"volume","Name":"data","Destination":"/data"}]}`)
				}
			}))
			t.Cleanup(srv.Close)
			d, err := New("tcp://" + strings.TrimPrefix(srv.URL, "http://"))
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() { _ = d.Close() })

			err = d.Place(t.Context(), web, "/data", func(_ func(string) (bool, error), to io.Writer) error {
				out := tar.NewWriter(to)
				if err := out.WriteHeader(&tar.Header{Name: "a.txt", Typeflag: tar.TypeReg, Mode: 0o600, Size: 3}); err != nil {
					return err
				}
				if _, err := io.WriteString(out, "one"); err != nil {
					return err
				}
				if err := out.Close(); err != nil {
					return err
				}
				if !tt.all {
					time.Sleep(50 * time.Millisecond) // the end of the backup is read once the files are written
				}
				return tt.fill
			})
			if tt.want == "" && err != nil || tt.want != "" && (err == nil || !strings.Contains(err.Error(), tt.want)) {
				t.Errorf("error = %v, want %q", err, tt.want)
			}
			select {
			case file := <-got:
				if file != "a.txt one" {
					t.Errorf("docker got %q", file)
				}
			default:
				t.Error("docker got nothing")
			}
		})
	}
}
