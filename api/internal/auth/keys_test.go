package auth

import (
	"context"
	"crypto/rand"
	"crypto/rsa"
	"encoding/base64"
	"encoding/json"
	"errors"
	"math/big"
	"net/http"
	"net/http/httptest"
	"testing"
)

// pool is a user pool's key endpoint, whose keys the test can change.
type pool struct {
	keys    []map[string]string
	status  int
	fetches int
}

func (p *pool) ServeHTTP(w http.ResponseWriter, _ *http.Request) {
	p.fetches++
	w.WriteHeader(p.status)
	_ = json.NewEncoder(w).Encode(map[string]any{"keys": p.keys})
}

func newPool(t *testing.T, ids ...string) (*pool, *keySet) {
	t.Helper()
	p := &pool{status: http.StatusOK}
	p.publish(t, ids...)
	server := httptest.NewServer(p)
	t.Cleanup(server.Close)
	return p, &keySet{url: server.URL, client: server.Client()}
}

func (p *pool) publish(t *testing.T, ids ...string) {
	t.Helper()
	p.keys = nil
	for _, id := range ids {
		key, err := rsa.GenerateKey(rand.Reader, 1024) // small, so the tests are quick
		if err != nil {
			t.Fatal(err)
		}
		encode := base64.RawURLEncoding.EncodeToString
		p.keys = append(p.keys, map[string]string{"kid": id, "kty": "RSA", "n": encode(key.N.Bytes()), "e": encode(big.NewInt(int64(key.E)).Bytes())})
	}
}

func (s *keySet) want(t *testing.T, id string, want error) {
	t.Helper()
	key, err := s.get(context.Background(), id)
	if !errors.Is(err, want) || (key == nil) != (err != nil) {
		t.Errorf("get(%q) = %v, %v, want error %v", id, key, err, want)
	}
}

func (p *pool) wantFetches(t *testing.T, want int) {
	t.Helper()
	if p.fetches != want {
		t.Errorf("%d fetches, want %d", p.fetches, want)
	}
}

func TestKeysAreFetchedOnceAndKept(t *testing.T) {
	p, set := newPool(t, "one", "two")
	p.wantFetches(t, 0)
	for range 3 {
		set.want(t, "one", nil)
		set.want(t, "two", nil)
	}
	p.wantFetches(t, 1)
}

func TestANewKeyIsFetchedButNotTooOften(t *testing.T) {
	p, set := newPool(t, "one")
	set.want(t, "one", nil)
	p.publish(t, "one", "new")
	set.want(t, "new", errUnknownKey) // a minute hasn't passed
	p.wantFetches(t, 1)
	set.tried = set.tried.Add(-keysRetry)
	set.want(t, "new", nil)
	set.want(t, "made-up", errUnknownKey)
	p.wantFetches(t, 2)
}

func TestAWithdrawnKeyStopsWorking(t *testing.T) {
	p, set := newPool(t, "one")
	set.want(t, "one", nil)
	p.publish(t, "two")
	set.fetched, set.tried = set.fetched.Add(-keysMaxAge), set.tried.Add(-keysMaxAge)
	set.want(t, "one", errUnknownKey)
	set.want(t, "two", nil)
}

func TestOldKeysOutliveAnOutage(t *testing.T) {
	p, set := newPool(t, "one")
	set.want(t, "one", nil)
	p.status = http.StatusServiceUnavailable
	set.fetched, set.tried = set.fetched.Add(-keysMaxAge), set.tried.Add(-keysMaxAge)
	set.want(t, "one", nil)
	set.want(t, "one", nil)
	p.wantFetches(t, 2)
}

func TestNoKeysAtAll(t *testing.T) {
	p, set := newPool(t, "one")
	p.status = http.StatusServiceUnavailable
	set.want(t, "one", errNoKeys)
	set.want(t, "one", errNoKeys)
	p.wantFetches(t, 1)
	p.status = http.StatusOK
	set.tried = set.tried.Add(-keysRetry)
	set.want(t, "one", nil)
}

func TestAHangUpDoesntStopTheFetch(t *testing.T) {
	_, set := newPool(t, "one")
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := set.get(ctx, "one"); err != nil {
		t.Error(err)
	}
}

func TestKeysWeCantUse(t *testing.T) {
	p, set := newPool(t)
	p.keys = []map[string]string{{"kid": "elliptic", "kty": "EC"}, {"kid": "broken", "kty": "RSA", "n": "!", "e": "AQAB"}}
	set.want(t, "elliptic", errNoKeys)
}
