# SIMSS: Simple In-Memory S3 Server

**Goal**: A lightweight Go library that provides an in-memory S3 implementation for testing. Users install the official AWS S3 SDK v2 client and configure it to talk to our in-memory server using Go's `httptest.Server`.

## Design Philosophy

**Realism over mocking**: This library exercises the full AWS SDK code path (serialization, HTTP transport, deserialization, error handling) with only the network call intercepted. This gives users confidence that code tested against SIMSS will work with real S3.

**Minimal API surface**: Users should be able to set up a test server in 3-5 lines of code, then use the AWS SDK exactly as they would in production.

## Architecture Overview

```
User's Test Code
    ↓
AWS SDK v2 Client (official, real)
    ↓ (serializes to XML, signs request)
httptest.Server (Go standard library)
    ↓
SIMSS HTTP Handler (our code)
    ↓ (parses S3 REST XML protocol)
SIMSS Backend Interface (our code)
    ↓
In-Memory Backend Implementation (our code)
    (stores buckets/objects in maps)
```

### Why HTTP/XML Instead of Mocking?

**Alternative considered**: Use SDK v2 middleware (Finalize step) to intercept requests after serialization but before HTTP. This would skip implementing the XML protocol.

**Why we chose HTTP/XML**:
1. **Maximum test coverage** - Exercises full SDK code path: serialization, HTTP transport, signing, deserialization
2. **Real-world fidelity** - If tests pass with SIMSS, the code will work with real S3
3. **Catches serialization bugs** - XML struct tags, S3-specific formatting, error response parsing
4. **Manageable complexity** - ~200-300 lines of XML struct definitions (can reference gofakes3)
5. **Validates S3 compatibility** - Enforces bucket naming rules, error codes, response formats

**What we'd lose with middleware mocking**:
- XML serialization/deserialization testing
- HTTP request construction and header handling
- S3 error response parsing
- Real-world edge cases (Content-Type, ETags, metadata headers)

### Key Technical Decisions

1. **HTTP-based integration**: Use `httptest.NewServer` with an `http.Handler` that implements the S3 REST XML protocol
2. **Path-style URLs**: Configure SDK with `UsePathStyle: true` to use `http://localhost/bucket/key` instead of virtual-hosted style
3. **Backend interface**: Define a storage backend interface so users could swap in custom implementations if needed
4. **Minimal AWS SDK wrapping**: Users configure the SDK themselves; we just provide the server
5. **Enforce S3 rules**: Validate bucket names, error codes, and other S3 constraints to prevent false positives in tests

## Implementation Phases

### Phase 1: Interface Definition & Project Structure

**Deliverables:**
- Project directory structure
- Backend storage interface definition
- HTTP handler skeleton

**Directory Structure:**
```
simss/
├── PLAN.md               # This file
├── go.mod                # Module definition
├── backend/              # Storage backend interface and implementations
│   ├── backend.go        # Backend interface definition
│   └── memory/           # In-memory implementation
│       ├── memory.go     # Main in-memory backend
│       └── memory_test.go
├── server/               # HTTP server implementation
│   ├── server.go         # Main HTTP handler and routing
│   ├── request.go        # Request parsing utilities
│   ├── response.go       # Response/XML serialization utilities
│   └── operations.go     # S3 operation handlers (to be expanded)
├── protocol/             # S3 protocol types and serialization
│   ├── types.go          # Common XML types (Error, Bucket, Object, etc.)
│   └── xml.go            # XML marshaling/unmarshaling helpers
└── simss.go              # Top-level API (NewServer helper)
```

**Backend Interface (backend/backend.go):**
```go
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

type Object struct {
    Body        io.ReadCloser
    ContentType string
    Metadata    map[string]string
    Size        int64
}

type ObjectInfo struct {
    Key          string
    Size         int64
    LastModified time.Time
    ETag         string
    ContentType  string
}

type BucketInfo struct {
    Name         string
    CreationDate time.Time
}

type ListOptions struct {
    Prefix      string
    Delimiter   string
    MaxKeys     int
    StartAfter  string
}

type ListResult struct {
    Objects        []ObjectInfo
    CommonPrefixes []string
    IsTruncated    bool
    NextMarker     string
}
```

**Top-level API (simss.go):**
```go
package simss

// NewServer creates a new httptest.Server running the in-memory S3 implementation
func NewServer() *Server {
    backend := memory.New()
    handler := server.New(backend)
    ts := httptest.NewServer(handler)
    return &Server{
        HTTPServer: ts,
        Backend:    backend,
    }
}

type Server struct {
    HTTPServer *httptest.Server
    Backend    backend.Backend
}

func (s *Server) Close() {
    s.HTTPServer.Close()
}

func (s *Server) URL() string {
    return s.HTTPServer.URL
}
```

### Phase 2: Test Harness & Development Workflow

**Deliverables:**
- Helper function to create AWS SDK v2 client configured for SIMSS
- Basic integration tests for each operation

**Test Helper (simss_test.go or separate testing package):**
```go
func newTestClient(t *testing.T, server *Server) *s3.Client {
    cfg, err := config.LoadDefaultConfig(
        context.Background(),
        config.WithCredentialsProvider(
            credentials.NewStaticCredentialsProvider("TEST", "TEST", ""),
        ),
        config.WithRegion("us-east-1"),
    )
    require.NoError(t, err)

    return s3.NewFromConfig(cfg, func(o *s3.Options) {
        o.BaseEndpoint = aws.String(server.URL())
        o.UsePathStyle = true
    })
}
```

**Test Structure (example_test.go):**
```go
func TestCreateBucket(t *testing.T) {
    server := simss.NewServer()
    defer server.Close()

    client := newTestClient(t, server)

    _, err := client.CreateBucket(context.Background(), &s3.CreateBucketInput{
        Bucket: aws.String("test-bucket"),
    })
    require.NoError(t, err)

    // Verify bucket exists
    buckets, err := server.Backend.ListBuckets(context.Background())
    require.NoError(t, err)
    require.Len(t, buckets, 1)
    require.Equal(t, "test-bucket", buckets[0].Name)
}
```

**Development Workflow:**
1. Write a failing integration test for an S3 operation (using real AWS SDK)
2. Implement the HTTP handler for that operation
3. Implement the backend method
4. Test passes → move to next operation

**Operation Implementation Order:**
1. CreateBucket (simplest, no request body)
2. ListBuckets (simple response serialization)
3. PutObject (handle binary body, ETags, metadata)
4. GetObject (stream response body)
5. HeadObject (no body, just headers)
6. ListObjectsV2 (complex XML response, pagination)
7. DeleteObject (handle 404 edge cases)
8. DeleteBucket (handle non-empty bucket errors)

### Phase 3: Core Implementation

**Deliverables:**
- Complete in-memory backend implementation
- HTTP request routing and parsing
- S3 REST XML protocol implementation for all 8 operations
- Comprehensive test coverage

**In-Memory Backend (backend/memory/memory.go):**
```go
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
```

**HTTP Handler (server/server.go):**
```go
type Handler struct {
    backend backend.Backend
}

func (h *Handler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
    // Parse request: extract bucket, key, operation
    req := parseRequest(r)

    // Route to appropriate handler
    switch {
    case req.isBucketList():
        h.handleListBuckets(w, r, req)
    case req.isObjectOperation():
        h.handleObjectOperation(w, r, req)
    case req.isBucketOperation():
        h.handleBucketOperation(w, r, req)
    default:
        h.writeError(w, "MethodNotAllowed", 405)
    }
}
```

**S3 Protocol Types (protocol/types.go):**
```go
// S3 Error Response
type ErrorResponse struct {
    XMLName xml.Name `xml:"Error"`
    Code    string   `xml:"Code"`
    Message string   `xml:"Message"`
    RequestID string `xml:"RequestId"`
}

// ListBucketsResult
type ListAllMyBucketsResult struct {
    XMLName xml.Name `xml:"ListAllMyBucketsResult"`
    Owner   Owner    `xml:"Owner"`
    Buckets Buckets  `xml:"Buckets"`
}

type Buckets struct {
    Buckets []Bucket `xml:"Bucket"`
}

type Bucket struct {
    Name         string    `xml:"Name"`
    CreationDate time.Time `xml:"CreationDate"`
}

// ListObjectsV2Result
type ListBucketResult struct {
    XMLName        xml.Name `xml:"ListBucketResult"`
    Name           string   `xml:"Name"`
    Prefix         string   `xml:"Prefix,omitempty"`
    MaxKeys        int      `xml:"MaxKeys"`
    IsTruncated    bool     `xml:"IsTruncated"`
    Contents       []Object `xml:"Contents"`
    CommonPrefixes []CommonPrefix `xml:"CommonPrefixes,omitempty"`
}

type Object struct {
    Key          string    `xml:"Key"`
    LastModified time.Time `xml:"LastModified"`
    ETag         string    `xml:"ETag"`
    Size         int64     `xml:"Size"`
    StorageClass string    `xml:"StorageClass"`
}
```

**Request Parsing (server/request.go):**
- Parse path-style URLs: `/bucket-name/object-key`
- Extract query parameters (prefix, delimiter, max-keys, etc.)
- Determine operation from HTTP method + path structure
- Handle both `/{bucket}` and `/{bucket}/{key}` patterns

**Response Utilities (server/response.go):**
- XML serialization with proper S3 formatting
- Error response formatting (S3 uses specific error codes)
- ETag generation (MD5 hash of content)
- Header population (Content-Type, Content-Length, x-amz-* headers)

### Implementation Details & Edge Cases

**ETag Generation:**
- Use MD5 hash of object content: `fmt.Sprintf("\"%x\"", md5.Sum(data))`
- Include quotes in ETag value per S3 spec

**Error Codes (S3-specific):**
- NoSuchBucket: Bucket doesn't exist (404)
- NoSuchKey: Object doesn't exist (404)
- BucketAlreadyExists: Bucket name conflict (409)
- BucketNotEmpty: DeleteBucket on non-empty bucket (409)
- InvalidBucketName: Invalid bucket naming (400)

**Request Parsing Edge Cases:**
- Root path `/` → ListBuckets
- `/{bucket}` → bucket operation (method determines create/delete/list)
- `/{bucket}/` → ListObjects (trailing slash)
- `/{bucket}/{key}` → object operation
- `/{bucket}/{prefix}/{key}` → object with slashes in key

**ListObjectsV2 Complexity:**
- Support prefix filtering
- Support delimiter (for "folder" simulation)
- Pagination with ContinuationToken
- MaxKeys limiting (default 1000)

**Content-Type Handling:**
- Store Content-Type from PutObject request
- Return it in GetObject response
- Default to `application/octet-stream` if not specified

**Metadata:**
- Parse `x-amz-meta-*` headers from PutObject
- Store as key-value pairs
- Return in GetObject response headers

## Testing Strategy

### Unit Tests
- Each backend operation tested in isolation
- Request parsing logic
- XML serialization/deserialization
- Error response formatting

### Integration Tests
- Use real AWS SDK v2 client for all tests
- Test each operation: CreateBucket, DeleteBucket, ListBuckets, PutObject, GetObject, HeadObject, DeleteObject, ListObjectsV2
- Test error cases (bucket doesn't exist, object doesn't exist)
- Test edge cases (empty bucket list, large object, special characters in keys)

### Compatibility Tests
- Compare SIMSS responses to real S3 responses (manual verification)
- Ensure XML structure matches S3 exactly
- Validate headers match S3 behavior

## Out of Scope (Future Work)

The following S3 features are **not** included in the initial implementation:
- Multipart uploads
- Versioning
- Access control (ACLs, bucket policies)
- Encryption
- Cross-region replication
- Lifecycle policies
- Object locking
- Event notifications
- Presigned URLs
- Range requests (partial object downloads)
- Conditional requests (If-Match, If-None-Match)

These can be added incrementally in future versions if needed.

## Design Decisions

1. **Bucket naming validation**: Enforce S3 bucket naming rules (lowercase, no underscores, 3-63 chars, etc.) to prevent false positives - tests should fail if bucket names would be rejected by real S3

2. **Concurrency**: In-memory backend must be thread-safe using `sync.RWMutex` to allow concurrent reads

3. **Object size limits**: No size limits for testing (users may want to test edge cases beyond S3's 5GB limit)

4. **Credentials validation**: Accept anything (authentication is out of scope)

5. **Region handling**: Ignore region (single in-memory instance)
