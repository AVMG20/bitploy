package api

import (
	"bytes"
	"compress/gzip"
	"crypto/sha256"
	"encoding/hex"
	"io/fs"
	"mime"
	"net/http"
	"path"
	"strconv"
	"strings"
	"sync"
	"time"
)

// spaFile is one file of the dashboard, ready to send. The files are embedded
// in the binary and never change while bitploy runs, so each is read, hashed
// and compressed once, when it is first asked for.
type spaFile struct {
	once sync.Once
	body []byte
	gz   []byte // nil when compressing does not make it smaller
	etag string // of body, without quotes
	err  error
}

func (f *spaFile) load(web fs.FS, name string) {
	f.once.Do(func() {
		if f.body, f.err = fs.ReadFile(web, name); f.err != nil {
			return
		}
		sum := sha256.Sum256(f.body)
		f.etag = hex.EncodeToString(sum[:8])
		if len(f.body) < gzipMinBytes || !compressible(typeByName(name)) {
			return
		}
		var buf bytes.Buffer
		w, _ := gzip.NewWriterLevel(&buf, gzip.BestCompression)
		_, _ = w.Write(f.body)
		_ = w.Close()
		if buf.Len() < len(f.body) {
			f.gz = bytes.Clone(buf.Bytes())
		}
	})
}

// typeByName is the Content-Type of a dashboard file. The types that matter
// are fixed here: mime.TypeByExtension reads the server's own mime tables.
func typeByName(name string) string {
	switch path.Ext(name) {
	case ".js":
		return "text/javascript; charset=utf-8"
	case ".css":
		return "text/css; charset=utf-8"
	case ".html":
		return "text/html; charset=utf-8"
	case ".svg":
		return "image/svg+xml"
	case ".woff2":
		return "font/woff2"
	}
	return mime.TypeByExtension(path.Ext(name))
}

// spa serves the embedded dashboard. Files that exist are served as they
// are; every other non-API path gets index.html so vue-router can take over.
func spa(web fs.FS) http.Handler {
	var files sync.Map // name -> *spaFile, only for files that exist
	serve := func(w http.ResponseWriter, r *http.Request, name, cache string) {
		v, ok := files.Load(name)
		if !ok {
			v, _ = files.LoadOrStore(name, &spaFile{})
		}
		f := v.(*spaFile)
		f.load(web, name)
		h := w.Header()
		body, etag := f.body, f.etag
		if ct := typeByName(name); ct != "" {
			h.Set("Content-Type", ct)
		}
		if f.gz != nil {
			h.Set("Vary", "Accept-Encoding")
			// A range is of the file itself, so it is never sent compressed.
			if acceptsGzip(r) && r.Header.Get("Range") == "" {
				h.Set("Content-Encoding", "gzip")
				h.Set("Content-Length", strconv.Itoa(len(f.gz))) // ServeContent leaves it out for encoded bodies
				body, etag = f.gz, etag+"-gz"
			}
		}
		h.Set("Cache-Control", cache)
		if f.err == nil {
			h.Set("ETag", `"`+etag+`"`)
		}
		http.ServeContent(w, r, name, time.Time{}, bytes.NewReader(body))
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet && r.Method != http.MethodHead {
			notFoundJSON(w)
			return
		}
		p := strings.TrimPrefix(path.Clean("/"+r.URL.Path), "/")
		if strings.HasPrefix(p, "api/") || p == "api" {
			notFoundJSON(w)
			return
		}
		if p != "" && p != "index.html" {
			if st, err := fs.Stat(web, p); err == nil && !st.IsDir() {
				// The names of assets hold a hash of what is in them. The rest
				// (the service worker, icons) is asked for again on every
				// visit, so a new version reaches browsers; the ETag makes
				// that a 304.
				cache := "no-cache"
				if strings.HasPrefix(p, "assets/") {
					cache = "public, max-age=31536000, immutable"
				}
				serve(w, r, p, cache)
				return
			}
			// A path with a file extension that does not exist is a real 404,
			// not a client-side route.
			if path.Ext(p) != "" {
				http.NotFound(w, r)
				return
			}
		}
		serve(w, r, "index.html", "no-cache")
	})
}
