package memory

import (
	"bytes"
	"context"
	"crypto/md5"
	"fmt"
	"io"
	"regexp"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/jpittis/simss/backend"
)

// Backend implements backend.Backend using in-memory storage.
type Backend struct {
	mu      sync.RWMutex
	buckets map[string]*bucket
}

type bucket struct {
	name         string
	creationDate time.Time
	objects      map[string]*object
}

type object struct {
	key          string
	data         []byte
	contentType  string
	metadata     map[string]string
	lastModified time.Time
	etag         string
}

// New creates a new in-memory backend.
func New() *Backend {
	return &Backend{
		buckets: make(map[string]*bucket),
	}
}

var bucketNameRegex = regexp.MustCompile(`^[a-z0-9][a-z0-9.-]{1,61}[a-z0-9]$`)

func validateBucketName(name string) error {
	if len(name) < 3 || len(name) > 63 {
		return backend.NewError(backend.ErrInvalidBucketName, "bucket name must be between 3 and 63 characters")
	}
	if !bucketNameRegex.MatchString(name) {
		return backend.NewError(backend.ErrInvalidBucketName, "bucket name must be lowercase and contain only alphanumeric characters, hyphens, and periods")
	}
	if strings.Contains(name, "..") {
		return backend.NewError(backend.ErrInvalidBucketName, "bucket name cannot contain consecutive periods")
	}
	return nil
}

func (b *Backend) CreateBucket(ctx context.Context, name string) error {
	if err := validateBucketName(name); err != nil {
		return err
	}

	b.mu.Lock()
	defer b.mu.Unlock()

	if _, exists := b.buckets[name]; exists {
		return backend.NewError(backend.ErrBucketAlreadyExists, "bucket already exists")
	}

	b.buckets[name] = &bucket{
		name:         name,
		creationDate: time.Now().UTC(),
		objects:      make(map[string]*object),
	}
	return nil
}

func (b *Backend) DeleteBucket(ctx context.Context, name string) error {
	b.mu.Lock()
	defer b.mu.Unlock()

	bkt, exists := b.buckets[name]
	if !exists {
		return backend.NewError(backend.ErrNoSuchBucket, "bucket does not exist")
	}

	if len(bkt.objects) > 0 {
		return backend.NewError(backend.ErrBucketNotEmpty, "bucket is not empty")
	}

	delete(b.buckets, name)
	return nil
}

func (b *Backend) ListBuckets(ctx context.Context) ([]backend.BucketInfo, error) {
	b.mu.RLock()
	defer b.mu.RUnlock()

	result := make([]backend.BucketInfo, 0, len(b.buckets))
	for _, bkt := range b.buckets {
		result = append(result, backend.BucketInfo{
			Name:         bkt.name,
			CreationDate: bkt.creationDate,
		})
	}

	sort.Slice(result, func(i, j int) bool {
		return result[i].Name < result[j].Name
	})

	return result, nil
}

func (b *Backend) BucketExists(ctx context.Context, name string) (bool, error) {
	b.mu.RLock()
	defer b.mu.RUnlock()

	_, exists := b.buckets[name]
	return exists, nil
}

func (b *Backend) PutObject(ctx context.Context, bucketName, key string, obj *backend.Object) error {
	b.mu.Lock()
	defer b.mu.Unlock()

	bkt, exists := b.buckets[bucketName]
	if !exists {
		return backend.NewError(backend.ErrNoSuchBucket, "bucket does not exist")
	}

	data, err := io.ReadAll(obj.Body)
	if err != nil {
		return err
	}
	obj.Body.Close()

	etag := fmt.Sprintf("\"%x\"", md5.Sum(data))

	metadata := make(map[string]string)
	for k, v := range obj.Metadata {
		metadata[k] = v
	}

	bkt.objects[key] = &object{
		key:          key,
		data:         data,
		contentType:  obj.ContentType,
		metadata:     metadata,
		lastModified: time.Now().UTC(),
		etag:         etag,
	}

	obj.ETag = etag
	return nil
}

func (b *Backend) GetObject(ctx context.Context, bucketName, key string) (*backend.Object, error) {
	b.mu.RLock()
	defer b.mu.RUnlock()

	bkt, exists := b.buckets[bucketName]
	if !exists {
		return nil, backend.NewError(backend.ErrNoSuchBucket, "bucket does not exist")
	}

	obj, exists := bkt.objects[key]
	if !exists {
		return nil, backend.NewError(backend.ErrNoSuchKey, "object does not exist")
	}

	metadata := make(map[string]string)
	for k, v := range obj.metadata {
		metadata[k] = v
	}

	return &backend.Object{
		Body:        io.NopCloser(bytes.NewReader(obj.data)),
		ContentType: obj.contentType,
		Metadata:    metadata,
		Size:        int64(len(obj.data)),
		ETag:        obj.etag,
	}, nil
}

func (b *Backend) DeleteObject(ctx context.Context, bucketName, key string) error {
	b.mu.Lock()
	defer b.mu.Unlock()

	bkt, exists := b.buckets[bucketName]
	if !exists {
		return backend.NewError(backend.ErrNoSuchBucket, "bucket does not exist")
	}

	// S3 DeleteObject returns success even if key doesn't exist
	delete(bkt.objects, key)
	return nil
}

func (b *Backend) HeadObject(ctx context.Context, bucketName, key string) (*backend.ObjectInfo, error) {
	b.mu.RLock()
	defer b.mu.RUnlock()

	bkt, exists := b.buckets[bucketName]
	if !exists {
		return nil, backend.NewError(backend.ErrNoSuchBucket, "bucket does not exist")
	}

	obj, exists := bkt.objects[key]
	if !exists {
		return nil, backend.NewError(backend.ErrNoSuchKey, "object does not exist")
	}

	metadata := make(map[string]string)
	for k, v := range obj.metadata {
		metadata[k] = v
	}

	return &backend.ObjectInfo{
		Key:          obj.key,
		Size:         int64(len(obj.data)),
		LastModified: obj.lastModified,
		ETag:         obj.etag,
		ContentType:  obj.contentType,
		Metadata:     metadata,
	}, nil
}

func (b *Backend) ListObjects(ctx context.Context, bucketName string, opts backend.ListOptions) (*backend.ListResult, error) {
	b.mu.RLock()
	defer b.mu.RUnlock()

	bkt, exists := b.buckets[bucketName]
	if !exists {
		return nil, backend.NewError(backend.ErrNoSuchBucket, "bucket does not exist")
	}

	maxKeys := opts.MaxKeys
	if maxKeys <= 0 {
		maxKeys = 1000
	}

	// Collect all keys and sort them
	keys := make([]string, 0, len(bkt.objects))
	for k := range bkt.objects {
		if opts.Prefix == "" || strings.HasPrefix(k, opts.Prefix) {
			keys = append(keys, k)
		}
	}
	sort.Strings(keys)

	// Handle continuation token (it's the last key from previous page)
	startIdx := 0
	if opts.ContinuationToken != "" {
		for i, k := range keys {
			if k > opts.ContinuationToken {
				startIdx = i
				break
			}
		}
	}

	result := &backend.ListResult{
		Objects:        make([]backend.ObjectInfo, 0),
		CommonPrefixes: make([]string, 0),
	}

	prefixSet := make(map[string]struct{})
	count := 0

	for i := startIdx; i < len(keys) && count < maxKeys; i++ {
		key := keys[i]
		obj := bkt.objects[key]

		// Handle delimiter for "folder" simulation
		if opts.Delimiter != "" {
			// Get the part after prefix
			afterPrefix := key
			if opts.Prefix != "" {
				afterPrefix = strings.TrimPrefix(key, opts.Prefix)
			}

			// Check if there's a delimiter in the remaining part
			if idx := strings.Index(afterPrefix, opts.Delimiter); idx >= 0 {
				prefix := opts.Prefix + afterPrefix[:idx+len(opts.Delimiter)]
				if _, seen := prefixSet[prefix]; !seen {
					prefixSet[prefix] = struct{}{}
					result.CommonPrefixes = append(result.CommonPrefixes, prefix)
					count++
				}
				continue
			}
		}

		result.Objects = append(result.Objects, backend.ObjectInfo{
			Key:          obj.key,
			Size:         int64(len(obj.data)),
			LastModified: obj.lastModified,
			ETag:         obj.etag,
			ContentType:  obj.contentType,
		})
		count++
	}

	// Check if truncated
	totalMatching := 0
	for _, k := range keys {
		if opts.ContinuationToken == "" || k > opts.ContinuationToken {
			totalMatching++
		}
	}
	if totalMatching > maxKeys {
		result.IsTruncated = true
		if len(result.Objects) > 0 {
			result.NextContinuationToken = result.Objects[len(result.Objects)-1].Key
		} else if len(result.CommonPrefixes) > 0 {
			result.NextContinuationToken = result.CommonPrefixes[len(result.CommonPrefixes)-1]
		}
	}

	return result, nil
}
