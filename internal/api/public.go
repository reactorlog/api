package api

import (
	"bytes"
	"io"
	"io/fs"
	"net/http"
	"strings"
)

// Public serves the JSON API under /api (prefix stripped) and optional static SPA files.
// When Static is nil, only /api/* is served and other paths 404.
type Public struct {
	API    http.Handler
	Static fs.FS
}

func (s Public) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	path := r.URL.Path
	if isAPIPath(path) {
		s.serveAPI(w, r)
		return
	}
	if isLiveRequest(r) {
		writeLive(w)
		return
	}
	if s.Static == nil {
		http.NotFound(w, r)
		return
	}
	serveSPA(w, r, s.Static)
}

func isAPIPath(path string) bool {
	return path == "/api" || strings.HasPrefix(path, "/api/")
}

func (s Public) serveAPI(w http.ResponseWriter, r *http.Request) {
	r2 := r.Clone(r.Context())
	r2.URL.Path = strings.TrimPrefix(r.URL.Path, "/api")
	if r2.URL.Path == "" {
		r2.URL.Path = "/"
	}
	s.API.ServeHTTP(w, r2)
}

func isLiveRequest(r *http.Request) bool {
	return r.URL.Path == "/live" && r.Method == http.MethodGet
}

func writeLive(w http.ResponseWriter) {
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write([]byte("ok\n"))
}

func serveSPA(w http.ResponseWriter, r *http.Request, root fs.FS) {
	if !isSafeStaticMethod(r.Method) {
		http.Error(w, http.StatusText(http.StatusMethodNotAllowed), http.StatusMethodNotAllowed)
		return
	}
	name := staticName(r.URL.Path)
	if serveFile(w, r, root, name) {
		return
	}
	// Client routes such as /sites/:id fall through to index.html.
	_ = serveFile(w, r, root, "index.html")
}

func isSafeStaticMethod(method string) bool {
	return method == http.MethodGet || method == http.MethodHead
}

func staticName(path string) string {
	name := strings.TrimPrefix(path, "/")
	if name == "" || strings.HasSuffix(name, "/") {
		return "index.html"
	}
	return name
}

func serveFile(w http.ResponseWriter, r *http.Request, root fs.FS, name string) bool {
	f, info, ok := openStaticFile(root, name)
	if !ok {
		return false
	}
	defer f.Close()
	serveOpenedFile(w, r, f, info)
	return true
}

func openStaticFile(root fs.FS, name string) (fs.File, fs.FileInfo, bool) {
	f, err := root.Open(name)
	if err != nil {
		return nil, nil, false
	}
	info, err := f.Stat()
	if err != nil || info.IsDir() {
		_ = f.Close()
		return nil, nil, false
	}
	return f, info, true
}

func serveOpenedFile(w http.ResponseWriter, r *http.Request, f fs.File, info fs.FileInfo) {
	rs, ok := f.(io.ReadSeeker)
	if !ok {
		data, err := io.ReadAll(f)
		if err != nil {
			return
		}
		http.ServeContent(w, r, info.Name(), info.ModTime(), bytes.NewReader(data))
		return
	}
	http.ServeContent(w, r, info.Name(), info.ModTime(), rs)
}
