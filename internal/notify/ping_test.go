package notify

import (
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestPing(t *testing.T) {
	status := http.StatusOK
	var method, query, body string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		data, _ := io.ReadAll(r.Body)
		method, query, body = r.Method, r.URL.RawQuery, string(data)
		w.Header().Set("Location", "/elsewhere")
		w.WriteHeader(status)
	}))
	defer server.Close()
	address := server.URL + "/api/push/s3cret?status=up&msg=OK"
	if err := CheckPing(address); err != nil {
		t.Fatal(err)
	}
	// Nothing about the node goes: the address is all there is.
	if err := Ping(t.Context(), address); err != nil || method != http.MethodGet || body != "" || query != "status=up&msg=OK" {
		t.Errorf("%s %q %q %v", method, query, body, err)
	}
	for code, words := range map[int]string{http.StatusNotFound: "refuses the call", http.StatusFound: "redirects"} {
		status = code
		if err := Ping(t.Context(), address); err == nil || strings.Contains(err.Error(), "s3cret") || !strings.Contains(err.Error(), words) {
			t.Errorf("%d: %v", code, err)
		}
	}
	server.Close()
	if err := Ping(t.Context(), address); err == nil || strings.Contains(err.Error(), "s3cret") || !strings.Contains(err.Error(), "does not answer") {
		t.Errorf("closed: %v", err)
	}
	for _, wrong := range []string{"", "ftp://s3cret", "s3cret", "https://"} {
		if err := CheckPing(wrong); err == nil || strings.Contains(err.Error(), "s3cret") {
			t.Errorf("%q: %v", wrong, err)
		}
	}
}
