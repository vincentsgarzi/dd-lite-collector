package auth

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	jwt "github.com/golang-jwt/jwt/v5"
)

var testSecret = []byte("0123456789abcdef0123456789abcdef")

func newTestVerifier(t *testing.T) *Verifier {
	t.Helper()
	v, err := NewVerifier(testSecret, "dd-lite", "dd-lite-intake")
	if err != nil {
		t.Fatal(err)
	}
	return v
}

func sign(t *testing.T, method jwt.SigningMethod, key interface{}, claims jwt.MapClaims) string {
	t.Helper()
	s, err := jwt.NewWithClaims(method, claims).SignedString(key)
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func validClaims() jwt.MapClaims {
	now := time.Now()
	return jwt.MapClaims{
		"api_key_id": "key-123",
		"iss":        "dd-lite",
		"aud":        "dd-lite-intake",
		"iat":        now.Unix(),
		"exp":        now.Add(time.Hour).Unix(),
	}
}

func with(key string, val interface{}) jwt.MapClaims {
	c := validClaims()
	if val == nil {
		delete(c, key)
	} else {
		c[key] = val
	}
	return c
}

func TestNewVerifierRejectsShortSecret(t *testing.T) {
	if _, err := NewVerifier([]byte("short"), "dd-lite", "dd-lite-intake"); err == nil {
		t.Fatal("expected error for short secret")
	}
}

func TestIssueAndVerify(t *testing.T) {
	v := newTestVerifier(t)
	tok, err := v.Issue("key-123", "org-9", time.Minute)
	if err != nil {
		t.Fatal(err)
	}
	c, err := v.Verify(tok)
	if err != nil {
		t.Fatalf("Verify: %v", err)
	}
	if c.APIKeyID != "key-123" || c.OrgID != "org-9" || c.Subject != "key-123" || c.Issuer != "dd-lite" {
		t.Fatalf("unexpected claims: %+v", c)
	}
	if d := time.Until(c.ExpiresAt); d <= 0 || d > time.Minute {
		t.Fatalf("unexpected expiry %v", c.ExpiresAt)
	}
}

func TestVerifyRejects(t *testing.T) {
	v := newTestVerifier(t)
	hour := time.Hour
	cases := map[string]string{
		"expired":        sign(t, jwt.SigningMethodHS256, testSecret, with("exp", time.Now().Add(-hour).Unix())),
		"no exp":         sign(t, jwt.SigningMethodHS256, testSecret, with("exp", nil)),
		"not yet valid":  sign(t, jwt.SigningMethodHS256, testSecret, with("nbf", time.Now().Add(hour).Unix())),
		"wrong audience": sign(t, jwt.SigningMethodHS256, testSecret, with("aud", "someone-else")),
		"no audience":    sign(t, jwt.SigningMethodHS256, testSecret, with("aud", nil)),
		"wrong issuer":   sign(t, jwt.SigningMethodHS256, testSecret, with("iss", "evil")),
		"no api key id":  sign(t, jwt.SigningMethodHS256, testSecret, with("api_key_id", nil)),
		"wrong secret":   sign(t, jwt.SigningMethodHS256, []byte("ffffffffffffffffffffffffffffffff"), validClaims()),
		"hs512":          sign(t, jwt.SigningMethodHS512, testSecret, validClaims()),
		"alg none":       sign(t, jwt.SigningMethodNone, jwt.UnsafeAllowNoneSignatureType, validClaims()),
		"garbage":        "not.a.jwt",
		"array aud without ours": sign(t, jwt.SigningMethodHS256, testSecret,
			with("aud", []string{"someone-else", "another"})),
	}
	for name, tok := range cases {
		t.Run(name, func(t *testing.T) {
			if _, err := v.Verify(tok); !errors.Is(err, ErrInvalidToken) {
				t.Fatalf("expected ErrInvalidToken, got %v", err)
			}
		})
	}
}

// RFC 7519 allows "aud" to be an array. jwt-go v3 could not verify array
// audiences (CVE-2020-26160); golang-jwt/v5 accepts an array that contains ours.
func TestVerifyArrayAudience(t *testing.T) {
	v := newTestVerifier(t)
	tok := sign(t, jwt.SigningMethodHS256, testSecret, with("aud", []string{"other", "dd-lite-intake"}))
	if _, err := v.Verify(tok); err != nil {
		t.Fatalf("expected array audience containing ours to verify, got %v", err)
	}
}

func TestMiddleware(t *testing.T) {
	v := newTestVerifier(t)
	tok, _ := v.Issue("key-123", "", time.Minute)
	h := v.Middleware(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		c, ok := ClaimsFromContext(r.Context())
		if !ok || c.APIKeyID != "key-123" {
			t.Errorf("claims not in context: %+v", c)
		}
		w.WriteHeader(http.StatusNoContent)
	}))

	for _, tc := range []struct {
		name   string
		header string
		want   int
	}{
		{"valid", "Bearer " + tok, http.StatusNoContent},
		{"lowercase scheme", "bearer " + tok, http.StatusNoContent},
		{"missing", "", http.StatusUnauthorized},
		{"basic", "Basic Zm9vOmJhcg==", http.StatusUnauthorized},
		{"bad token", "Bearer nope", http.StatusUnauthorized},
	} {
		t.Run(tc.name, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodPost, "/api/v2/series", nil)
			if tc.header != "" {
				req.Header.Set("Authorization", tc.header)
			}
			rec := httptest.NewRecorder()
			h.ServeHTTP(rec, req)
			if rec.Code != tc.want {
				t.Fatalf("status = %d, want %d", rec.Code, tc.want)
			}
		})
	}
}
