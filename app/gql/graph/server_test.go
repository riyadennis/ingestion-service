package graph

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/riyadennis/ingestion-service/business"
	"github.com/sirupsen/logrus"
	"github.com/stretchr/testify/assert"
)

// TestNewServer checks the GraphQL server is assembled with its HTTP handler and
// shutdown channel wired, without binding a real port (that is Start's job).
func TestNewServer(t *testing.T) {
	logger := logrus.New()
	bu := business.NewBucketUpload(&mockStorage{}, "test")
	auth := business.NewAuthenticator(&mockIdentityClient{userID: "user-1"})

	srv := NewServer(logger, bu, auth, nil, nil, "8081", "http://localhost:8091")

	assert.NotNil(t, srv)
	assert.NotNil(t, srv.Server)
	assert.NotNil(t, srv.ShutDown)
	assert.Equal(t, logger, srv.Logger)
}

// TestNewRouter drives requests through the router returned by newRouter so the
// auth middleware wiring is exercised: the playground and /graphql both sit
// behind NeedsAuthMiddleWare, so an unauthenticated request is rejected, while a
// request carrying a Bearer token clears the middleware.
func TestNewRouter(t *testing.T) {
	logger := logrus.New()
	bu := business.NewBucketUpload(&mockStorage{}, "test")
	// NewServer builds the router internally; reaching it via a served request
	// keeps the test honest about how the middleware is actually mounted.
	auth := business.NewAuthenticator(&mockIdentityClient{userID: "user-1"})
	srv := NewServer(logger, bu, auth, nil, nil, "8081", "http://localhost:8091")

	scenarios := []struct {
		name           string
		withAuth       bool
		expectedStatus int
	}{
		{
			name:           "unauthenticated request is rejected",
			withAuth:       false,
			expectedStatus: http.StatusUnauthorized,
		},
		{
			name:           "authenticated request clears the middleware",
			withAuth:       true,
			expectedStatus: http.StatusOK,
		},
	}
	for _, scenario := range scenarios {
		t.Run(scenario.name, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodGet, "/", nil)
			if scenario.withAuth {
				req.Header.Set("Authorization", "Bearer testToken")
			}
			w := httptest.NewRecorder()

			srv.Server.(*http.Server).Handler.ServeHTTP(w, req)

			assert.Equal(t, scenario.expectedStatus, w.Code)
		})
	}
}
