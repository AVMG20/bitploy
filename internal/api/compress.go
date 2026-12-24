package api

import (
	"bytes"
	"compress/gzip"
	"io"
	"mime"
	"net/http"
	"strconv"
	"strings"
	"sync"
)

// gzipMinBytes: a smaller answer fits in one network packet as it is.
const gzipMinBytes = 1400

// gzipLevel is for answers compressed as they are sent: 250 KB of JSON takes
// 1 ms at 4 and 1.8 ms at the default (6), for 5% fewer bytes. The dashboard's
// own files are compressed once, at the highest level (spa).
const gzipLevel = 4

var gzipWriters = sync.Pool{New: func() any {
	w, _ := gzip.NewWriterLevel(io.Discard, gzipLevel)
	return w
}}

// compress gzips the text answers (JSON, HTML, plain text) of GET requests
// whose client accepts it. Traefik does not compress, and most of what the
// dashboard loads is JSON that shrinks to a tenth. Everything else passes
// through untouched: event streams (they must arrive line by line), files,
// WebSockets, answers that are encoded already and answers to changes.
func compress(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet || r.Header.Get("Upgrade") != "" || !acceptsGzip(r) {
			next.ServeHTTP(w, r)
			return
		}
		gw := &gzipWriter{ResponseWriter: w}
		// Not deferred: after a panic in the handler nothing half-made may be
		// sent, so that logRequests can still answer 500.
		next.ServeHTTP(gw, r)
		gw.finish()
	})
}

// acceptsGzip reads Accept-Encoding: gzip or * without q=0.
func acceptsGzip(r *http.Request) bool {
	star := false
	for _, v := range r.Header.Values("Accept-Encoding") {
		for _, part := range strings.Split(v, ",") {
			name, params, _ := strings.Cut(part, ";")
			ok := true
			if q, found := strings.CutPrefix(strings.ReplaceAll(strings.ToLower(params), " ", ""), "q="); found {
				f, err := strconv.ParseFloat(q, 64)
				ok = err == nil && f > 0
			}
			switch strings.ToLower(strings.TrimSpace(name)) {
			case "gzip":
				return ok
			case "*":
				star = ok
			}
		}
	}
	return star
}

func compressible(contentType string) bool {
	ct, _, err := mime.ParseMediaType(contentType)
	if err != nil {
		return false
	}
	switch ct {
	case "application/json", "text/html", "text/plain", "text/css", "text/javascript", "application/javascript", "image/svg+xml":
		return true
	}
	return strings.HasSuffix(ct, "+json")
}

// gzipWriter holds back the start of an answer until it knows whether to
// compress it: the headers decide first, then the size.
type gzipWriter struct {
	http.ResponseWriter
	status  int // the handler's status, not sent yet while held
	held    bytes.Buffer
	gz      *gzip.Writer
	decided bool // headers are sent; gz says how the body goes out
}

func (g *gzipWriter) WriteHeader(code int) {
	if g.decided || g.status != 0 {
		return
	}
	if code >= 100 && code < 200 {
		g.ResponseWriter.WriteHeader(code) // informational: the real one follows
		return
	}
	g.status = code
	h := g.Header()
	if code == http.StatusNoContent || code == http.StatusNotModified || code == http.StatusPartialContent ||
		h.Get("Content-Encoding") != "" || !compressible(h.Get("Content-Type")) {
		g.send(false)
		return
	}
	h.Add("Vary", "Accept-Encoding")
	if n, err := strconv.ParseInt(h.Get("Content-Length"), 10, 64); err == nil && n < gzipMinBytes {
		g.send(false)
	}
}

// send sends the headers and what was held back, compressed or not.
func (g *gzipWriter) send(zip bool) {
	g.decided = true
	if zip {
		h := g.Header()
		h.Set("Content-Encoding", "gzip")
		h.Del("Content-Length")
		h.Del("Accept-Ranges")
		if et := h.Get("ETag"); et != "" && !strings.HasPrefix(et, "W/") {
			h.Set("ETag", "W/"+et) // no longer the same bytes
		}
		g.gz = gzipWriters.Get().(*gzip.Writer)
		g.gz.Reset(g.ResponseWriter)
	}
	g.ResponseWriter.WriteHeader(g.status)
	if g.held.Len() > 0 {
		_, _ = g.body().Write(g.held.Bytes())
		g.held = bytes.Buffer{}
	}
}

func (g *gzipWriter) body() io.Writer {
	if g.gz != nil {
		return g.gz
	}
	return g.ResponseWriter
}

func (g *gzipWriter) Write(b []byte) (int, error) {
	if g.status == 0 {
		if g.Header().Get("Content-Type") == "" {
			g.Header().Set("Content-Type", http.DetectContentType(b))
		}
		g.WriteHeader(http.StatusOK)
	}
	if !g.decided {
		if g.held.Len()+len(b) < gzipMinBytes {
			return g.held.Write(b)
		}
		g.send(true)
	}
	return g.body().Write(b)
}

// Flush sends what there is now, so a handler that streams still does.
func (g *gzipWriter) Flush() {
	if g.status == 0 {
		g.WriteHeader(http.StatusOK)
	}
	if !g.decided {
		g.send(false)
	}
	if g.gz != nil {
		_ = g.gz.Flush()
	}
	_ = http.NewResponseController(g.ResponseWriter).Flush()
}

func (g *gzipWriter) finish() {
	if g.status != 0 && !g.decided {
		g.send(false) // small
	}
	if g.gz != nil {
		_ = g.gz.Close()
		g.gz.Reset(io.Discard) // do not keep the connection alive in the pool
		gzipWriters.Put(g.gz)
		g.gz = nil
	}
}

// Unwrap lets http.ResponseController reach the connection (deadlines).
func (g *gzipWriter) Unwrap() http.ResponseWriter { return g.ResponseWriter }
