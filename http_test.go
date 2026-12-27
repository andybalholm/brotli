package brotli

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

var acceptEncodingCases = []struct {
	acceptEncoding string
	want           string
}{
	{"br;q=0.5, gzip", "gzip"},
	{"br;Q=0.5, gzip", "gzip"},
	{"gzip;q=0.5, br;Q=1", "br"},
	{"br;q=0.5, *", "gzip"},
	{"br;q=0, gzip", "gzip"},
	{"br;q=0, *", "gzip"},
	{"br", "br"},
	{"BR", "br"},
	{"gzip", "gzip"},
	{"gzip,br", "br"},
	{"gzip,BR", "br"},
	{"*;q=0.5, br;q=0", "gzip"},
	{"*, br;q=0", "gzip"},
	{"*, br;Q=0", "gzip"},
	{"*;q=0.5, br", "br"},
	{"*;q=0.1, gzip;q=0.5", "gzip"},
	{"*, br;q=0, gzip;q=0", ""},
	// A malformed or extended entry must not discard the entries after it.
	{"gzip;foo=bar, br;q=0.5", "br"},
	{"gzip;q=0.5;foo=bar, br;q=0.9", "br"},
	{"gzip;q=bogus, br", "br"},
	{", gzip", "gzip"},
}

func TestNegotiateContentEncoding(t *testing.T) {
	offers := []string{"br", "gzip"}
	for _, c := range acceptEncodingCases {
		r, _ := http.NewRequest("GET", "http://example.com", nil)
		r.Header.Set("Accept-Encoding", c.acceptEncoding)
		got := negotiateContentEncoding(r, offers)
		if got != c.want {
			t.Errorf("acceptEncoding=%q, got=%q, want=%q", c.acceptEncoding, got, c.want)
		}
	}
}

func TestHTTPCompressorVary(t *testing.T) {
	cases := []struct {
		name           string
		existingVary   string
		acceptEncoding string
		wantEncoding   string
		wantVary       []string
	}{
		{"empty", "", "br", "br", []string{"Accept-Encoding"}},
		{"cookie", "Cookie", "br", "br", []string{"Cookie", "Accept-Encoding"}},
		{"already", "Accept-Encoding", "br", "br", []string{"Accept-Encoding"}},
		{"cookie and encoding", "Cookie, Accept-Encoding", "gzip", "gzip", []string{"Cookie, Accept-Encoding"}},
		{"identity", "Cookie", "identity", "", []string{"Cookie", "Accept-Encoding"}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			rec := httptest.NewRecorder()
			if c.existingVary != "" {
				rec.Header().Set("Vary", c.existingVary)
			}
			req := httptest.NewRequest(http.MethodGet, "http://example.com", nil)
			req.Header.Set("Accept-Encoding", c.acceptEncoding)
			w := HTTPCompressor(rec, req)
			if _, err := w.Write([]byte("hello hello hello hello hello")); err != nil {
				t.Fatal(err)
			}
			if err := w.Close(); err != nil {
				t.Fatal(err)
			}
			if got := rec.Header().Get("Content-Encoding"); got != c.wantEncoding {
				t.Fatalf("Content-Encoding=%q, want %q", got, c.wantEncoding)
			}
			got := rec.Header().Values("Vary")
			if strings.Join(got, "|") != strings.Join(c.wantVary, "|") {
				t.Fatalf("Vary=%q, want %q", got, c.wantVary)
			}
		})
	}
}
