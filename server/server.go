package server

import (
	"net/http"

	"github.com/jpittis/simss/backend"
)

// Handler implements http.Handler for S3 REST API.
type Handler struct {
	backend backend.Backend
}

// New creates a new S3 HTTP handler.
func New(b backend.Backend) *Handler {
	return &Handler{backend: b}
}

func (h *Handler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	req := parseRequest(r)

	switch {
	case req.IsServiceOperation():
		h.handleListBuckets(w, r)
	case req.IsObjectOperation():
		h.handleObjectOperation(w, r, req)
	case req.IsBucketOperation():
		h.handleBucketOperation(w, r, req)
	default:
		writeError(w, "MethodNotAllowed", "Method not allowed", http.StatusMethodNotAllowed, r.URL.Path)
	}
}

func (h *Handler) handleBucketOperation(w http.ResponseWriter, r *http.Request, req *Request) {
	switch r.Method {
	case http.MethodPut:
		h.handleCreateBucket(w, r, req)
	case http.MethodDelete:
		h.handleDeleteBucket(w, r, req)
	case http.MethodGet:
		// GET on bucket = ListObjects
		h.handleListObjects(w, r, req)
	case http.MethodHead:
		h.handleHeadBucket(w, r, req)
	default:
		writeError(w, "MethodNotAllowed", "Method not allowed", http.StatusMethodNotAllowed, r.URL.Path)
	}
}

func (h *Handler) handleObjectOperation(w http.ResponseWriter, r *http.Request, req *Request) {
	switch r.Method {
	case http.MethodPut:
		h.handlePutObject(w, r, req)
	case http.MethodGet:
		h.handleGetObject(w, r, req)
	case http.MethodDelete:
		h.handleDeleteObject(w, r, req)
	case http.MethodHead:
		h.handleHeadObject(w, r, req)
	default:
		writeError(w, "MethodNotAllowed", "Method not allowed", http.StatusMethodNotAllowed, r.URL.Path)
	}
}
