package graph

import (
	"bytes"
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/99designs/gqlgen/graphql"
	"github.com/minio/minio-go/v7"
	"github.com/riyadennis/identity-server/app/proto/identity"
	"github.com/riyadennis/ingestion-service/business"
	"github.com/sirupsen/logrus"
	"github.com/stretchr/testify/assert"
	"google.golang.org/grpc"
)

// mockStorage implements business.Storage so the resolver's upload path can run
// without a real MinIO client.
type mockStorage struct {
	err error
}

func (m *mockStorage) FPutObject(_ context.Context, _,
	_, _ string, _ minio.PutObjectOptions) (minio.UploadInfo, error) {
	return minio.UploadInfo{}, m.err
}

// mockIdentityClient stubs the identity-server so an authenticated context can
// be built through the real middleware.
type mockIdentityClient struct {
	userID string
}

func (m *mockIdentityClient) Login(_ context.Context, _ *identity.LoginRequest, _ ...grpc.CallOption) (*identity.LoginResponse, error) {
	return nil, nil
}

func (m *mockIdentityClient) Me(_ context.Context, _ *identity.UserRequest, _ ...grpc.CallOption) (*identity.UserResponse, error) {
	return &identity.UserResponse{ID: &m.userID}, nil
}

// authedContext runs a request through NeedsAuthMiddleWare and returns the
// context it produces. Because the context key business uses is unexported, the
// middleware is the only honest way to obtain an authenticated context.
func authedContext(t *testing.T, userID string) context.Context {
	t.Helper()
	auth := business.NewAuthenticator(&mockIdentityClient{userID: userID})
	var captured context.Context
	handler := auth.NeedsAuthMiddleWare(logrus.New())(http.HandlerFunc(
		func(_ http.ResponseWriter, r *http.Request) {
			captured = r.Context()
		}))
	req := httptest.NewRequest(http.MethodPost, "/", nil)
	req.Header.Set("Authorization", "Bearer testToken")
	handler.ServeHTTP(httptest.NewRecorder(), req)
	assert.NotNil(t, captured, "middleware should have invoked the next handler")
	return captured
}

func TestSingleUpload(t *testing.T) {
	scenarios := []struct {
		name        string
		ctx         context.Context
		contentType string
		storage     business.Storage
		expectError bool
		expectEmpty bool
	}{
		{
			name:        "unauthenticated context is rejected",
			ctx:         context.Background(),
			contentType: "image/png",
			storage:     &mockStorage{},
			expectError: true,
			expectEmpty: true,
		},
		{
			name:        "unsupported content type",
			ctx:         authedContext(t, "user-1"),
			contentType: "text/plain",
			storage:     &mockStorage{},
			expectError: true,
			expectEmpty: true,
		},
		{
			name:        "storage failure is propagated",
			ctx:         authedContext(t, "user-1"),
			contentType: "image/png",
			storage:     &mockStorage{err: errors.New("bucket unavailable")},
			expectError: true,
			expectEmpty: true,
		},
		{
			name:        "success returns generated object name",
			ctx:         authedContext(t, "user-1"),
			contentType: "image/png",
			storage:     &mockStorage{},
			expectError: false,
			expectEmpty: false,
		},
	}
	logger := logrus.New()
	content := []byte("fake image bytes")
	for _, scenario := range scenarios {
		t.Run(scenario.name, func(t *testing.T) {
			resolver := NewResolver(logger, business.NewBucketUpload(scenario.storage, "test"))
			upload := graphql.Upload{
				File:        bytes.NewReader(content),
				Filename:    "photo.png",
				Size:        int64(len(content)),
				ContentType: scenario.contentType,
			}

			objectName, err := resolver.Mutation().SingleUpload(scenario.ctx, upload)

			if scenario.expectError {
				assert.Error(t, err)
			} else {
				assert.NoError(t, err)
				assert.True(t, strings.HasSuffix(objectName, ".png"),
					"object name %q should carry the mapped extension", objectName)
			}
			if scenario.expectEmpty {
				assert.Empty(t, objectName)
			}
		})
	}
}
