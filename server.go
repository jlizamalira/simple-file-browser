package main

import (
	"embed"
	"errors"
	"flag"
	"html/template"
	"io/fs"
	"log"
	"mime"
	"net/http"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"strings"
	"time"
)

//go:embed pag.html
var pageFiles embed.FS

type entry struct {
	Name string
	URL  string
	Dir  bool
}

type pageData struct {
	Path      string
	Entries   []entry
	HasParent bool
	ParentURL string
}

type browser struct {
	root     string
	template *template.Template
}

func main() {
	rootFlag := flag.String("root", ".", "directory to browse")
	addr := flag.String("addr", "127.0.0.1:8080", "HTTP listen address")
	flag.Parse()

	root, err := filepath.Abs(*rootFlag)
	if err != nil {
		log.Fatalf("resolve root directory: %v", err)
	}
	root, err = filepath.EvalSymlinks(root)
	if err != nil {
		log.Fatalf("resolve root directory: %v", err)
	}
	info, err := os.Stat(root)
	if err != nil {
		log.Fatalf("open root directory: %v", err)
	}
	if !info.IsDir() {
		log.Fatalf("root path is not a directory: %s", root)
	}

	tmpl, err := template.ParseFS(pageFiles, "pag.html")
	if err != nil {
		log.Fatalf("load page template: %v", err)
	}

	b := &browser{root: root, template: tmpl}
	mux := http.NewServeMux()
	mux.HandleFunc("/", b.handleBrowse)
	mux.HandleFunc("/browse", b.handleBrowse)
	mux.HandleFunc("/download", b.handleDownload)

	server := &http.Server{
		Addr:              *addr,
		Handler:           withSecurityHeaders(mux),
		ReadHeaderTimeout: 5 * time.Second,
		IdleTimeout:       60 * time.Second,
	}

	log.Printf("Browsing %s at http://%s", root, *addr)
	if err := server.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
		log.Fatal(err)
	}
}

func withSecurityHeaders(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("Referrer-Policy", "no-referrer")
		next.ServeHTTP(w, r)
	})
}

func (b *browser) handleBrowse(w http.ResponseWriter, r *http.Request) {
	if r.URL.Path != "/" && r.URL.Path != "/browse" {
		http.NotFound(w, r)
		return
	}
	if !allowGet(w, r) {
		return
	}

	relative := r.URL.Query().Get("path")
	directory, err := b.resolve(relative)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	info, err := os.Stat(directory)
	if err != nil || !info.IsDir() {
		http.NotFound(w, r)
		return
	}

	files, err := os.ReadDir(directory)
	if err != nil {
		http.Error(w, "Could not read this directory.", http.StatusForbidden)
		return
	}

	data := pageData{Path: displayPath(relative)}
	for _, file := range files {
		// Do not expose links that may point outside the configured root.
		if file.Type()&os.ModeSymlink != 0 {
			continue
		}
		isDir := file.IsDir()
		childPath := path.Join(relative, file.Name())
		route := "/download"
		if isDir {
			route = "/browse"
		}
		data.Entries = append(data.Entries, entry{
			Name: file.Name(),
			URL:  makeURL(route, childPath),
			Dir:  isDir,
		})
	}

	parent := path.Dir(relative)
	if relative != "" && relative != "." && parent != relative {
		data.HasParent = true
		if parent != "." {
			data.ParentURL = makeURL("/browse", parent)
		} else {
			data.ParentURL = "/"
		}
	}

	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	if err := b.template.ExecuteTemplate(w, "pag.html", data); err != nil {
		log.Printf("render directory page: %v", err)
	}
}

func (b *browser) handleDownload(w http.ResponseWriter, r *http.Request) {
	if !allowGet(w, r) {
		return
	}

	filePath, err := b.resolve(r.URL.Query().Get("path"))
	if err != nil {
		http.NotFound(w, r)
		return
	}
	info, err := os.Stat(filePath)
	if err != nil || !info.Mode().IsRegular() {
		http.NotFound(w, r)
		return
	}
	file, err := os.Open(filePath)
	if err != nil {
		http.Error(w, "Could not open this file.", http.StatusForbidden)
		return
	}
	defer file.Close()

	if disposition := mime.FormatMediaType("attachment", map[string]string{"filename": info.Name()}); disposition != "" {
		w.Header().Set("Content-Disposition", disposition)
	}
	http.ServeContent(w, r, info.Name(), info.ModTime(), file)
}

func (b *browser) resolve(relative string) (string, error) {
	if relative == "" || relative == "." {
		return b.root, nil
	}
	if !fs.ValidPath(relative) {
		return "", fs.ErrInvalid
	}

	candidate := filepath.Join(b.root, filepath.FromSlash(relative))
	resolved, err := filepath.EvalSymlinks(candidate)
	if err != nil {
		return "", err
	}
	inside, err := filepath.Rel(b.root, resolved)
	if err != nil || filepath.IsAbs(inside) || inside == ".." || strings.HasPrefix(inside, ".."+string(filepath.Separator)) {
		return "", fs.ErrPermission
	}
	return resolved, nil
}

func allowGet(w http.ResponseWriter, r *http.Request) bool {
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		w.Header().Set("Allow", "GET, HEAD")
		http.Error(w, "Method not allowed.", http.StatusMethodNotAllowed)
		return false
	}
	return true
}

func displayPath(relative string) string {
	if relative == "" || relative == "." {
		return "/"
	}
	return "/" + relative
}

func makeURL(route, relative string) string {
	query := url.Values{}
	query.Set("path", relative)
	return route + "?" + query.Encode()
}
