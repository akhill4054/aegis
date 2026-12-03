package auth

import (
	"context"
	"fmt"
	"log/slog"
	"net/http"
	"strings"

	firebase "firebase.google.com/go/v4"
	fbauth "firebase.google.com/go/v4/auth"
	"github.com/gin-gonic/gin"
)

const (
	// ContextUserIDKey is the Gin context key storing the authenticated user's UID.
	ContextUserIDKey = "user_id"

	wwwAuthenticateHeader = "Bearer"
)

// TokenVerifier verifies Firebase ID tokens.
type TokenVerifier interface {
	VerifyIDToken(ctx context.Context, idToken string) (*fbauth.Token, error)
}

// NewFirebaseAuthClient initializes a Firebase Admin auth client for projectID.
func NewFirebaseAuthClient(ctx context.Context, projectID string) (*fbauth.Client, error) {
	if strings.TrimSpace(projectID) == "" {
		return nil, fmt.Errorf("GOOGLE_CLOUD_PROJECT is required for Firebase authentication")
	}

	app, err := firebase.NewApp(ctx, &firebase.Config{
		ProjectID: projectID,
	})
	if err != nil {
		return nil, fmt.Errorf("initialize Firebase app: %w", err)
	}

	client, err := app.Auth(ctx)
	if err != nil {
		return nil, fmt.Errorf("initialize Firebase auth client: %w", err)
	}
	return client, nil
}

// RequireAuth verifies the Bearer Firebase ID token and stores user_id in the Gin context.
func RequireAuth(verifier TokenVerifier) gin.HandlerFunc {
	return func(c *gin.Context) {
		token, ok := extractBearerToken(c.GetHeader("Authorization"))
		if !ok {
			slog.Warn("Auth rejected: missing or malformed bearer token", "path", c.Request.URL.Path, "client_ip", c.ClientIP())
			c.Header("WWW-Authenticate", wwwAuthenticateHeader)
			c.AbortWithStatusJSON(http.StatusUnauthorized, gin.H{
				"detail": "Authentication required",
			})
			return
		}

		decoded, err := verifier.VerifyIDToken(c.Request.Context(), token)
		if err != nil {
			slog.Warn("Auth rejected: invalid or expired token", "path", c.Request.URL.Path, "client_ip", c.ClientIP(), "error", err)
			c.Header("WWW-Authenticate", wwwAuthenticateHeader)
			c.AbortWithStatusJSON(http.StatusUnauthorized, gin.H{
				"detail": "Invalid or expired authentication token",
			})
			return
		}

		c.Set(ContextUserIDKey, decoded.UID)
		c.Next()
	}
}

// CurrentUserID retrieves the authenticated user's UID set by RequireAuth.
func CurrentUserID(c *gin.Context) (string, bool) {
	value, exists := c.Get(ContextUserIDKey)
	if !exists {
		return "", false
	}
	userID, ok := value.(string)
	return userID, ok && userID != ""
}

func extractBearerToken(header string) (string, bool) {
	scheme, token, found := strings.Cut(strings.TrimSpace(header), " ")
	if !found || !strings.EqualFold(scheme, "Bearer") {
		return "", false
	}
	token = strings.TrimSpace(token)
	if token == "" {
		return "", false
	}
	return token, true
}
