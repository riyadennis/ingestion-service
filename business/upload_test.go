package business

import (
	"bytes"
	"context"
	"errors"
	"io"
	"strings"
	"testing"

	"github.com/minio/minio-go/v7"
	"github.com/stretchr/testify/assert"
)

// mockStorage implements the Storage seam so Upload can be exercised without a
// real MinIO client. It records the object name it was asked to store.
type mockStorage struct {
	uploadInfo minio.UploadInfo
	err        error
	gotObject  string
	gotBucket  string
}

func (m *mockStorage) FPutObject(_ context.Context, bucketName,
	objectName, _ string, _ minio.PutObjectOptions) (minio.UploadInfo, error) {
	m.gotBucket = bucketName
	m.gotObject = objectName
	return m.uploadInfo, m.err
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
