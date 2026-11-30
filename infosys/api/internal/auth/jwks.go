package auth

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rsa"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"math/big"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/golang-jwt/jwt/v5"
)

var ErrNoSupabaseURL = errors.New("SUPABASE_URL is not configured")

type jwk struct {
	Kty string `json:"kty"`
	Kid string `json:"kid"`
	Crv string `json:"crv"`
	N   string `json:"n"`
	E   string `json:"e"`
	X   string `json:"x"`
	Y   string `json:"y"`
}

type jwksResponse struct {
	Keys []jwk `json:"keys"`
}

type cachedKey struct {
	key   any
	alg   string
	found bool
}

// Verifier resolves Supabase signing keys from the project's JWKS endpoint and
// verifies access tokens. Keys are cached for one hour, mirroring the Python
// implementation.
type Verifier struct {
	supabaseURL string
	issuer      string
	client      *http.Client

	mu        sync.Mutex
	keys      map[string]cachedKey
	fetchedAt time.Time
}

func NewVerifier(supabaseURL string) *Verifier {
	base := strings.TrimRight(supabaseURL, "/")
	return &Verifier{
		supabaseURL: base,
		issuer:      base + "/auth/v1",
		client:      &http.Client{Timeout: 10 * time.Second},
		keys:        make(map[string]cachedKey),
	}
}

// Verify returns the token claims after checking signature, audience and
// issuer. The algorithm is selected by the matching JWK, as in the Python
// backend (RS256 for RSA keys, ES256 for P-256 keys).
func (v *Verifier) Verify(token string) (jwt.MapClaims, error) {
	if v.supabaseURL == "" {
		return nil, ErrNoSupabaseURL
	}

	parsed, _, err := jwt.NewParser().ParseUnverified(token, jwt.MapClaims{})
	if err != nil {
		return nil, err
	}
	kid, _ := parsed.Header["kid"].(string)
	if kid == "" {
		return nil, errors.New("token has no kid")
	}

	key, alg, err := v.keyFor(kid)
	if err != nil {
		return nil, err
	}

	claims := jwt.MapClaims{}
	_, err = jwt.ParseWithClaims(token, claims, func(t *jwt.Token) (any, error) {
		return key, nil
	},
		jwt.WithValidMethods([]string{alg}),
		jwt.WithAudience("authenticated"),
		jwt.WithIssuer(v.issuer),
	)
	if err != nil {
		return nil, err
	}
	if sub, _ := claims["sub"].(string); sub == "" {
		return nil, errors.New("token has no subject")
	}
	return claims, nil
}

func (v *Verifier) keyFor(kid string) (any, string, error) {
	v.mu.Lock()
	defer v.mu.Unlock()

	if entry, ok := v.keys[kid]; ok && time.Since(v.fetchedAt) < time.Hour {
		if !entry.found {
			return nil, "", fmt.Errorf("unknown signing key %q", kid)
		}
		return entry.key, entry.alg, nil
	}

	keys, err := v.fetch()
	if err != nil {
		return nil, "", err
	}
	v.keys = keys
	v.fetchedAt = time.Now()

	entry, ok := v.keys[kid]
	if !ok || !entry.found {
		return nil, "", fmt.Errorf("unknown signing key %q", kid)
	}
	return entry.key, entry.alg, nil
}

func (v *Verifier) fetch() (map[string]cachedKey, error) {
	url := v.supabaseURL + "/auth/v1/.well-known/jwks.json"
	resp, err := v.client.Get(url)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("jwks request failed with status %d", resp.StatusCode)
	}

	var payload jwksResponse
	if err := json.NewDecoder(resp.Body).Decode(&payload); err != nil {
		return nil, err
	}

	keys := make(map[string]cachedKey, len(payload.Keys))
	for _, item := range payload.Keys {
		if item.Kid == "" {
			continue
		}
		key, alg, err := parseJWK(item)
		if err != nil {
			continue
		}
		keys[item.Kid] = cachedKey{key: key, alg: alg, found: true}
	}
	return keys, nil
}

func parseJWK(item jwk) (any, string, error) {
	switch item.Kty {
	case "RSA":
		nBytes, err := b64url(item.N)
		if err != nil {
			return nil, "", err
		}
		eBytes, err := b64url(item.E)
		if err != nil {
			return nil, "", err
		}
		e := 0
		for _, b := range eBytes {
			e = e<<8 | int(b)
		}
		return &rsa.PublicKey{N: new(big.Int).SetBytes(nBytes), E: e}, "RS256", nil
	case "EC":
		if item.Crv != "P-256" {
			return nil, "", fmt.Errorf("unsupported curve %q", item.Crv)
		}
		xBytes, err := b64url(item.X)
		if err != nil {
			return nil, "", err
		}
		yBytes, err := b64url(item.Y)
		if err != nil {
			return nil, "", err
		}
		return &ecdsa.PublicKey{
			Curve: elliptic.P256(),
			X:     new(big.Int).SetBytes(xBytes),
			Y:     new(big.Int).SetBytes(yBytes),
		}, "ES256", nil
	default:
		return nil, "", fmt.Errorf("unsupported key type %q", item.Kty)
	}
}

func b64url(value string) ([]byte, error) {
	if value == "" {
		return nil, errors.New("empty base64 value")
	}
	return base64.RawURLEncoding.DecodeString(strings.TrimRight(value, "="))
}
