package server

import (
	"io"
	"net/http"
	"strconv"

	"github.com/jpittis/simss/backend"
	"github.com/jpittis/simss/protocol"
)

func (h *Handler) handleListBuckets(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeError(w, "MethodNotAllowed", "Method not allowed", http.StatusMethodNotAllowed, "/")
		return
	}

	buckets, err := h.backend.ListBuckets(r.Context())
	if err != nil {
		writeError(w, "InternalError", err.Error(), http.StatusInternalServerError, "/")
		return
	}

	result := protocol.ListAllMyBucketsResult{
		Owner: protocol.Owner{
			ID:          "simss",
			DisplayName: "simss",
		},
		Buckets: protocol.Buckets{
			Bucket: make([]protocol.Bucket, len(buckets)),
		},
	}

	for i, b := range buckets {
		result.Buckets.Bucket[i] = protocol.Bucket{
			Name:         b.Name,
			CreationDate: protocol.S3Time(b.CreationDate),
		}
	}

	writeXML(w, http.StatusOK, result)
}

func (h *Handler) handleCreateBucket(w http.ResponseWriter, r *http.Request, req *Request) {
	err := h.backend.CreateBucket(r.Context(), req.Bucket)
	if err != nil {
		if berr, ok := err.(*backend.Error); ok {
			writeError(w, string(berr.Code), berr.Message, httpStatusForError(string(berr.Code)), "/"+req.Bucket)
			return
		}
		writeError(w, "InternalError", err.Error(), http.StatusInternalServerError, "/"+req.Bucket)
		return
	}

	w.Header().Set("Location", "/"+req.Bucket)
	w.WriteHeader(http.StatusOK)
}

func (h *Handler) handleDeleteBucket(w http.ResponseWriter, r *http.Request, req *Request) {
	err := h.backend.DeleteBucket(r.Context(), req.Bucket)
	if err != nil {
		if berr, ok := err.(*backend.Error); ok {
			writeError(w, string(berr.Code), berr.Message, httpStatusForError(string(berr.Code)), "/"+req.Bucket)
			return
		}
		writeError(w, "InternalError", err.Error(), http.StatusInternalServerError, "/"+req.Bucket)
		return
	}

	w.WriteHeader(http.StatusNoContent)
}

func (h *Handler) handleHeadBucket(w http.ResponseWriter, r *http.Request, req *Request) {
	exists, err := h.backend.BucketExists(r.Context(), req.Bucket)
	if err != nil {
		writeError(w, "InternalError", err.Error(), http.StatusInternalServerError, "/"+req.Bucket)
		return
	}

	if !exists {
		w.WriteHeader(http.StatusNotFound)
		return
	}

	w.WriteHeader(http.StatusOK)
}

func (h *Handler) handleListObjects(w http.ResponseWriter, r *http.Request, req *Request) {
	prefix, delimiter, continuationToken, maxKeys := GetListOptions(r)

	opts := backend.ListOptions{
		Prefix:            prefix,
		Delimiter:         delimiter,
		MaxKeys:           maxKeys,
		ContinuationToken: continuationToken,
	}

	listResult, err := h.backend.ListObjects(r.Context(), req.Bucket, opts)
	if err != nil {
		if berr, ok := err.(*backend.Error); ok {
			writeError(w, string(berr.Code), berr.Message, httpStatusForError(string(berr.Code)), "/"+req.Bucket)
			return
		}
		writeError(w, "InternalError", err.Error(), http.StatusInternalServerError, "/"+req.Bucket)
		return
	}

	result := protocol.ListBucketResult{
		Name:                  req.Bucket,
		Prefix:                prefix,
		Delimiter:             delimiter,
		MaxKeys:               maxKeys,
		IsTruncated:           listResult.IsTruncated,
		KeyCount:              len(listResult.Objects) + len(listResult.CommonPrefixes),
		ContinuationToken:     continuationToken,
		NextContinuationToken: listResult.NextContinuationToken,
		Contents:              make([]protocol.Object, len(listResult.Objects)),
		CommonPrefixes:        make([]protocol.CommonPrefix, len(listResult.CommonPrefixes)),
	}

	for i, obj := range listResult.Objects {
		result.Contents[i] = protocol.Object{
			Key:          obj.Key,
			LastModified: protocol.S3Time(obj.LastModified),
			ETag:         obj.ETag,
			Size:         obj.Size,
			StorageClass: "STANDARD",
		}
	}

	for i, prefix := range listResult.CommonPrefixes {
		result.CommonPrefixes[i] = protocol.CommonPrefix{Prefix: prefix}
	}

	writeXML(w, http.StatusOK, result)
}

func (h *Handler) handlePutObject(w http.ResponseWriter, r *http.Request, req *Request) {
	contentType := r.Header.Get("Content-Type")
	if contentType == "" {
		contentType = "application/octet-stream"
	}

	obj := &backend.Object{
		Body:        r.Body,
		ContentType: contentType,
		Metadata:    GetMetadata(r),
	}

	err := h.backend.PutObject(r.Context(), req.Bucket, req.Key, obj)
	if err != nil {
		if berr, ok := err.(*backend.Error); ok {
			writeError(w, string(berr.Code), berr.Message, httpStatusForError(string(berr.Code)), "/"+req.Bucket+"/"+req.Key)
			return
		}
		writeError(w, "InternalError", err.Error(), http.StatusInternalServerError, "/"+req.Bucket+"/"+req.Key)
		return
	}

	w.Header().Set("ETag", obj.ETag)
	w.WriteHeader(http.StatusOK)
}

func (h *Handler) handleGetObject(w http.ResponseWriter, r *http.Request, req *Request) {
	obj, err := h.backend.GetObject(r.Context(), req.Bucket, req.Key)
	if err != nil {
		if berr, ok := err.(*backend.Error); ok {
			writeError(w, string(berr.Code), berr.Message, httpStatusForError(string(berr.Code)), "/"+req.Bucket+"/"+req.Key)
			return
		}
		writeError(w, "InternalError", err.Error(), http.StatusInternalServerError, "/"+req.Bucket+"/"+req.Key)
		return
	}
	defer obj.Body.Close()

	w.Header().Set("Content-Type", obj.ContentType)
	w.Header().Set("Content-Length", strconv.FormatInt(obj.Size, 10))
	w.Header().Set("ETag", obj.ETag)

	for key, value := range obj.Metadata {
		w.Header().Set("x-amz-meta-"+key, value)
	}

	w.WriteHeader(http.StatusOK)
	io.Copy(w, obj.Body)
}

func (h *Handler) handleDeleteObject(w http.ResponseWriter, r *http.Request, req *Request) {
	err := h.backend.DeleteObject(r.Context(), req.Bucket, req.Key)
	if err != nil {
		if berr, ok := err.(*backend.Error); ok {
			writeError(w, string(berr.Code), berr.Message, httpStatusForError(string(berr.Code)), "/"+req.Bucket+"/"+req.Key)
			return
		}
		writeError(w, "InternalError", err.Error(), http.StatusInternalServerError, "/"+req.Bucket+"/"+req.Key)
		return
	}

	w.WriteHeader(http.StatusNoContent)
}

func (h *Handler) handleHeadObject(w http.ResponseWriter, r *http.Request, req *Request) {
	info, err := h.backend.HeadObject(r.Context(), req.Bucket, req.Key)
	if err != nil {
		if berr, ok := err.(*backend.Error); ok {
			w.WriteHeader(httpStatusForError(string(berr.Code)))
			return
		}
		w.WriteHeader(http.StatusInternalServerError)
		return
	}

	w.Header().Set("Content-Type", info.ContentType)
	w.Header().Set("Content-Length", strconv.FormatInt(info.Size, 10))
	w.Header().Set("ETag", info.ETag)
	w.Header().Set("Last-Modified", info.LastModified.UTC().Format("Mon, 02 Jan 2006 15:04:05 GMT"))

	for key, value := range info.Metadata {
		w.Header().Set("x-amz-meta-"+key, value)
	}

	w.WriteHeader(http.StatusOK)
}
