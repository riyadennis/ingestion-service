package business

import (
	"bytes"
	"context"
	"errors"
	"io"
	"strings"
	"testing"
	"time"

	"github.com/minio/minio-go/v7"
	"github.com/stretchr/testify/assert"
)

// mockStorage implements the Storage seam so Upload can be exercised without a
// real MinIO client. It records the object name it was asked to store.
type mockStorage struct {
	uploadInfo minio.UploadInfo
	err        error
	getErr     error
	gotObject  string
	gotBucket  string
}

func (m *mockStorage) FPutObject(_ context.Context, bucketName,
	objectName, _ string, _ minio.PutObjectOptions) (minio.UploadInfo, error) {
	m.gotBucket = bucketName
	m.gotObject = objectName
	return m.uploadInfo, m.err
}

// GetObject satisfies the Storage seam. A happy-path *minio.Object cannot be
// constructed outside the client, so the mock only exercises the error path;
// Fetch's success path is covered by newFileContent's own test.
func (m *mockStorage) GetObject(_ context.Context, _,
	_ string, _ minio.GetObjectOptions) (*minio.Object, error) {
	return nil, m.getErr
}

func TestUpload(t *testing.T) {
	scenarios := []struct {
		name          string
		contentType   string
		size          int64
		body          string
		storage       *mockStorage
		expectedError error
		// expectedExt is the extension the generated object name should carry.
		expectedExt string
	}{
		{
			name:          "unsupported content type",
			contentType:   "text/plain",
			size:          5,
			body:          "hello",
			storage:       &mockStorage{},
			expectedError: errUnsupportedFileType,
		},
		{
			name:          "short read when size exceeds body",
			contentType:   "image/png",
			size:          100,
			body:          "tiny",
			storage:       &mockStorage{},
			expectedError: io.ErrUnexpectedEOF,
		},
		{
			name:          "storage failure is propagated",
			contentType:   "image/jpeg",
			size:          5,
			body:          "hello",
			storage:       &mockStorage{err: errors.New("bucket unavailable")},
			expectedError: errors.New("bucket unavailable"),
		},
		{
			name:        "png success",
			contentType: "image/png",
			size:        5,
			body:        "hello",
			storage:     &mockStorage{},
			expectedExt: ".png",
		},
		{
			name:        "pdf success",
			contentType: "application/pdf",
			size:        3,
			body:        "pdf",
			storage:     &mockStorage{},
			expectedExt: ".pdf",
		},
		{
			name:        "octet-stream success maps to .doc",
			contentType: "application/octet-stream",
			size:        4,
			body:        "blob",
			storage:     &mockStorage{},
			expectedExt: ".doc",
		},
	}
	for _, scenario := range scenarios {
		t.Run(scenario.name, func(t *testing.T) {
			fu := &FileUpload{
				RealName:    "original.file",
				FileName:    "original.file",
				File:        bytes.NewReader([]byte(scenario.body)),
				Size:        scenario.size,
				ContentType: scenario.contentType,
				UserID:      "user-1",
			}

			objectName, err := fu.Upload(context.Background(), scenario.storage, "test")

			if scenario.expectedError != nil {
				assert.EqualError(t, err, scenario.expectedError.Error())
				assert.Empty(t, objectName)
				return
			}
			assert.NoError(t, err)
			assert.True(t, strings.HasSuffix(objectName, scenario.expectedExt),
				"object name %q should end with %q", objectName, scenario.expectedExt)
			// The name handed to storage is the generated name, never the
			// caller-supplied RealName.
			assert.Equal(t, objectName, scenario.storage.gotObject)
			assert.NotEqual(t, fu.RealName, scenario.storage.gotObject)
			assert.Equal(t, "test", scenario.storage.gotBucket)
		})
	}
}

func TestNewFileContent(t *testing.T) {
	created := time.Date(2026, time.December, 29, 10, 0, 0, 0, time.UTC)
	info := minio.ObjectInfo{
		Size:         5,
		ContentType:  "image/png",
		LastModified: created,
		// Keys arrive case-mangled from MinIO/HTTP canonicalisation; metaValue
		// must still find them.
		UserMetadata: map[string]string{
			"Filename": "original.png",
			"Userid":   "user-1",
		},
	}

	fc, err := newFileContent(strings.NewReader("hello"), info)

	assert.NoError(t, err)
	assert.Equal(t, "hello", fc.Content)
	assert.Equal(t, int64(5), fc.Size)
	assert.Equal(t, "original.png", fc.RealName)
	assert.Equal(t, "user-1", fc.UserID)
	assert.Equal(t, "image/png", fc.ContentType)
	assert.Equal(t, created, fc.Created)
}

// TestNewFileContentReadError exercises newFileContent's io.ReadAll error branch
// (a stored object whose body cannot be streamed back fully). errReader is the
// shared failing reader declared in data_test.go.
func TestNewFileContentReadError(t *testing.T) {
	fc, err := newFileContent(errReader{}, minio.ObjectInfo{})

	assert.Nil(t, fc)
	assert.EqualError(t, err, "read failed")
}

func TestMetaValue(t *testing.T) {
	meta := map[string]string{"Filename": "a.png", "Userid": "user-1"}
	scenarios := []struct {
		name string
		key  string
		want string
	}{
		{name: "case-insensitive fileName", key: "fileName", want: "a.png"},
		{name: "case-insensitive userID", key: "userID", want: "user-1"},
		{name: "missing key returns empty", key: "nope", want: ""},
	}
	for _, scenario := range scenarios {
		t.Run(scenario.name, func(t *testing.T) {
			assert.Equal(t, scenario.want, metaValue(meta, scenario.key))
		})
	}
}

func TestFetchStorageError(t *testing.T) {
	storage := &mockStorage{getErr: errors.New("object not found")}
	bu := NewBucketUpload(storage, "test")

	fc, err := bu.Fetch(context.Background(), "missing.png")

	assert.Nil(t, fc)
	assert.EqualError(t, err, "object not found")
}

func TestGenerateSafeFilename(t *testing.T) {
	scenarios := []struct {
		name        string
		contentType string
		expectedExt string
	}{
		{name: "jpeg", contentType: "image/jpeg", expectedExt: ".jpeg"},
		{name: "png", contentType: "image/png", expectedExt: ".png"},
		{name: "pdf", contentType: "application/pdf", expectedExt: ".pdf"},
		{name: "unknown falls back to doc", contentType: "application/octet-stream", expectedExt: ".doc"},
	}
	for _, scenario := range scenarios {
		t.Run(scenario.name, func(t *testing.T) {
			got := generateSafeFilename("whatever.bin", scenario.contentType)
			assert.True(t, strings.HasSuffix(got, scenario.expectedExt),
				"%q should end with %q", got, scenario.expectedExt)
			// 16 random bytes -> 32 hex chars, plus the extension.
			assert.Len(t, got, 32+len(scenario.expectedExt))
		})
	}
}
