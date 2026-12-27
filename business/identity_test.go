package business

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/riyadennis/identity-server/app/proto/identity"
	"github.com/sirupsen/logrus"
	"github.com/stretchr/testify/assert"
	"google.golang.org/grpc"
)

// mockIdentityClient stubs the identity-server gRPC client so CallerID can be
// exercised without a live server.
type mockIdentityClient struct {
	id  *string
	err error
}

func (m *mockIdentityClient) Login(_ context.Context, _ *identity.LoginRequest, _ ...grpc.CallOption) (*identity.LoginResponse, error) {
	return nil, nil
}

func (m *mockIdentityClient) Me(_ context.Context, _ *identity.UserRequest, _ ...grpc.CallOption) (*identity.UserResponse, error) {
	if m.err != nil {
		return nil, m.err
	}
	return &identity.UserResponse{ID: m.id}, nil
}

func ptr(s string) *string { return &s }

func TestCallerID(t *testing.T) {
	scenarios := []struct {
		name           string
		authHeader     string
		client         identity.IdentityClient
		expectedUserID UserID
		expectedError  error
	}{
		{
			name:          "missing authorization header",
			authHeader:    "",
			client:        &mockIdentityClient{},
			expectedError: errMissingAuthHeader,
		},
		{
			name:          "malformed authorization header",
			authHeader:    "testToken",
			client:        &mockIdentityClient{},
			expectedError: errInvalidAuthHeader,
		},
		{
			name:          "identity server error",
			authHeader:    "Bearer testToken",
			client:        &mockIdentityClient{err: errors.New("rpc failed")},
			expectedError: errors.New("rpc failed"),
		},
		{
			name:          "nil user id",
			authHeader:    "Bearer testToken",
			client:        &mockIdentityClient{id: nil},
			expectedError: errEmptyIdentity,
		},
		{
			name:          "empty user id",
			authHeader:    "Bearer testToken",
			client:        &mockIdentityClient{id: ptr("")},
			expectedError: errEmptyIdentity,
		},
		{
			name:           "success",
			authHeader:     "Bearer testToken",
			client:         &mockIdentityClient{id: ptr("user-1")},
			expectedUserID: UserID("user-1"),
		},
	}
	for _, scenario := range scenarios {
		t.Run(scenario.name, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodPost, "/upload", nil)
			if scenario.authHeader != "" {
				req.Header.Set("Authorization", scenario.authHeader)
			}
			auth := NewAuthenticator(scenario.client)

			userID, err := auth.CallerID(req.Context(), req)

			if scenario.expectedError != nil {
				assert.EqualError(t, err, scenario.expectedError.Error())
				assert.Empty(t, userID)
				return
			}
			assert.NoError(t, err)
			assert.Equal(t, scenario.expectedUserID, userID)
		})
	}
}

func TestNeedsAuthMiddleWare(t *testing.T) {
	scenarios := []struct {
		name           string
		authHeader     string
		client         identity.IdentityClient
		expectNextCall bool
		expectedStatus int
		expectedUserID UserID
	}{
		{
			name:           "authenticated request reaches next handler",
			authHeader:     "Bearer testToken",
			client:         &mockIdentityClient{id: ptr("user-1")},
			expectNextCall: true,
			expectedStatus: http.StatusOK,
			expectedUserID: UserID("user-1"),
		},
		{
			name:           "missing header is rejected",
			authHeader:     "",
			client:         &mockIdentityClient{id: ptr("user-1")},
			expectNextCall: false,
			expectedStatus: http.StatusUnauthorized,
		},
		{
			name:           "identity server error is rejected",
			authHeader:     "Bearer testToken",
			client:         &mockIdentityClient{err: errors.New("rpc failed")},
			expectNextCall: false,
			expectedStatus: http.StatusUnauthorized,
		},
	}
	logger := logrus.New()
	for _, scenario := range scenarios {
		t.Run(scenario.name, func(t *testing.T) {
			var (
				nextCalled bool
				seenUserID UserID
			)
			next := http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
				nextCalled = true
				// The downstream handler must read the UserID through the
				// exported accessor, never a raw context lookup.
				seenUserID, _ = CallerIDFromContext(r.Context())
			})

			auth := NewAuthenticator(scenario.client)
			handler := auth.NeedsAuthMiddleWare(logger)(next)

			req := httptest.NewRequest(http.MethodPost, "/upload", nil)
			if scenario.authHeader != "" {
				req.Header.Set("Authorization", scenario.authHeader)
			}
			w := httptest.NewRecorder()
			handler.ServeHTTP(w, req)

			assert.Equal(t, scenario.expectedStatus, w.Code)
			assert.Equal(t, scenario.expectNextCall, nextCalled)
			assert.Equal(t, scenario.expectedUserID, seenUserID)
		})
	}
}

func TestCallerIDFromContext(t *testing.T) {
	scenarios := []struct {
		name           string
		ctx            context.Context
		expectedUserID UserID
		expectedError  error
	}{
		{
			name:           "present round-trips",
			ctx:            context.WithValue(context.Background(), callerIDKey, UserID("user-1")),
			expectedUserID: UserID("user-1"),
		},
		{
			name:          "absent errors",
			ctx:           context.Background(),
			expectedError: errNoCallerID,
		},
		{
			name:          "empty stored id errors",
			ctx:           context.WithValue(context.Background(), callerIDKey, UserID("")),
			expectedError: errNoCallerID,
		},
	}
	for _, scenario := range scenarios {
		t.Run(scenario.name, func(t *testing.T) {
			userID, err := CallerIDFromContext(scenario.ctx)

			if scenario.expectedError != nil {
				assert.EqualError(t, err, scenario.expectedError.Error())
				assert.Empty(t, userID)
				return
			}
			assert.NoError(t, err)
			assert.Equal(t, scenario.expectedUserID, userID)
		})
	}
}
