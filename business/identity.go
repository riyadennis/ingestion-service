package business

import (
	"context"
	"errors"
	"net/http"
	"strings"

	"github.com/sirupsen/logrus"
	"google.golang.org/grpc/metadata"

	"github.com/riyadennis/identity-server/app/proto/identity"
)

// UserID is the authenticated caller's identity, resolved from a Bearer token.
// A UserID handed back by CallerID or CallerIDFromContext is always non-empty.
type UserID string

type contextKey string

// callerIDKey is unexported: the only way to read the stored UserID is through
// CallerIDFromContext, so no caller can reach in with a raw type assertion.
const callerIDKey contextKey = "callerID"

var (
	errMissingAuthHeader = errors.New("missing authorization header")
	errInvalidAuthHeader = errors.New("invalid authorization header format")
	errEmptyIdentity     = errors.New("identity server returned an empty user id")
	errNoCallerID        = errors.New("no caller id in context")
)

// Authenticator resolves a caller's UserID by validating the request's Bearer
// token against the external identity-server. The gRPC client is injected once
// at construction; call sites no longer thread it through every call.
type Authenticator struct {
	client identity.IdentityClient
}

// NewAuthenticator wraps an identity-server gRPC client.
func NewAuthenticator(client identity.IdentityClient) *Authenticator {
	return &Authenticator{client: client}
}

// CallerID validates the request's `Bearer <token>` Authorization header
// against the identity-server's Me RPC and returns the resolved UserID. A nil
// or empty identity is treated as an auth failure, so a returned UserID is
// always non-empty.
func (a *Authenticator) CallerID(ctx context.Context, r *http.Request) (UserID, error) {
	authHeader := r.Header.Get("Authorization")
	if authHeader == "" {
		return "", errMissingAuthHeader
	}

	// Expected format: "Bearer <token>"
	parts := strings.Split(authHeader, " ")
	if len(parts) != 2 || parts[0] != "Bearer" {
		return "", errInvalidAuthHeader
	}
	token := parts[1]

	// Forward the token to the identity-server as gRPC metadata.
	md := metadata.New(map[string]string{
		"Authorization": "Bearer " + token,
	})
	grpcCtx := metadata.NewOutgoingContext(ctx, md)

	userResp, err := a.client.Me(grpcCtx, &identity.UserRequest{})
	if err != nil {
		return "", err
	}
	if userResp == nil || userResp.ID == nil || *userResp.ID == "" {
		return "", errEmptyIdentity
	}

	return UserID(*userResp.ID), nil
}

// NeedsAuthMiddleWare authenticates every request and stores the resolved
// UserID in the context for downstream handlers to read via CallerIDFromContext.
func (a *Authenticator) NeedsAuthMiddleWare(logger *logrus.Logger) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			userID, err := a.CallerID(r.Context(), r)
			if err != nil {
				logger.Errorf("authentication failed: %v", err)
				http.Error(w, err.Error(), http.StatusUnauthorized)
				return
			}
			ctx := context.WithValue(r.Context(), callerIDKey, userID)
			next.ServeHTTP(w, r.WithContext(ctx))
		})
	}
}

// CallerIDFromContext returns the UserID stored by NeedsAuthMiddleWare. Absence
// means the middleware was not wired — a programming error — surfaced as
// errNoCallerID rather than a panic.
func CallerIDFromContext(ctx context.Context) (UserID, error) {
	userID, ok := ctx.Value(callerIDKey).(UserID)
	if !ok || userID == "" {
		return "", errNoCallerID
	}
	return userID, nil
}