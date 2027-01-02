package jwts

import (
	"VartalapService/internal/config"
	"VartalapService/internal/constants"
	"errors"
	"strings"

	"github.com/golang-jwt/jwt/v5"
)

type JWTValidator struct {
	SecretKey     []byte
	Issuer        string
	SigningMethod jwt.SigningMethod
}

func NewJWTValidator(cfg *config.Config) (*JWTValidator, error) {
	secret := []byte(cfg.JWT.Secret)

	if len(secret) < 32 {
		return nil, errors.New("JWT secret must be at least 32 bytes")
	}
	issuer := strings.TrimSpace(cfg.JWT.Issuer)
	if issuer == "" {
		return nil, errors.New("JWT issuer must not be empty")
	}

	var signingMethod jwt.SigningMethod

	switch {
	case len(secret) >= 64:
		signingMethod = jwt.SigningMethodHS512
	case len(secret) >= 48:
		signingMethod = jwt.SigningMethodHS384
	default:
		signingMethod = jwt.SigningMethodHS256
	}

	return &JWTValidator{
		SecretKey:     secret,
		Issuer:        issuer,
		SigningMethod: signingMethod,
	}, nil
}

func (v *JWTValidator) ParseToken(tokenString string) (*JWTClaims, error) {
	claims := &JWTClaims{}

	keyFunc := func(token *jwt.Token) (interface{}, error) {
		if token.Method.Alg() != v.SigningMethod.Alg() {
			return nil, errors.New("unexpected signing algorithm")
		}
		return v.SecretKey, nil
	}
	token, err := jwt.ParseWithClaims(
		tokenString,
		claims,
		keyFunc,
		jwt.WithIssuer(v.Issuer),
		jwt.WithExpirationRequired(),
		jwt.WithValidMethods([]string{v.SigningMethod.Alg()}),
	)
	if err != nil {
		return nil, err
	}
	if !token.Valid {
		return nil, errors.New("invalid JWT token")
	}
	return claims, nil
}

func (v *JWTValidator) ValidateAccessToken(tokenString string) (*JWTClaims, error) {
	claims, err := v.ParseToken(tokenString)
	if err != nil {
		return nil, err
	}

	if claims.Type != constants.AccessTokenType {
		return nil, errors.New("invalid token type")
	}

	if claims.Subject == "" {
		return nil, errors.New("token subject is missing")
	}

	if strings.TrimSpace(claims.UserID) == "" {
		return nil, errors.New("token userId is missing")
	}

	return claims, nil
}

func (v *JWTValidator) ValidateRefreshToken(tokenString string) (*JWTClaims, error) {
	claims, err := v.ParseToken(tokenString)
	if err != nil {
		return nil, err
	}

	if claims.Type != constants.RefreshTokenType {
		return nil, errors.New("invalid token type")
	}

	if claims.Subject == "" {
		return nil, errors.New("token subject is missing")
	}

	if claims.ID == "" {
		return nil, errors.New("refresh token ID (jti) is missing")
	}

	return claims, nil
}
