package security

import (
	"github.com/golang-jwt/jwt/v5"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestTokenValidation(t *testing.T) {
	t.Setenv("JWT_SECRET", "test-secret-with-at-least-32-characters")
	for _, tc := range []struct {
		name   string
		change func(jwt.MapClaims)
		valid  bool
	}{
		{"valid", func(c jwt.MapClaims) {}, true},
		{"missing expiration", func(c jwt.MapClaims) { delete(c, "exp") }, false},
		{"expired", func(c jwt.MapClaims) { c["exp"] = time.Now().Add(-time.Hour).Unix() }, false},
		{"QR pass", func(c jwt.MapClaims) { c["purpose"] = "checkin" }, false},
		{"wrong audience", func(c jwt.MapClaims) { c["aud"] = "csbs-checkin" }, false},
		{"wrong user type", func(c jwt.MapClaims) { c["user_id"] = "1" }, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			c := jwt.MapClaims{"user_id": 1, "purpose": "auth", "iss": "csbs", "aud": "csbs-api", "exp": time.Now().Add(time.Hour).Unix()}
			tc.change(c)
			token, err := Sign(c)
			if err != nil {
				t.Fatal(err)
			}
			_, err = Parse(token)
			if (err == nil) != tc.valid {
				t.Fatalf("validation result: %v", err)
			}
		})
	}
	old := jwt.NewWithClaims(jwt.SigningMethodHS256, jwt.MapClaims{"user_id": 1, "role": "system_admin"})
	signed, _ := old.SignedString([]byte("my-secret-key"))
	if _, err := Parse(signed); err == nil {
		t.Fatal("accepted old forged token")
	}
}
func TestHTTPProtection(t *testing.T) {
	h := HTTP([]string{"https://app.example"})(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(204) }))
	for _, tc := range []struct {
		origin, content string
		want            int
	}{
		{"https://evil.example", "application/json", 403}, {"https://app.example", "text/plain", 415}, {"https://app.example", "application/json", 204},
	} {
		r := httptest.NewRequest("POST", "/api/users/login", strings.NewReader("{}"))
		r.Header.Set("Origin", tc.origin)
		r.Header.Set("Content-Type", tc.content)
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		if w.Code != tc.want {
			t.Fatalf("got %d want %d", w.Code, tc.want)
		}
	}
	for i := 0; i < 11; i++ {
		r := httptest.NewRequest("POST", "/api/chat", strings.NewReader("{}"))
		r.Header.Set("Content-Type", "application/json")
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		if i == 10 && w.Code != 429 {
			t.Fatal("rate limit missing")
		}
	}
}
