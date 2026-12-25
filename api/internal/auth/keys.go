package auth

import (
	"context"
	"crypto/rsa"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math/big"
	"net/http"
	"sync"
	"time"
)

const (
	keysMaxAge = time.Hour   // so a key the pool withdraws stops working
	keysRetry  = time.Minute // so tokens with made-up key ids can't flood Cognito
)

var (
	errNoKeys     = errors.New("the user pool's public keys couldn't be fetched")
	errUnknownKey = errors.New("signed with a key the user pool doesn't have")
)

// keySet holds a user pool's public keys. It fetches them when it needs to, and keeps
// them, because every signed-in request uses one and they rarely change.
type keySet struct {
	url    string
	client *http.Client

	mu      sync.Mutex
	keys    map[string]*rsa.PublicKey
	fetched time.Time // when keys was last replaced
	tried   time.Time // when a fetch last started, whether or not it worked
	failure error     // why the last fetch failed
}

func (s *keySet) get(ctx context.Context, id string) (*rsa.PublicKey, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if key := s.keys[id]; key != nil && time.Since(s.fetched) < keysMaxAge {
		return key, nil
	}
	// Either the keys are old, or this one is new to us.
	if time.Since(s.tried) >= keysRetry {
		s.tried = time.Now()
		// The keys are for every request, so one caller hanging up doesn't stop the fetch.
		var keys map[string]*rsa.PublicKey
		if keys, s.failure = s.fetch(context.WithoutCancel(ctx)); s.failure == nil {
			s.keys, s.fetched = keys, time.Now()
		}
	}
	if key := s.keys[id]; key != nil {
		return key, nil // an old copy, when Cognito can't be reached
	}
	if s.keys == nil {
		return nil, fmt.Errorf("%w: %w", errNoKeys, s.failure)
	}
	return nil, errUnknownKey
}

func (s *keySet) fetch(ctx context.Context) (map[string]*rsa.PublicKey, error) {
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, s.url, nil)
	if err != nil {
		return nil, err
	}
	response, err := s.client.Do(request)
	if err != nil {
		return nil, err
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("%s: %s", s.url, response.Status)
	}
	// The format is RFC 7517's: n and e are the RSA modulus and exponent.
	var set struct {
		Keys []struct{ Kid, Kty, N, E string }
	}
	if err := json.NewDecoder(io.LimitReader(response.Body, 1<<20)).Decode(&set); err != nil {
		return nil, fmt.Errorf("%s: %w", s.url, err)
	}
	keys := map[string]*rsa.PublicKey{}
	for _, key := range set.Keys {
		n, nErr := base64.RawURLEncoding.DecodeString(key.N)
		e, eErr := base64.RawURLEncoding.DecodeString(key.E)
		if key.Kty != "RSA" || nErr != nil || eErr != nil || len(n) == 0 || len(e) == 0 || len(e) > 4 {
			continue // not a key we can use
		}
		keys[key.Kid] = &rsa.PublicKey{N: new(big.Int).SetBytes(n), E: int(new(big.Int).SetBytes(e).Int64())}
	}
	if len(keys) == 0 {
		return nil, fmt.Errorf("%s: no RSA keys", s.url)
	}
	return keys, nil
}
