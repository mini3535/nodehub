package panel

import (
	"compress/gzip"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync/atomic"
	"testing"
)

// Use only the local fixture's trusted test certificate and transport. The
// production connector is separately restricted to public HTTPS endpoints.
func TestSubscriptionHTTPResponses(t *testing.T) {
	var visits atomic.Int32
	ts := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		visits.Add(1)
		if r.Method != "GET" || !strings.HasPrefix(r.UserAgent(), "NodeHub/") || r.Header.Get("Cookie") != "" || r.Header.Get("Authorization") != "" {
			t.Error("unexpected upstream request headers")
		}
		switch r.URL.Path {
		case "/ok":
			w.Header().Set("Content-Type", "text/yaml")
			io.WriteString(w, convertAlpha)
		case "/compressed":
			w.Header().Set("Content-Encoding", "gzip")
			zw := gzip.NewWriter(w)
			io.WriteString(zw, strings.Repeat("z", 8192))
			zw.Close()
		case "/html":
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			io.WriteString(w, "<html></html>")
		case "/empty":
			w.WriteHeader(200)
		case "/go":
			http.Redirect(w, r, "/ok", 302)
		default:
			http.Error(w, "private upstream response", 403)
		}
	}))
	defer ts.Close()
	for _, tc := range []struct {
		path  string
		limit int
		msg   string
	}{
		{"/ok", len(convertAlpha), ""}, {"/ok", 12, "超过"}, {"/compressed", 256, "超过"}, {"/html", 512, "网页"}, {"/empty", 256, "为空"}, {"/go", 512, "跳转"}, {"/err", 512, "403"},
	} {
		t.Run(tc.path, func(t *testing.T) {
			before := visits.Load()
			u, _ := url.Parse(ts.URL + tc.path + "?private-token")
			res, e := readHTTPS(t.Context(), u, tc.limit, ts.Client().Transport)
			if tc.msg == "" {
				if e != nil || string(res) != convertAlpha {
					t.Error("failed to read fixture", e)
				}
			} else if e == nil || !strings.Contains(e.Error(), tc.msg) || strings.Contains(e.Error(), "private") {
				t.Error("unexpected error", e)
			}
			if visits.Load() != before+1 {
				t.Fatal("followed redirect or repeated request")
			}
		})
	}
}
