package api

import (
	"bufio"
	"bytes"
	"compress/gzip"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"testing/fstest"
	"time"
)

func gunzip(t *testing.T, b []byte) string {
	t.Helper()
	r, err := gzip.NewReader(bytes.NewReader(b))
	if err != nil {
		t.Fatalf("not gzip: %v", err)
	}
	out, err := io.ReadAll(r)
	if err != nil {
		t.Fatal(err)
	}
	return string(out)
}

func TestAPIAnswersAreCompressed(t *testing.T) {
	e := newEnv(t)
	plain := e.req("GET", "/api/v1/openapi.json", nil, nil)
	if plain.Header().Get("Content-Encoding") != "" {
		t.Fatal("compressed without being asked")
	}
	w := e.req("GET", "/api/v1/openapi.json", nil, map[string]string{"Accept-Encoding": "gzip, deflate, br, zstd"})
	if w.Code != 200 || w.Header().Get("Content-Encoding") != "gzip" || w.Header().Get("Vary") != "Accept-Encoding" {
		t.Fatalf("%d %v", w.Code, w.Header())
	}
	if w.Body.Len()*4 > plain.Body.Len() {
		t.Errorf("%d bytes of %d", w.Body.Len(), plain.Body.Len())
	}
	if got := gunzip(t, w.Body.Bytes()); got != plain.Body.String() {
		t.Error("the compressed answer is not the same document")
	}
	// Errors and small answers keep their status and come as they are.
	w = e.req("GET", "/api/v1/apps", nil, map[string]string{"Accept-Encoding": "gzip"})
	if w.Code != 401 || w.Header().Get("Content-Encoding") != "" || !strings.Contains(w.Body.String(), "not_logged_in") {
		t.Errorf("small error: %d %v %s", w.Code, w.Header(), w.Body)
	}
}

func TestCompressDecides(t *testing.T) {
	big := strings.Repeat(`{"name":"shop"},`, 1000)
	answer := func(ct string, chunks ...string) http.HandlerFunc {
		return func(w http.ResponseWriter, r *http.Request) {
			if ct != "" {
				w.Header().Set("Content-Type", ct)
			}
			w.WriteHeader(http.StatusAccepted)
			for _, c := range chunks {
				_, _ = io.WriteString(w, c)
			}
		}
	}
	for _, tt := range []struct {
		name, method, accept string
		h                    http.HandlerFunc
		zip                  bool
	}{
		{"json", "GET", "gzip", answer("application/json", big), true},
		{"json in small pieces", "GET", "gzip", answer("application/json", strings.SplitAfter(big, ",")...), true},
		{"charset", "GET", "br;q=1, gzip;q=0.5", answer("text/plain; charset=utf-8", big), true},
		{"any encoding", "GET", "*", answer("application/json", big), true},
		{"small", "GET", "gzip", answer("application/json", `{"ok":true}`), false},
		{"refused", "GET", "gzip;q=0, *", answer("application/json", big), false},
		{"not asked", "GET", "", answer("application/json", big), false},
		{"a change", "POST", "gzip", answer("application/json", big), false},
		{"a file", "GET", "gzip", answer("application/octet-stream", big), false},
		{"events", "GET", "gzip", answer("text/event-stream", big), false},
	} {
		r := httptest.NewRequest(tt.method, "/", nil)
		if tt.accept != "" {
			r.Header.Set("Accept-Encoding", tt.accept)
		}
		plain, w := httptest.NewRecorder(), httptest.NewRecorder()
		tt.h(plain, r)
		compress(tt.h).ServeHTTP(w, r)
		body := w.Body.String()
		if zip := w.Header().Get("Content-Encoding") == "gzip"; zip != tt.zip {
			t.Errorf("%s: compressed = %v", tt.name, zip)
		} else if zip {
			body = gunzip(t, w.Body.Bytes())
		}
		if w.Code != http.StatusAccepted || body != plain.Body.String() {
			t.Errorf("%s: %d, %d bytes of %d", tt.name, w.Code, len(body), plain.Body.Len())
		}
	}
}

// A stream behind the middleware still arrives event by event.
func TestCompressLetsStreamsThrough(t *testing.T) {
	next := make(chan struct{})
	srv := httptest.NewServer(compress(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		rc := http.NewResponseController(w)
		if err := rc.SetWriteDeadline(time.Now().Add(time.Minute)); err != nil {
			t.Errorf("deadline: %v", err)
		}
		w.Header().Set("Content-Type", "text/event-stream")
		fmt.Fprint(w, "data: one\n\n")
		_ = rc.Flush()
		<-next
	})))
	defer srv.Close()
	defer close(next)
	resp, err := http.Get(srv.URL) // Go's client asks for gzip
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	got := make(chan string, 1)
	go func() {
		s, _ := bufio.NewReader(resp.Body).ReadString('\n')
		got <- s
	}()
	select {
	case s := <-got:
		if s != "data: one\n" {
			t.Errorf("got %q", s)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("the first event did not arrive while the stream is open")
	}
}

func TestPanicBehindCompressIsStill500(t *testing.T) {
	e := newEnv(t)
	h := logRequests(e.svc.Log, e.svc.Cfg, compress(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, `{"half":`)
		panic("boom")
	})))
	r := httptest.NewRequest("GET", "/", nil)
	r.Header.Set("Accept-Encoding", "gzip")
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	if w.Code != 500 || !strings.Contains(w.Body.String(), "internal_error") || strings.Contains(w.Body.String(), "half") {
		t.Fatalf("%d %s", w.Code, w.Body)
	}
}

func TestSPAFilesAreCompressedAndRevalidated(t *testing.T) {
	js := strings.Repeat("console.log('hello');\n", 500)
	h := compress(spa(fstest.MapFS{
		"index.html":    {Data: []byte("<!doctype html>")},
		"assets/a-1.js": {Data: []byte(js)},
	}))
	get := func(path string, hdr ...string) *httptest.ResponseRecorder {
		r := httptest.NewRequest("GET", path, nil)
		for i := 0; i < len(hdr); i += 2 {
			r.Header.Set(hdr[i], hdr[i+1])
		}
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		return w
	}
	w := get("/assets/a-1.js", "Accept-Encoding", "gzip")
	if w.Header().Get("Content-Encoding") != "gzip" || w.Header().Get("Content-Length") != fmt.Sprint(w.Body.Len()) || gunzip(t, w.Body.Bytes()) != js {
		t.Fatalf("%d %v", w.Code, w.Header())
	}
	if again := get("/assets/a-1.js", "Accept-Encoding", "gzip", "If-None-Match", w.Header().Get("ETag")); again.Code != 304 || again.Body.Len() != 0 {
		t.Errorf("revalidate: %d %v", again.Code, again.Header())
	}
	if p := get("/assets/a-1.js"); p.Header().Get("Content-Encoding") != "" || p.Body.String() != js || p.Header().Get("ETag") == w.Header().Get("ETag") {
		t.Errorf("plain: %v", p.Header())
	}
	if p := get("/assets/a-1.js", "Accept-Encoding", "gzip", "Range", "bytes=0-6"); p.Code != 206 || p.Body.String() != "console" {
		t.Errorf("range: %d %q", p.Code, p.Body)
	}
	page := get("/projects/x", "Accept-Encoding", "gzip")
	if page.Code != 200 || page.Header().Get("Cache-Control") != "no-cache" || !strings.HasPrefix(page.Header().Get("Content-Type"), "text/html") {
		t.Errorf("page: %d %v", page.Code, page.Header())
	}
	if again := get("/", "If-None-Match", page.Header().Get("ETag")); again.Code != 304 {
		t.Errorf("page again: %d", again.Code)
	}
}
