package szamlazzhu

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"log/slog"
	"net/http"
	"time"

	"go.laravel.com/cache"
	"go.laravel.com/httpclient"
)

// sessionCookie is the cookie szamlazz.hu keeps its session in.
const sessionCookie = "JSESSIONID"

// session keeps the szamlazz.hu session ID between requests, so the Számla
// Agent need not sign in for each of them. A cache that fails never fails a
// request: the request only starts a new session.
type session struct {
	driver SessionDriver
	store  string
	key    string
	ttl    time.Duration
}

// newSession returns the session of the account the API key belongs to. The
// cache key holds the API key's SHA-256 hash, never the API key itself.
func newSession(cfg Config) session {
	hash := sha256.Sum256([]byte(cfg.APIKey))

	return session{
		driver: cfg.SessionDriver,
		store:  cfg.SessionCacheStore,
		key:    cfg.SessionCachePrefix + hex.EncodeToString(hash[:]),
		ttl:    cfg.SessionTTL,
	}
}

func (s session) cache(ctx context.Context) *cache.Cache {
	if s.store == "" {
		return cache.From(ctx)
	}

	return cache.Use(s.store)
}

// cookie returns the Cookie header that continues the kept session, or empty
// text when there is none.
func (s session) cookie(ctx context.Context) string {
	if s.driver == SessionNone {
		return ""
	}
	id, ok, err := s.cache(ctx).Get[string](ctx, s.key)
	if err != nil {
		slog.WarnContext(ctx, "The szamlazz.hu session ID couldn't be read from the cache.", "error", err)

		return ""
	}
	if !ok || id == "" {
		return ""
	}

	return sessionCookie + "=" + id
}

// remember keeps the session ID the answer sets, if it sets one.
func (s session) remember(ctx context.Context, res *httpclient.Response) {
	if s.driver == SessionNone {
		return
	}
	for _, cookie := range (&http.Response{Header: res.Header}).Cookies() {
		if cookie.Name != sessionCookie {
			continue
		}
		if err := s.cache(ctx).Put(ctx, s.key, cookie.Value, s.ttl); err != nil {
			slog.WarnContext(ctx, "The szamlazz.hu session ID couldn't be kept in the cache.", "error", err)
		}

		return
	}
}
