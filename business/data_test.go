package business

import (
	"bytes"
	"errors"
	"io"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestHandleFormData(t *testing.T) {
	scenarios := []struct {
		name           string
		request        *http.Request
		expectedError  error
		expectedResult *FileUpload
	}{
		{
			name: "invalid content type",
			request: func() *http.Request {
				req := httptest.NewRequest(http.MethodPost, "/", nil)
				req.Header.Set("Content-Type", "INVALID")
				return req
			}(),
			expectedError: errInvalidRequest,
		},
		{
			name:    "success",
			request: requestWithFile(t),
			expectedResult: &FileUpload{
				FileName:    "test.txt",
				ContentType: "application/octet-stream",
			},
		},
	}

	for _, scenario := range scenarios {
		t.Run(scenario.name, func(t *testing.T) {
			w := httptest.NewRecorder()
			fu, err := HandleFormData(w, scenario.request)
			assert.Equal(t, scenario.expectedError, err)
			if fu != nil {
				assert.Equal(t, scenario.expectedResult.FileName, fu.FileName)
				assert.Equal(t, scenario.expectedResult.ContentType, fu.ContentType)
			}
		})
	}
}
// errReader fails on first Read so the io.Copy error path in HandleBinaryData
// can be exercised without a real broken connection.
type errReader struct{}

func (errReader) Read(_ []byte) (int, error) { return 0, errors.New("read failed") }

func TestHandleBinaryData(t *testing.T) {
	scenarios := []struct {
		name          string
		contentType   string
		xFilename     string
		body          io.Reader
		expectedError error
		expectedName  string
		expectedSize  int64
	}{
		{
			name:          "unsupported content type is rejected",
			contentType:   "text/plain",
			body:          strings.NewReader("hello"),
			expectedError: errUnsupportedFileType,
		},
		{
			name:          "body read error is propagated",
			contentType:   "application/octet-stream",
			body:          errReader{},
			expectedError: errors.New("read failed"),
		},
		{
			name:        "success sanitizes the X-Filename header",
			contentType: "image/png",
			xFilename:   "../../etc/passwd",
			body:        strings.NewReader("png-bytes"),
			// Separators and ".." are stripped before filepath.Base runs, so the
			// path collapses into a single flat token rather than its last segment.
			expectedName: "etcpasswd",
			expectedSize: int64(len("png-bytes")),
		},
	}
	for _, scenario := range scenarios {
		t.Run(scenario.name, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodPost, "/", scenario.body)
			req.Header.Set("Content-Type", scenario.contentType)
			if scenario.xFilename != "" {
				req.Header.Set("X-Filename", scenario.xFilename)
			}

			fu, err := HandleBinaryData(req)

			if scenario.expectedError != nil {
				assert.EqualError(t, err, scenario.expectedError.Error())
				assert.Nil(t, fu)
				return
			}
			assert.NoError(t, err)
			assert.Equal(t, scenario.expectedName, fu.FileName)
			assert.Equal(t, scenario.xFilename, fu.RealName)
			assert.Equal(t, scenario.contentType, fu.ContentType)
			assert.Equal(t, scenario.expectedSize, fu.Size)
		})
	}
}

// TestHandleFormDataMissingFileKey covers the branch where the multipart form is
// valid but carries no "file" field, so r.FormFile returns an error.
func TestHandleFormDataMissingFileKey(t *testing.T) {
	var buf bytes.Buffer
	writer := multipart.NewWriter(&buf)
	// A field under the wrong key — the handler looks specifically for "file".
	assert.NoError(t, writer.WriteField("notfile", "value"))
	assert.NoError(t, writer.Close())

	req := httptest.NewRequest(http.MethodPost, "/", &buf)
	req.Header.Set("Content-Type", writer.FormDataContentType())

	fu, err := HandleFormData(httptest.NewRecorder(), req)
	assert.Error(t, err)
	assert.Nil(t, fu)
}

func requestWithFile(t *testing.T) *http.Request {
	var buf bytes.Buffer
	writer := multipart.NewWriter(&buf)
	file, err := os.Open("../testdata/test.txt")
	assert.NoError(t, err)
	defer func() {
		err = file.Close()
		assert.NoError(t, err)
	}()
	fileW, err := writer.CreateFormFile("file", "../testdata/test.txt")
	assert.NoError(t, err)
	_, err = io.Copy(fileW, file)
	assert.NoError(t, err)
	defer func() {
		err = writer.Close()
		assert.NoError(t, err)
	}()

	req := httptest.NewRequest(http.MethodPost,
		"/request", &buf)
	req.Header.Set("Content-Type", writer.FormDataContentType())

	return req
}
