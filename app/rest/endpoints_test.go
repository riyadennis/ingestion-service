package rest

import (
	"bytes"
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/minio/minio-go/v7"
	"github.com/riyadennis/identity-server/app/proto/identity"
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

// GetObject satisfies the Storage seam. A happy-path *minio.Object cannot be
// constructed outside the client, so the mock only drives the error path; the
// Fetch handler's success path is covered end-to-end by integration testing.
func (m *MockStorage) GetObject(_ context.Context, _,
	_ string, _ minio.GetObjectOptions) (*minio.Object, error) {
	return nil, m.err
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
			handler := LoadRESTEndpoints(logger, &business.BucketUpload{Storage: client, BucketName: "test"}, business.NewAuthenticator(nil), nil, nil)
			w := httptest.NewRecorder()
			handler.ServeHTTP(w, scenario.request)
			assert.Equal(t, scenario.expectedStatusCode, w.Code)
		})
	}
}

func TestFetch(t *testing.T) {
	scenarios := []struct {
		name               string
		request            *http.Request
		storage            business.Storage
		identityClient     identity.IdentityClient
		expectedStatusCode int
	}{
		{
			name: "fetch with no token is unauthorised",
			request: func() *http.Request {
				return httptest.NewRequest(http.MethodGet, "/files/object.png", nil)
			}(),
			storage:            &MockStorage{},
			identityClient:     &mockIdentityClient{userID: "user-1"},
			expectedStatusCode: http.StatusUnauthorized,
		},
		{
			name: "missing object is not found",
			request: func() *http.Request {
				request := httptest.NewRequest(http.MethodGet, "/files/object.png", nil)
				request.Header.Set("Authorization", "Bearer testToken")
				return request
			}(),
			storage:            &MockStorage{err: errors.New("object not found")},
			identityClient:     &mockIdentityClient{userID: "user-1"},
			expectedStatusCode: http.StatusNotFound,
		},
	}
	logger := logrus.New()
	for _, scenario := range scenarios {
		t.Run(scenario.name, func(t *testing.T) {
			handler := LoadRESTEndpoints(logger,
				business.NewBucketUpload(scenario.storage, "test"),
				business.NewAuthenticator(scenario.identityClient), nil, nil)
			w := httptest.NewRecorder()
			handler.ServeHTTP(w, scenario.request)
			assert.Equal(t, scenario.expectedStatusCode, w.Code)
		})
	}
}
