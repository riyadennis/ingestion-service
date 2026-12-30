package rest

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"os"
	"testing"

	"github.com/riyadennis/identity-server/app/proto/identity"
	"github.com/riyadennis/ingestion-service/business"
	"github.com/riyadennis/ingestion-service/foundation"
	"github.com/sirupsen/logrus"
	"github.com/stretchr/testify/assert"
	"google.golang.org/grpc"
)

// mockIdentityClient stubs the external identity-server gRPC client so the
// upload handler's auth step can be exercised without a live identity-server.
type mockIdentityClient struct {
	userID string
	err    error
}

func (m *mockIdentityClient) Login(_ context.Context, _ *identity.LoginRequest, _ ...grpc.CallOption) (*identity.LoginResponse, error) {
	return nil, nil
}

func (m *mockIdentityClient) Me(_ context.Context, _ *identity.UserRequest, _ ...grpc.CallOption) (*identity.UserResponse, error) {
	if m.err != nil {
		return nil, m.err
	}
	return &identity.UserResponse{ID: &m.userID}, nil
}

func TestUpload(t *testing.T) {
	scenarios := []struct {
		name             string
		request          *http.Request
		storage          business.Storage
		identityClient   identity.IdentityClient
		expectedStatus   int
		expectedResponse string
		// partialMatch asserts expectedResponse is a substring of the body
		// rather than equal to it — used when the body embeds the randomly
		// generated object name.
		partialMatch bool
	}{
		{
			name: "invalid file in form",
			request: func() *http.Request {
				content := bytes.NewReader([]byte("hello"))
				request := httptest.NewRequest(http.MethodPost, UploadEndpoint, content)
				request.Header.Set("Content-Type", "multipart/form-data")
				return request
			}(),
			expectedStatus:   http.StatusBadRequest,
			expectedResponse: errInvalidFile.Error(),
		},
		{
			name: "unsupported content type",
			request: func() *http.Request {
				content := bytes.NewReader([]byte("hello"))
				request := httptest.NewRequest(http.MethodPost, UploadEndpoint, content)
				request.Header.Set("Content-Type", "INVALID")
				return request
			}(),
			expectedStatus:   http.StatusBadRequest,
			expectedResponse: errInvalidFile.Error(),
		},
		{
			name: "upload failed",
			request: func() *http.Request {
				content := bytes.NewReader([]byte("hello"))
				request := httptest.NewRequest(http.MethodPost, UploadEndpoint, content)
				request.Header.Set("Content-Type", "image/jpeg")
				request.Header.Set("Authorization", "Bearer testToken")
				return request
			}(),
			storage: &MockStorage{
				err: errors.New("failed to upload"),
			},
			identityClient:   &mockIdentityClient{userID: "user-1"},
			expectedStatus:   http.StatusInternalServerError,
			expectedResponse: errFetchingFile.Error(),
		},
		{
			name:             "success",
			request:          requestWithFile(t),
			storage:          &MockStorage{},
			identityClient:   &mockIdentityClient{userID: "user-1"},
			expectedStatus:   http.StatusOK,
			expectedResponse: `file "test.txt" uploaded successfully as `,
			partialMatch:     true,
		},
	}
	logger := logrus.New()
	for _, scenario := range scenarios {
		t.Run(scenario.name, func(t *testing.T) {
			up := NewUploader(logger, business.NewBucketUpload(scenario.storage, "test"),
				business.NewAuthenticator(scenario.identityClient), nil)
			w := httptest.NewRecorder()
			up.Upload(w, scenario.request)
			data, err := io.ReadAll(w.Result().Body)
			assert.NoError(t, err)
			if scenario.expectedResponse != "" {
				res := &foundation.Response{}
				err = json.Unmarshal(data, res)
				assert.NoError(t, err)
				assert.Equal(t, scenario.expectedStatus, w.Code)
				if scenario.partialMatch {
					assert.Contains(t, res.Message, scenario.expectedResponse)
				} else {
					assert.Equal(t, scenario.expectedResponse, res.Message)
				}
			}
		})

	}
}

func requestWithFile(t *testing.T) *http.Request {
	var buf bytes.Buffer
	writer := multipart.NewWriter(&buf)
	file, err := os.Open("../../testdata/test.txt")
	assert.NoError(t, err)
	defer func() {
		err = file.Close()
		assert.NoError(t, err)
	}()
	fileW, err := writer.CreateFormFile("file", "../../testdata/test.txt")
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
	req.Header.Set("Authorization", "Bearer testToken")

	return req
}
