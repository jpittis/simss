package backend

import (
	"context"
	"io"
	"time"
)

// Backend defines the storage interface for S3 operations.
type Backend interface {
	// Bucket operations
	CreateBucket(ctx context.Context, name string) error
	DeleteBucket(ctx context.Context, name string) error
	ListBuckets(ctx context.Context) ([]BucketInfo, error)
	BucketExists(ctx context.Context, name string) (bool, error)

	// Object operations
	PutObject(ctx context.Context, bucket, key string, obj *Object) error
	GetObject(ctx context.Context, bucket, key string) (*Object, error)
	DeleteObject(ctx context.Context, bucket, key string) error
	HeadObject(ctx context.Context, bucket, key string) (*ObjectInfo, error)
	ListObjects(ctx context.Context, bucket string, opts ListOptions) (*ListResult, error)
}

// Object represents an S3 object with its content and metadata.
type Object struct {
	Body        io.ReadCloser
	ContentType string
	Metadata    map[string]string
	Size        int64
	ETag        string
}

// ObjectInfo contains metadata about an object without the body.
type ObjectInfo struct {
	Key          string
	Size         int64
	LastModified time.Time
	ETag         string
	ContentType  string
	Metadata     map[string]string
}

// BucketInfo contains metadata about a bucket.
type BucketInfo struct {
	Name         string
	CreationDate time.Time
}

// ListOptions specifies parameters for listing objects.
type ListOptions struct {
	Prefix            string
	Delimiter         string
	MaxKeys           int
	ContinuationToken string
}

// ListResult contains the result of a ListObjects operation.
type ListResult struct {
	Objects               []ObjectInfo
	CommonPrefixes        []string
	IsTruncated           bool
	NextContinuationToken string
}

// Error codes for S3 operations.
type ErrorCode string

const (
	ErrNoSuchBucket        ErrorCode = "NoSuchBucket"
	ErrNoSuchKey           ErrorCode = "NoSuchKey"
	ErrBucketAlreadyExists ErrorCode = "BucketAlreadyExists"
	ErrBucketNotEmpty      ErrorCode = "BucketNotEmpty"
	ErrInvalidBucketName   ErrorCode = "InvalidBucketName"
)

// Error represents an S3 error with a code and message.
type Error struct {
	Code    ErrorCode
	Message string
}

func (e *Error) Error() string {
	return string(e.Code) + ": " + e.Message
}

func NewError(code ErrorCode, message string) *Error {
	return &Error{Code: code, Message: message}
}
