package simss_test

import (
	"bytes"
	"context"
	"io"
	"strings"
	"testing"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/config"
	"github.com/aws/aws-sdk-go-v2/credentials"
	"github.com/aws/aws-sdk-go-v2/service/s3"
	"github.com/jpittis/simss"
)

func newTestClient(t *testing.T, server *simss.Server) *s3.Client {
	t.Helper()

	cfg, err := config.LoadDefaultConfig(
		context.Background(),
		config.WithCredentialsProvider(
			credentials.NewStaticCredentialsProvider("TEST", "TEST", ""),
		),
		config.WithRegion("us-east-1"),
	)
	if err != nil {
		t.Fatalf("failed to load config: %v", err)
	}

	return s3.NewFromConfig(cfg, func(o *s3.Options) {
		o.BaseEndpoint = aws.String(server.URL())
		o.UsePathStyle = true
	})
}

func TestCreateBucket(t *testing.T) {
	server := simss.NewServer()
	defer server.Close()

	client := newTestClient(t, server)

	_, err := client.CreateBucket(context.Background(), &s3.CreateBucketInput{
		Bucket: aws.String("test-bucket"),
	})
	if err != nil {
		t.Fatalf("CreateBucket failed: %v", err)
	}

	// Verify bucket exists via ListBuckets
	buckets, err := server.Backend.ListBuckets(context.Background())
	if err != nil {
		t.Fatalf("ListBuckets failed: %v", err)
	}
	if len(buckets) != 1 {
		t.Fatalf("expected 1 bucket, got %d", len(buckets))
	}
	if buckets[0].Name != "test-bucket" {
		t.Fatalf("expected bucket name 'test-bucket', got '%s'", buckets[0].Name)
	}
}

func TestCreateBucketInvalidName(t *testing.T) {
	server := simss.NewServer()
	defer server.Close()

	client := newTestClient(t, server)

	_, err := client.CreateBucket(context.Background(), &s3.CreateBucketInput{
		Bucket: aws.String("Invalid_Bucket_Name"),
	})
	if err == nil {
		t.Fatal("expected error for invalid bucket name")
	}
}

func TestListBuckets(t *testing.T) {
	server := simss.NewServer()
	defer server.Close()

	client := newTestClient(t, server)

	// Create some buckets
	for _, name := range []string{"bucket-a", "bucket-b", "bucket-c"} {
		_, err := client.CreateBucket(context.Background(), &s3.CreateBucketInput{
			Bucket: aws.String(name),
		})
		if err != nil {
			t.Fatalf("CreateBucket failed: %v", err)
		}
	}

	// List buckets via SDK
	result, err := client.ListBuckets(context.Background(), &s3.ListBucketsInput{})
	if err != nil {
		t.Fatalf("ListBuckets failed: %v", err)
	}

	if len(result.Buckets) != 3 {
		t.Fatalf("expected 3 buckets, got %d", len(result.Buckets))
	}

	names := make([]string, len(result.Buckets))
	for i, b := range result.Buckets {
		names[i] = *b.Name
	}

	expected := []string{"bucket-a", "bucket-b", "bucket-c"}
	for i, name := range expected {
		if names[i] != name {
			t.Errorf("expected bucket[%d] = '%s', got '%s'", i, name, names[i])
		}
	}
}

func TestDeleteBucket(t *testing.T) {
	server := simss.NewServer()
	defer server.Close()

	client := newTestClient(t, server)

	// Create bucket
	_, err := client.CreateBucket(context.Background(), &s3.CreateBucketInput{
		Bucket: aws.String("test-bucket"),
	})
	if err != nil {
		t.Fatalf("CreateBucket failed: %v", err)
	}

	// Delete bucket
	_, err = client.DeleteBucket(context.Background(), &s3.DeleteBucketInput{
		Bucket: aws.String("test-bucket"),
	})
	if err != nil {
		t.Fatalf("DeleteBucket failed: %v", err)
	}

	// Verify bucket is gone
	buckets, err := server.Backend.ListBuckets(context.Background())
	if err != nil {
		t.Fatalf("ListBuckets failed: %v", err)
	}
	if len(buckets) != 0 {
		t.Fatalf("expected 0 buckets, got %d", len(buckets))
	}
}

func TestDeleteBucketNotEmpty(t *testing.T) {
	server := simss.NewServer()
	defer server.Close()

	client := newTestClient(t, server)

	// Create bucket and put object
	_, err := client.CreateBucket(context.Background(), &s3.CreateBucketInput{
		Bucket: aws.String("test-bucket"),
	})
	if err != nil {
		t.Fatalf("CreateBucket failed: %v", err)
	}

	_, err = client.PutObject(context.Background(), &s3.PutObjectInput{
		Bucket: aws.String("test-bucket"),
		Key:    aws.String("test-key"),
		Body:   strings.NewReader("test content"),
	})
	if err != nil {
		t.Fatalf("PutObject failed: %v", err)
	}

	// Try to delete non-empty bucket
	_, err = client.DeleteBucket(context.Background(), &s3.DeleteBucketInput{
		Bucket: aws.String("test-bucket"),
	})
	if err == nil {
		t.Fatal("expected error when deleting non-empty bucket")
	}
}

func TestPutAndGetObject(t *testing.T) {
	server := simss.NewServer()
	defer server.Close()

	client := newTestClient(t, server)

	// Create bucket
	_, err := client.CreateBucket(context.Background(), &s3.CreateBucketInput{
		Bucket: aws.String("test-bucket"),
	})
	if err != nil {
		t.Fatalf("CreateBucket failed: %v", err)
	}

	// Put object
	content := "hello, world!"
	putResult, err := client.PutObject(context.Background(), &s3.PutObjectInput{
		Bucket:      aws.String("test-bucket"),
		Key:         aws.String("test-key"),
		Body:        strings.NewReader(content),
		ContentType: aws.String("text/plain"),
	})
	if err != nil {
		t.Fatalf("PutObject failed: %v", err)
	}

	if putResult.ETag == nil || *putResult.ETag == "" {
		t.Error("expected ETag in PutObject response")
	}

	// Get object
	getResult, err := client.GetObject(context.Background(), &s3.GetObjectInput{
		Bucket: aws.String("test-bucket"),
		Key:    aws.String("test-key"),
	})
	if err != nil {
		t.Fatalf("GetObject failed: %v", err)
	}
	defer getResult.Body.Close()

	body, err := io.ReadAll(getResult.Body)
	if err != nil {
		t.Fatalf("failed to read body: %v", err)
	}

	if string(body) != content {
		t.Errorf("expected content '%s', got '%s'", content, string(body))
	}

	if getResult.ContentType == nil || *getResult.ContentType != "text/plain" {
		t.Errorf("expected content type 'text/plain', got '%v'", getResult.ContentType)
	}
}

func TestHeadObject(t *testing.T) {
	server := simss.NewServer()
	defer server.Close()

	client := newTestClient(t, server)

	// Create bucket and put object
	_, err := client.CreateBucket(context.Background(), &s3.CreateBucketInput{
		Bucket: aws.String("test-bucket"),
	})
	if err != nil {
		t.Fatalf("CreateBucket failed: %v", err)
	}

	content := "test content"
	_, err = client.PutObject(context.Background(), &s3.PutObjectInput{
		Bucket:      aws.String("test-bucket"),
		Key:         aws.String("test-key"),
		Body:        strings.NewReader(content),
		ContentType: aws.String("text/plain"),
	})
	if err != nil {
		t.Fatalf("PutObject failed: %v", err)
	}

	// Head object
	headResult, err := client.HeadObject(context.Background(), &s3.HeadObjectInput{
		Bucket: aws.String("test-bucket"),
		Key:    aws.String("test-key"),
	})
	if err != nil {
		t.Fatalf("HeadObject failed: %v", err)
	}

	if headResult.ContentLength == nil || *headResult.ContentLength != int64(len(content)) {
		t.Errorf("expected content length %d, got %v", len(content), headResult.ContentLength)
	}

	if headResult.ContentType == nil || *headResult.ContentType != "text/plain" {
		t.Errorf("expected content type 'text/plain', got '%v'", headResult.ContentType)
	}

	if headResult.ETag == nil || *headResult.ETag == "" {
		t.Error("expected ETag in HeadObject response")
	}
}

func TestDeleteObject(t *testing.T) {
	server := simss.NewServer()
	defer server.Close()

	client := newTestClient(t, server)

	// Create bucket and put object
	_, err := client.CreateBucket(context.Background(), &s3.CreateBucketInput{
		Bucket: aws.String("test-bucket"),
	})
	if err != nil {
		t.Fatalf("CreateBucket failed: %v", err)
	}

	_, err = client.PutObject(context.Background(), &s3.PutObjectInput{
		Bucket: aws.String("test-bucket"),
		Key:    aws.String("test-key"),
		Body:   strings.NewReader("test content"),
	})
	if err != nil {
		t.Fatalf("PutObject failed: %v", err)
	}

	// Delete object
	_, err = client.DeleteObject(context.Background(), &s3.DeleteObjectInput{
		Bucket: aws.String("test-bucket"),
		Key:    aws.String("test-key"),
	})
	if err != nil {
		t.Fatalf("DeleteObject failed: %v", err)
	}

	// Verify object is gone
	_, err = client.GetObject(context.Background(), &s3.GetObjectInput{
		Bucket: aws.String("test-bucket"),
		Key:    aws.String("test-key"),
	})
	if err == nil {
		t.Fatal("expected error when getting deleted object")
	}
}

func TestListObjectsV2(t *testing.T) {
	server := simss.NewServer()
	defer server.Close()

	client := newTestClient(t, server)

	// Create bucket
	_, err := client.CreateBucket(context.Background(), &s3.CreateBucketInput{
		Bucket: aws.String("test-bucket"),
	})
	if err != nil {
		t.Fatalf("CreateBucket failed: %v", err)
	}

	// Put some objects
	objects := []string{"a/1.txt", "a/2.txt", "b/1.txt", "c.txt"}
	for _, key := range objects {
		_, err = client.PutObject(context.Background(), &s3.PutObjectInput{
			Bucket: aws.String("test-bucket"),
			Key:    aws.String(key),
			Body:   strings.NewReader("content"),
		})
		if err != nil {
			t.Fatalf("PutObject failed: %v", err)
		}
	}

	// List all objects
	result, err := client.ListObjectsV2(context.Background(), &s3.ListObjectsV2Input{
		Bucket: aws.String("test-bucket"),
	})
	if err != nil {
		t.Fatalf("ListObjectsV2 failed: %v", err)
	}

	if len(result.Contents) != 4 {
		t.Errorf("expected 4 objects, got %d", len(result.Contents))
	}

	// List with prefix
	result, err = client.ListObjectsV2(context.Background(), &s3.ListObjectsV2Input{
		Bucket: aws.String("test-bucket"),
		Prefix: aws.String("a/"),
	})
	if err != nil {
		t.Fatalf("ListObjectsV2 with prefix failed: %v", err)
	}

	if len(result.Contents) != 2 {
		t.Errorf("expected 2 objects with prefix 'a/', got %d", len(result.Contents))
	}

	// List with delimiter (folder simulation)
	result, err = client.ListObjectsV2(context.Background(), &s3.ListObjectsV2Input{
		Bucket:    aws.String("test-bucket"),
		Delimiter: aws.String("/"),
	})
	if err != nil {
		t.Fatalf("ListObjectsV2 with delimiter failed: %v", err)
	}

	if len(result.Contents) != 1 {
		t.Errorf("expected 1 object at root level, got %d", len(result.Contents))
	}

	if len(result.CommonPrefixes) != 2 {
		t.Errorf("expected 2 common prefixes, got %d", len(result.CommonPrefixes))
	}
}

func TestListObjectsV2Pagination(t *testing.T) {
	server := simss.NewServer()
	defer server.Close()

	client := newTestClient(t, server)

	// Create bucket
	_, err := client.CreateBucket(context.Background(), &s3.CreateBucketInput{
		Bucket: aws.String("test-bucket"),
	})
	if err != nil {
		t.Fatalf("CreateBucket failed: %v", err)
	}

	// Put 5 objects
	for i := 0; i < 5; i++ {
		_, err = client.PutObject(context.Background(), &s3.PutObjectInput{
			Bucket: aws.String("test-bucket"),
			Key:    aws.String("key" + string(rune('a'+i))),
			Body:   strings.NewReader("content"),
		})
		if err != nil {
			t.Fatalf("PutObject failed: %v", err)
		}
	}

	// List with max keys = 2
	result, err := client.ListObjectsV2(context.Background(), &s3.ListObjectsV2Input{
		Bucket:  aws.String("test-bucket"),
		MaxKeys: aws.Int32(2),
	})
	if err != nil {
		t.Fatalf("ListObjectsV2 failed: %v", err)
	}

	if len(result.Contents) != 2 {
		t.Errorf("expected 2 objects, got %d", len(result.Contents))
	}

	if !*result.IsTruncated {
		t.Error("expected IsTruncated to be true")
	}

	if result.NextContinuationToken == nil || *result.NextContinuationToken == "" {
		t.Error("expected NextContinuationToken")
	}

	// Get next page
	result2, err := client.ListObjectsV2(context.Background(), &s3.ListObjectsV2Input{
		Bucket:            aws.String("test-bucket"),
		MaxKeys:           aws.Int32(2),
		ContinuationToken: result.NextContinuationToken,
	})
	if err != nil {
		t.Fatalf("ListObjectsV2 failed: %v", err)
	}

	if len(result2.Contents) != 2 {
		t.Errorf("expected 2 objects in second page, got %d", len(result2.Contents))
	}
}

func TestObjectMetadata(t *testing.T) {
	server := simss.NewServer()
	defer server.Close()

	client := newTestClient(t, server)

	// Create bucket
	_, err := client.CreateBucket(context.Background(), &s3.CreateBucketInput{
		Bucket: aws.String("test-bucket"),
	})
	if err != nil {
		t.Fatalf("CreateBucket failed: %v", err)
	}

	// Put object with metadata
	_, err = client.PutObject(context.Background(), &s3.PutObjectInput{
		Bucket: aws.String("test-bucket"),
		Key:    aws.String("test-key"),
		Body:   strings.NewReader("content"),
		Metadata: map[string]string{
			"custom-key": "custom-value",
		},
	})
	if err != nil {
		t.Fatalf("PutObject failed: %v", err)
	}

	// Get object and check metadata
	result, err := client.GetObject(context.Background(), &s3.GetObjectInput{
		Bucket: aws.String("test-bucket"),
		Key:    aws.String("test-key"),
	})
	if err != nil {
		t.Fatalf("GetObject failed: %v", err)
	}
	defer result.Body.Close()

	if result.Metadata["custom-key"] != "custom-value" {
		t.Errorf("expected metadata 'custom-key' = 'custom-value', got '%s'", result.Metadata["custom-key"])
	}
}

func TestGetObjectNotFound(t *testing.T) {
	server := simss.NewServer()
	defer server.Close()

	client := newTestClient(t, server)

	// Create bucket
	_, err := client.CreateBucket(context.Background(), &s3.CreateBucketInput{
		Bucket: aws.String("test-bucket"),
	})
	if err != nil {
		t.Fatalf("CreateBucket failed: %v", err)
	}

	// Try to get non-existent object
	_, err = client.GetObject(context.Background(), &s3.GetObjectInput{
		Bucket: aws.String("test-bucket"),
		Key:    aws.String("nonexistent"),
	})
	if err == nil {
		t.Fatal("expected error for non-existent object")
	}
}

func TestLargeObject(t *testing.T) {
	server := simss.NewServer()
	defer server.Close()

	client := newTestClient(t, server)

	// Create bucket
	_, err := client.CreateBucket(context.Background(), &s3.CreateBucketInput{
		Bucket: aws.String("test-bucket"),
	})
	if err != nil {
		t.Fatalf("CreateBucket failed: %v", err)
	}

	// Put large object (1MB)
	data := bytes.Repeat([]byte("x"), 1024*1024)
	_, err = client.PutObject(context.Background(), &s3.PutObjectInput{
		Bucket: aws.String("test-bucket"),
		Key:    aws.String("large-object"),
		Body:   bytes.NewReader(data),
	})
	if err != nil {
		t.Fatalf("PutObject failed: %v", err)
	}

	// Get and verify
	result, err := client.GetObject(context.Background(), &s3.GetObjectInput{
		Bucket: aws.String("test-bucket"),
		Key:    aws.String("large-object"),
	})
	if err != nil {
		t.Fatalf("GetObject failed: %v", err)
	}
	defer result.Body.Close()

	body, err := io.ReadAll(result.Body)
	if err != nil {
		t.Fatalf("failed to read body: %v", err)
	}

	if len(body) != len(data) {
		t.Errorf("expected %d bytes, got %d", len(data), len(body))
	}
}

func TestHeadBucket(t *testing.T) {
	server := simss.NewServer()
	defer server.Close()

	client := newTestClient(t, server)

	// Create bucket
	_, err := client.CreateBucket(context.Background(), &s3.CreateBucketInput{
		Bucket: aws.String("test-bucket"),
	})
	if err != nil {
		t.Fatalf("CreateBucket failed: %v", err)
	}

	// Head bucket - should succeed
	_, err = client.HeadBucket(context.Background(), &s3.HeadBucketInput{
		Bucket: aws.String("test-bucket"),
	})
	if err != nil {
		t.Fatalf("HeadBucket failed: %v", err)
	}
}

func TestHeadBucketNotFound(t *testing.T) {
	server := simss.NewServer()
	defer server.Close()

	client := newTestClient(t, server)

	// Head non-existent bucket - should fail
	_, err := client.HeadBucket(context.Background(), &s3.HeadBucketInput{
		Bucket: aws.String("nonexistent-bucket"),
	})
	if err == nil {
		t.Fatal("expected error for non-existent bucket")
	}
}

func TestCreateBucketAlreadyExists(t *testing.T) {
	server := simss.NewServer()
	defer server.Close()

	client := newTestClient(t, server)

	// Create bucket
	_, err := client.CreateBucket(context.Background(), &s3.CreateBucketInput{
		Bucket: aws.String("test-bucket"),
	})
	if err != nil {
		t.Fatalf("CreateBucket failed: %v", err)
	}

	// Try to create same bucket again
	_, err = client.CreateBucket(context.Background(), &s3.CreateBucketInput{
		Bucket: aws.String("test-bucket"),
	})
	if err == nil {
		t.Fatal("expected error for duplicate bucket creation")
	}
}

func TestDeleteBucketNotFound(t *testing.T) {
	server := simss.NewServer()
	defer server.Close()

	client := newTestClient(t, server)

	// Try to delete non-existent bucket
	_, err := client.DeleteBucket(context.Background(), &s3.DeleteBucketInput{
		Bucket: aws.String("nonexistent-bucket"),
	})
	if err == nil {
		t.Fatal("expected error for non-existent bucket")
	}
}

func TestBucketNameValidation(t *testing.T) {
	server := simss.NewServer()
	defer server.Close()

	client := newTestClient(t, server)

	tests := []struct {
		name        string
		bucketName  string
		shouldError bool
	}{
		{"too short", "ab", true},
		{"consecutive periods", "test..bucket", true},
		{"uppercase", "Test-Bucket", true},
		{"starts with hyphen", "-test-bucket", true},
		{"ends with hyphen", "test-bucket-", true},
		{"valid name", "my-valid-bucket", false},
		{"valid with periods", "my.valid.bucket", false},
		{"valid with numbers", "bucket123", false},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			_, err := client.CreateBucket(context.Background(), &s3.CreateBucketInput{
				Bucket: aws.String(tc.bucketName),
			})
			if tc.shouldError && err == nil {
				t.Errorf("expected error for bucket name '%s'", tc.bucketName)
			}
			if !tc.shouldError && err != nil {
				t.Errorf("unexpected error for bucket name '%s': %v", tc.bucketName, err)
			}
		})
	}
}

func TestPutObjectNonExistentBucket(t *testing.T) {
	server := simss.NewServer()
	defer server.Close()

	client := newTestClient(t, server)

	// Try to put object in non-existent bucket
	_, err := client.PutObject(context.Background(), &s3.PutObjectInput{
		Bucket: aws.String("nonexistent-bucket"),
		Key:    aws.String("test-key"),
		Body:   strings.NewReader("content"),
	})
	if err == nil {
		t.Fatal("expected error for non-existent bucket")
	}
}

func TestGetObjectNonExistentBucket(t *testing.T) {
	server := simss.NewServer()
	defer server.Close()

	client := newTestClient(t, server)

	// Try to get object from non-existent bucket
	_, err := client.GetObject(context.Background(), &s3.GetObjectInput{
		Bucket: aws.String("nonexistent-bucket"),
		Key:    aws.String("test-key"),
	})
	if err == nil {
		t.Fatal("expected error for non-existent bucket")
	}
}

func TestDeleteObjectNonExistentBucket(t *testing.T) {
	server := simss.NewServer()
	defer server.Close()

	client := newTestClient(t, server)

	// Try to delete object from non-existent bucket
	_, err := client.DeleteObject(context.Background(), &s3.DeleteObjectInput{
		Bucket: aws.String("nonexistent-bucket"),
		Key:    aws.String("test-key"),
	})
	if err == nil {
		t.Fatal("expected error for non-existent bucket")
	}
}

func TestHeadObjectNonExistentBucket(t *testing.T) {
	server := simss.NewServer()
	defer server.Close()

	client := newTestClient(t, server)

	// Try to head object from non-existent bucket
	_, err := client.HeadObject(context.Background(), &s3.HeadObjectInput{
		Bucket: aws.String("nonexistent-bucket"),
		Key:    aws.String("test-key"),
	})
	if err == nil {
		t.Fatal("expected error for non-existent bucket")
	}
}

func TestHeadObjectNotFound(t *testing.T) {
	server := simss.NewServer()
	defer server.Close()

	client := newTestClient(t, server)

	// Create bucket
	_, err := client.CreateBucket(context.Background(), &s3.CreateBucketInput{
		Bucket: aws.String("test-bucket"),
	})
	if err != nil {
		t.Fatalf("CreateBucket failed: %v", err)
	}

	// Try to head non-existent object
	_, err = client.HeadObject(context.Background(), &s3.HeadObjectInput{
		Bucket: aws.String("test-bucket"),
		Key:    aws.String("nonexistent-key"),
	})
	if err == nil {
		t.Fatal("expected error for non-existent object")
	}
}

func TestListObjectsNonExistentBucket(t *testing.T) {
	server := simss.NewServer()
	defer server.Close()

	client := newTestClient(t, server)

	// Try to list objects from non-existent bucket
	_, err := client.ListObjectsV2(context.Background(), &s3.ListObjectsV2Input{
		Bucket: aws.String("nonexistent-bucket"),
	})
	if err == nil {
		t.Fatal("expected error for non-existent bucket")
	}
}

func TestHeadObjectWithMetadata(t *testing.T) {
	server := simss.NewServer()
	defer server.Close()

	client := newTestClient(t, server)

	// Create bucket
	_, err := client.CreateBucket(context.Background(), &s3.CreateBucketInput{
		Bucket: aws.String("test-bucket"),
	})
	if err != nil {
		t.Fatalf("CreateBucket failed: %v", err)
	}

	// Put object with metadata
	content := "test content"
	_, err = client.PutObject(context.Background(), &s3.PutObjectInput{
		Bucket:      aws.String("test-bucket"),
		Key:         aws.String("test-key"),
		Body:        strings.NewReader(content),
		ContentType: aws.String("text/plain"),
		Metadata: map[string]string{
			"custom-key": "custom-value",
		},
	})
	if err != nil {
		t.Fatalf("PutObject failed: %v", err)
	}

	// Head object and verify metadata
	result, err := client.HeadObject(context.Background(), &s3.HeadObjectInput{
		Bucket: aws.String("test-bucket"),
		Key:    aws.String("test-key"),
	})
	if err != nil {
		t.Fatalf("HeadObject failed: %v", err)
	}

	if result.ContentLength == nil || *result.ContentLength != int64(len(content)) {
		t.Errorf("expected content length %d, got %v", len(content), result.ContentLength)
	}

	if result.ContentType == nil || *result.ContentType != "text/plain" {
		t.Errorf("expected content type 'text/plain', got %v", result.ContentType)
	}

	if result.Metadata["custom-key"] != "custom-value" {
		t.Errorf("expected metadata 'custom-key' = 'custom-value', got '%s'", result.Metadata["custom-key"])
	}
}
