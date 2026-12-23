package rest

import (
	"bytes"
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/minio/minio-go/v7"
	"github.com/riyadennis/ingestion-service/business"
	"github.com/sirupsen/logrus"
	"github.com/stretchr/testify/assert"
)

type MockStorage struct {
	uploadInfo minio.UploadInfo
	err        error
	fileName   string
}

func (m *MockStorage) FPutObject(_ context.Context, _,
	fileName, _ string, _ minio.PutObjectOptions) (info minio.UploadInfo, err error) {
	m.fileName = fileName
	return m.uploadInfo, m.err
}

func TestLoadRESTEndpoints(t *testing.T) {
	scenarios := []struct {
		name               string
		request            *http.Request
		expectedStatusCode int
	}{
		{
			name: "route not found",
			request: func() *http.Request {
				return httptest.NewRequest(http.MethodGet, "/", nil)
			}(),
			expectedStatusCode: http.StatusNotFound,
		},
		{
			name: "liveness",
			request: func() *http.Request {
				return httptest.NewRequest(http.MethodGet, LivenessEndPoint, nil)
			}(),
			expectedStatusCode: http.StatusOK,
		},
		{
			name: "readiness",
			request: func() *http.Request {
				return httptest.NewRequest(http.MethodGet, ReadinessEndPoint, nil)
			}(),
			expectedStatusCode: http.StatusOK,
		},
		{
			name: "upload with no token",
			request: func() *http.Request {
				content := bytes.NewReader([]byte("hello"))
				request := httptest.NewRequest(http.MethodPost, UploadEndpoint, content)
				request.Header.Set("Content-Type", "image/jpeg")
				return request
			}(),
			expectedStatusCode: http.StatusUnauthorized,
		},
		{
			name: "upload",
			request: func() *http.Request {
				content := bytes.NewReader([]byte("hello"))
				request := httptest.NewRequest(http.MethodPost, UploadEndpoint, content)
				request.Header.Set("Content-Type", "image/jpeg")
				request.Header.Set("Authorization", "testToken")
				return request
			}(),
			expectedStatusCode: http.StatusUnauthorized,
		},
	}
	logger := logrus.New()
	client := &MockStorage{}
	for _, scenario := range scenarios {
		t.Run(scenario.name, func(t *testing.T) {
			handler := LoadRESTEndpoints(logger, &business.BucketUpload{Storage: client, BucketName: "test"}, business.NewAuthenticator(nil))
			w := httptest.NewRecorder()
			handler.ServeHTTP(w, scenario.request)
			assert.Equal(t, scenario.expectedStatusCode, w.Code)
		})
	}
}
