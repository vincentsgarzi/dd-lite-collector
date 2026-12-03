// Package auth verifies the JWT bearer tokens that agents present to the
// intake endpoint. Each token carries the ID of the API key it was minted for.
package auth

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/golang-jwt/jwt/v5"
)

var (
	ErrMissingToken = errors.New("auth: missing bearer token")
	ErrInvalidToken = errors.New("auth: invalid token")
)

// MinSecretLen is the minimum HMAC secret length (256 bits for HS256).
const MinSecretLen = 32

// Claims are the verified claims of an intake token.
type Claims struct {
	APIKeyID  string
	OrgID     string
	Subject   string
	Issuer    string
	ExpiresAt time.Time
}

// Verifier issues and verifies HS256 intake tokens.
type Verifier struct {
	secret   []byte
	issuer   string
	audience string
}

func NewVerifier(secret []byte, issuer, audience string) (*Verifier, error) {
	if len(secret) < MinSecretLen {
		return nil, fmt.Errorf("auth: HMAC secret must be at least %d bytes", MinSecretLen)
	}
	if issuer == "" || audience == "" {
		return nil, errors.New("auth: issuer and audience are required")
	}
	return &Verifier{secret: secret, issuer: issuer, audience: audience}, nil
}

// Issue mints a token for apiKeyID that expires after ttl.
func (v *Verifier) Issue(apiKeyID, orgID string, ttl time.Duration) (string, error) {
	if apiKeyID == "" {
		return "", errors.New("auth: api key id is required")
	}
	now := time.Now()
	claims := jwt.MapClaims{
		"api_key_id": apiKeyID,
		"iss":        v.issuer,
		"aud":        v.audience,
		"sub":        apiKeyID,
		"iat":        now.Unix(),
		"nbf":        now.Unix(),
		"exp":        now.Add(ttl).Unix(),
	}
	if orgID != "" {
		claims["org_id"] = orgID
	}
	return jwt.NewWithClaims(jwt.SigningMethodHS256, claims).SignedString(v.secret)
}

// Verify parses raw, checks its signature, time claims, issuer, and audience,
// and returns its claims. Tokens are decoded as map claims so that agents can
// send vendor-specific claims without a schema change here.
//
// Only HS256 is accepted. iss, aud, and exp are required; aud may be a string
// or an array of strings that contains the configured audience. nbf and iat
// are checked when present.
func (v *Verifier) Verify(raw string) (*Claims, error) {
	mc := jwt.MapClaims{}
	token, err := jwt.ParseWithClaims(raw, mc, func(t *jwt.Token) (interface{}, error) {
		if t.Method != jwt.SigningMethodHS256 {
			return nil, fmt.Errorf("unexpected signing method %v", t.Header["alg"])
		}
		return v.secret, nil
	},
		jwt.WithValidMethods([]string{jwt.SigningMethodHS256.Alg()}),
		jwt.WithIssuer(v.issuer),
		jwt.WithAudience(v.audience),
		jwt.WithExpirationRequired(),
		jwt.WithIssuedAt(),
	)
	if err != nil {
		return nil, fmt.Errorf("%w: %v", ErrInvalidToken, err)
	}
	if !token.Valid {
		return nil, ErrInvalidToken
	}
	exp, err := mc.GetExpirationTime()
	if err != nil || exp == nil {
		return nil, fmt.Errorf("%w: missing exp", ErrInvalidToken)
	}
	c := &Claims{
		APIKeyID:  stringClaim(mc, "api_key_id"),
		OrgID:     stringClaim(mc, "org_id"),
		Subject:   stringClaim(mc, "sub"),
		Issuer:    stringClaim(mc, "iss"),
		ExpiresAt: exp.Time,
	}
	if c.APIKeyID == "" {
		return nil, fmt.Errorf("%w: missing api_key_id", ErrInvalidToken)
	}
	return c, nil
}

func stringClaim(mc jwt.MapClaims, key string) string {
	s, _ := mc[key].(string)
	return s
}

type claimsKey struct{}

// ClaimsFromContext returns the claims that Middleware stored on the request.
func ClaimsFromContext(ctx context.Context) (*Claims, bool) {
	c, ok := ctx.Value(claimsKey{}).(*Claims)
	return c, ok
}

// Middleware rejects requests without a valid bearer token.
func (v *Verifier) Middleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		raw, err := BearerToken(r)
		if err == nil {
			var claims *Claims
			claims, err = v.Verify(raw)
			if err == nil {
				next.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), claimsKey{}, claims)))
				return
			}
		}
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("WWW-Authenticate", `Bearer realm="dd-lite-intake"`)
		w.WriteHeader(http.StatusUnauthorized)
		_, _ = w.Write([]byte(`{"errors":["unauthorized"]}`))
	})
}

// BearerToken extracts the token from an "Authorization: Bearer <token>" header.
func BearerToken(r *http.Request) (string, error) {
	h := r.Header.Get("Authorization")
	const prefix = "bearer "
	if len(h) <= len(prefix) || !strings.EqualFold(h[:len(prefix)], prefix) {
		return "", ErrMissingToken
	}
	return strings.TrimSpace(h[len(prefix):]), nil
}
