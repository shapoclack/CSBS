package security

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"github.com/golang-jwt/jwt/v5"
	"os"
	"time"
)

const Lifetime = 24 * time.Hour

func Key() ([]byte, error) {
	key := os.Getenv("JWT_SECRET")
	if len(key) < 32 {
		return nil, errors.New("JWT_SECRET must contain at least 32 random characters")
	}
	return []byte(key), nil
}
func SecureCookies() bool { return os.Getenv("APP_ENV") != "development" }
func HashToken(value string) string {
	h := sha256.Sum256([]byte(value))
	return hex.EncodeToString(h[:])
}
func Sign(claims jwt.MapClaims) (string, error) {
	key, err := Key()
	if err != nil {
		return "", err
	}
	return jwt.NewWithClaims(jwt.SigningMethodHS256, claims).SignedString(key)
}

type Claims struct {
	UserID  uint   `json:"user_id"`
	Version uint   `json:"version"`
	Role    string `json:"role"`
	Purpose string `json:"purpose"`
	jwt.RegisteredClaims
}

func Parse(value string) (*Claims, error) {
	key, err := Key()
	if err != nil {
		return nil, err
	}
	claims := &Claims{}
	token, err := jwt.ParseWithClaims(value, claims, func(t *jwt.Token) (interface{}, error) { return key, nil }, jwt.WithValidMethods([]string{"HS256"}), jwt.WithExpirationRequired(), jwt.WithIssuer("csbs"), jwt.WithAudience("csbs-api"))
	if err != nil {
		return nil, err
	}
	if !token.Valid || claims.UserID == 0 || claims.Purpose != "auth" {
		return nil, errors.New("invalid session")
	}
	return claims, nil
}
