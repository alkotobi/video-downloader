// Package uiserver serves the embedded web frontend to the nativeView webview
// over a loopback-only HTTP server so the webview can load it by URL.
package uiserver

import (
	"context"
	"fmt"
	"io/fs"
	"net"
	"net/http"
	"time"
)

// Server is a loopback static-file server.
type Server struct {
	http *http.Server
	ln   net.Listener
	url  string
}

// Start serves the given assets on 127.0.0.1:port (0 picks a free port).
func Start(assets fs.FS, port int) (*Server, error) {
	ln, err := net.Listen("tcp", fmt.Sprintf("127.0.0.1:%d", port))
	if err != nil {
		return nil, fmt.Errorf("uiserver: listen: %w", err)
	}
	addr := ln.Addr().(*net.TCPAddr)

	fileServer := http.FileServer(http.FS(assets))
	handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// The UI is regenerated with every build; never cache during dev.
		w.Header().Set("Cache-Control", "no-store")
		fileServer.ServeHTTP(w, r)
	})

	srv := &http.Server{
		Handler:           handler,
		ReadHeaderTimeout: 5 * time.Second,
	}
	go func() { _ = srv.Serve(ln) }()

	return &Server{
		http: srv,
		ln:   ln,
		url:  fmt.Sprintf("http://127.0.0.1:%d", addr.Port),
	}, nil
}

// URL returns the base URL of the served UI.
func (s *Server) URL() string { return s.url }

// IndexURL returns the URL of the entry document.
func (s *Server) IndexURL() string { return s.url + "/index.html" }

// Close shuts the server down.
func (s *Server) Close(ctx context.Context) error {
	if s == nil || s.http == nil {
		return nil
	}
	return s.http.Shutdown(ctx)
}
