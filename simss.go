package simss

import (
	"net/http/httptest"

	"github.com/jpittis/simss/backend"
	"github.com/jpittis/simss/backend/memory"
	"github.com/jpittis/simss/server"
)

// Server wraps an httptest.Server with the SIMSS backend.
type Server struct {
	HTTPServer *httptest.Server
	Backend    backend.Backend
}

// NewServer creates a new httptest.Server running the in-memory S3 implementation.
func NewServer() *Server {
	b := memory.New()
	h := server.New(b)
	ts := httptest.NewServer(h)
	return &Server{
		HTTPServer: ts,
		Backend:    b,
	}
}

// Close shuts down the server.
func (s *Server) Close() {
	s.HTTPServer.Close()
}

// URL returns the server's URL.
func (s *Server) URL() string {
	return s.HTTPServer.URL
}
