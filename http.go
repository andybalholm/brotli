package brotli

import (
	"compress/gzip"
	"io"
	"net/http"
	"strings"
)

// HTTPCompressor chooses a compression method (brotli, gzip, or none) based on
// the Accept-Encoding header, sets the Content-Encoding header, and returns a
// WriteCloser that implements that compression. The Close method must be called
// before the current HTTP handler returns.
//
// The Accept-Encoding header is interpreted as a simple comma-separated list.
// Wildcards and quality values are not supported.
func HTTPCompressor(w http.ResponseWriter, r *http.Request) io.WriteCloser {
	return HTTPCompressorWithLevel(w, r, 4)
}

func HTTPCompressorWithLevel(w http.ResponseWriter, r *http.Request, level int) io.WriteCloser {
	r.Header.Add("Vary", "Accept-Encoding")

	supportedEncodings := make(map[string]bool)
	for _, enc := range strings.Split(r.Header.Get("Accept-Encoding"), ",") {
		supportedEncodings[strings.ToLower(strings.TrimSpace(enc))] = true
	}

	switch {
	case supportedEncodings["br"]:
		w.Header().Set("Content-Encoding", "br")
		return NewWriterLevel(w, level)
	case supportedEncodings["gzip"]:
		if level > 9 {
			level = 9
		}
		if gzw, err := gzip.NewWriterLevel(w, level); err == nil {
			w.Header().Set("Content-Encoding", "gzip")
			return gzw
		}
	}
	return nopCloser{w}
}
