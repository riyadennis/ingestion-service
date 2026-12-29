package business

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"io"
	"os"
	"strings"
	"time"

	"github.com/minio/minio-go/v7"
)

const MaxFileSize = 1024 * 1024 * 100

var (
	errUnsupportedFileType = errors.New("unsupported file type")
	AllowedTypes           = map[string]bool{
		"image/jpeg":               true,
		"image/png":                true,
		"application/pdf":          true,
		"application/octet-stream": true,
	}
)

type Storage interface {
	FPutObject(ctx context.Context, bucketName,
		objectName, filePath string, opts minio.PutObjectOptions) (minio.UploadInfo, error)
	// GetObject mirrors (*minio.Client).GetObject so the real client satisfies
	// this interface directly. The returned *minio.Object is a lazy reader: the
	// request is not made (and a missing-object error not surfaced) until its
	// first Read/Stat call.
	GetObject(ctx context.Context, bucketName,
		objectName string, opts minio.GetObjectOptions) (*minio.Object, error)
}

type BucketUpload struct {
	Storage    Storage
	BucketName string
}

func NewBucketUpload(storage Storage, bucketName string) *BucketUpload {
	return &BucketUpload{
		Storage:    storage,
		BucketName: bucketName,
	}
}

type FileUploader interface {
	Upload(ctx context.Context, storage Storage, bucketName string) error
}

type FileUpload struct {
	RealName    string
	FileName    string
	File        io.Reader
	Size        int64
	ContentType string
	UserID      string
}

/*
Upload uploads a file to storage client set on start up and returns the
generated object name it was stored under.
  - Validates file type (JPEG, PNG, PDF, octet-stream)
  - Reads file data (max 100MB)
  - Generates safe filename with random hex string
  - Writes temporary file
  - Uploads to MinIO bucket
  - Cleans up temp file
*/
func (f *FileUpload) Upload(ctx context.Context, storage Storage, bucketName string) (string, error) {
	// validate file type
	if !AllowedTypes[f.ContentType] {
		return "", errUnsupportedFileType
	}
	// save a temporary copy of the file
	data := make([]byte, f.Size)
	if _, err := io.ReadFull(f.File, data); err != nil {
		return "", err
	}
	generatedFileName := generateSafeFilename(f.FileName, f.ContentType)
	if err := os.WriteFile(generatedFileName, data, 0644); err != nil {
		return "", err
	}

	var removeErr error
	defer func() {
		err := os.Remove(generatedFileName)
		if err != nil && !errors.Is(err, os.ErrNotExist) {
			removeErr = err
		}
	}()
	if removeErr != nil {
		return "", removeErr
	}
	// upload the file to the bucket
	_, err := storage.FPutObject(ctx,
		bucketName, generatedFileName, generatedFileName,
		minio.PutObjectOptions{
			ContentType: f.ContentType,
			UserMetadata: map[string]string{
				"fileName": f.RealName,
				"userID":   f.UserID,
			},
		})
	if err != nil {
		return "", err
	}

	return generatedFileName, nil
}

// FileContent is a stored object's bytes together with the metadata that was
// attached when it was uploaded.
type FileContent struct {
	// RealName is the original filename the caller uploaded (from the
	// "fileName" user-metadata), not the generated object name.
	RealName string
	// UserID is the uploader resolved by the identity-server at upload time.
	UserID string
	// ContentType is the stored MIME type, used to set the response
	// Content-Type so a browser renders the object (e.g. an image) correctly.
	ContentType string
	// Content is the raw object bytes as a string.
	Content string
	Size    int64
	Created time.Time
}

// Fetch downloads an object and its metadata from the bucket. It is thin glue
// over the Storage seam: GetObject is lazy, so Stat is what actually performs
// the request and surfaces a missing-object error. newFileContent holds the
// testable mapping; this method stays small because *minio.Object cannot be
// constructed in a unit test.
func (b *BucketUpload) Fetch(ctx context.Context, objectName string) (*FileContent, error) {
	obj, err := b.Storage.GetObject(ctx, b.BucketName, objectName, minio.GetObjectOptions{})
	if err != nil {
		return nil, err
	}
	defer obj.Close()

	info, err := obj.Stat()
	if err != nil {
		return nil, err
	}
	return newFileContent(obj, info)
}

// newFileContent reads an object's bytes and maps its ObjectInfo into a
// FileContent. Kept pure (plain io.Reader + ObjectInfo) so it is unit-testable
// without a live MinIO server.
func newFileContent(r io.Reader, info minio.ObjectInfo) (*FileContent, error) {
	data, err := io.ReadAll(r)
	if err != nil {
		return nil, err
	}
	return &FileContent{
		RealName:    metaValue(info.UserMetadata, "fileName"),
		UserID:      metaValue(info.UserMetadata, "userID"),
		ContentType: info.ContentType,
		Content:     string(data),
		Size:        info.Size,
		Created:     info.LastModified,
	}, nil
}

// metaValue looks up a user-metadata value case-insensitively. MinIO strips the
// "X-Amz-Meta-" prefix on read but HTTP header canonicalisation re-cases the
// key (e.g. "fileName" comes back as "Filename"), so an exact-match lookup
// would silently miss.
func metaValue(meta map[string]string, key string) string {
	for k, v := range meta {
		if strings.EqualFold(k, key) {
			return v
		}
	}
	return ""
}

func generateSafeFilename(originalName, contentType string) string {
	var ext string
	switch contentType {
	case "image/jpeg":
		ext = "jpeg"
	case "image/png":
		ext = "png"
	case "application/pdf":
		ext = "pdf"
	default:
		ext = "doc"
	}
	randomBytes := make([]byte, 16)
	_, err := rand.Read(randomBytes)
	if err != nil {
		return originalName
	}
	return hex.EncodeToString(randomBytes) + "." + ext
}
