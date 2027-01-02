package jwts

import (
	"VartalapService/internal/constants"
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"
	"github.com/golang-jwt/jwt/v5"
)

type JWTClaims struct {
	Roles  []string `json:"roles,omitempty"`
	UserID string   `json:"userId,omitempty"`
	Type   string   `json:"type"`
	jwt.RegisteredClaims
}

func JWTAuthMiddleware(validator *JWTValidator) gin.HandlerFunc {
	return func(c *gin.Context) {
		authHeader := c.GetHeader("Authorization")

		if authHeader == "" {
			c.AbortWithStatusJSON(http.StatusUnauthorized, gin.H{
				"message": "Authorization header is missing",
			})
			return
		}

		if !strings.HasPrefix(authHeader, constants.BearerPrefix) {
			c.AbortWithStatusJSON(http.StatusUnauthorized, gin.H{"message": "Invalid authorization header"})
			return
		}
		tokenString := strings.TrimSpace(strings.TrimPrefix(authHeader, constants.BearerPrefix))

		if tokenString == "" {
			c.AbortWithStatusJSON(http.StatusUnauthorized, gin.H{"message": "Access token is missing"})
			return
		}

		claims, err := validator.ValidateAccessToken(tokenString)
		if err != nil {
			c.AbortWithStatusJSON(http.StatusUnauthorized, gin.H{"message": "Invalid or expired access token"})
			return
		}

		c.Set("username", claims.Subject)
		c.Set("userId", strings.TrimSpace(claims.UserID))
		c.Set("roles", claims.Roles)
		if claims.ExpiresAt != nil {
			c.Set("tokenExpiresAt", claims.ExpiresAt.Time)
		}
		c.Next()
	}
}
