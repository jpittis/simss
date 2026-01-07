package server

import (
	"net/http"
	"strings"
)

// Request holds parsed S3 request information.
type Request struct {
	Bucket string
	Key    string
}

// parseRequest extracts bucket and key from an S3 path-style URL.
// Path patterns:
//   - "/" -> ListBuckets (service operation)
//   - "/{bucket}" -> bucket operation
//   - "/{bucket}/" -> ListObjects (bucket operation with trailing slash)
//   - "/{bucket}/{key}" -> object operation
//   - "/{bucket}/{prefix}/{key}" -> object with slashes in key
func parseRequest(r *http.Request) *Request {
	path := r.URL.Path

	// Remove leading slash
	path = strings.TrimPrefix(path, "/")

	if path == "" {
		return &Request{}
	}

	// Split into bucket and key
	parts := strings.SplitN(path, "/", 2)

	req := &Request{
		Bucket: parts[0],
	}

	if len(parts) > 1 {
		req.Key = parts[1]
	}

	return req
}

// IsServiceOperation returns true for service-level operations (ListBuckets).
func (r *Request) IsServiceOperation() bool {
	return r.Bucket == ""
}

// IsBucketOperation returns true for bucket-level operations.
func (r *Request) IsBucketOperation() bool {
	return r.Bucket != "" && r.Key == ""
}

// IsObjectOperation returns true for object-level operations.
func (r *Request) IsObjectOperation() bool {
	return r.Bucket != "" && r.Key != ""
}

// GetListOptions extracts ListObjectsV2 parameters from query string.
func GetListOptions(r *http.Request) (prefix, delimiter, continuationToken string, maxKeys int) {
	q := r.URL.Query()

	prefix = q.Get("prefix")
	delimiter = q.Get("delimiter")
	continuationToken = q.Get("continuation-token")

	maxKeys = 1000
	if mk := q.Get("max-keys"); mk != "" {
		var parsed int
		if _, err := parseIntParam(mk, &parsed); err == nil && parsed > 0 {
			maxKeys = parsed
		}
	}

	return
}

func parseIntParam(s string, out *int) (bool, error) {
	if s == "" {
		return false, nil
	}
	n := 0
	for _, c := range s {
		if c < '0' || c > '9' {
			return false, nil
		}
		n = n*10 + int(c-'0')
	}
	*out = n
	return true, nil
}

// GetMetadata extracts x-amz-meta-* headers from the request.
func GetMetadata(r *http.Request) map[string]string {
	metadata := make(map[string]string)
	for key, values := range r.Header {
		lowerKey := strings.ToLower(key)
		if strings.HasPrefix(lowerKey, "x-amz-meta-") && len(values) > 0 {
			metaKey := strings.TrimPrefix(lowerKey, "x-amz-meta-")
			metadata[metaKey] = values[0]
		}
	}
	return metadata
}
