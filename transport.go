package main

import (
	"context"
	"errors"
	"io"
	"net"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"
)

// pauseHolder keeps the Retry-After of the last answer of one tool call: the
// Go SDK does not return it, and the error text names the pause.
type pauseHolder struct {
	mu      sync.Mutex
	seconds int
}

func (p *pauseHolder) get() int {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.seconds
}

type pauseKey struct{}

func withPauseHolder(ctx context.Context) (context.Context, *pauseHolder) {
	holder := &pauseHolder{}
	return context.WithValue(ctx, pauseKey{}, holder), holder
}

const maxRetryAfterSeconds = 120

// keyTerm is the safe term of the Idempotency-Key of one submit by the
// calendar. The deadline of a context runs on the monotonic clock, which stops
// while a Mac sleeps, so each HTTP attempt checks the calendar again.
type keyTerm struct {
	key       string
	until     time.Time
	now       func() time.Time
	cancel    context.CancelCauseFunc
	mu        sync.Mutex
	attempted bool
}

func (k *keyTerm) markAttempted() {
	k.mu.Lock()
	k.attempted = true
	k.mu.Unlock()
}

func (k *keyTerm) wasAttempted() bool {
	k.mu.Lock()
	defer k.mu.Unlock()
	return k.attempted
}

type keyTermKey struct{}

var errKeyExpired = errors.New("the safe term of the Idempotency-Key has ended")

// withKeyTerm: no attempt with key goes out once until has passed by now.
func withKeyTerm(ctx context.Context, key string, until time.Time, now func() time.Time) (context.Context, *keyTerm, context.CancelFunc) {
	ctx, cancel := context.WithCancelCause(ctx)
	term := &keyTerm{key: key, until: until, now: now, cancel: cancel}
	ctx = context.WithValue(ctx, keyTermKey{}, term)
	return ctx, term, func() { cancel(context.Canceled) }
}

// apiTransport sends the User-Agent of this server and notes Retry-After.
type apiTransport struct {
	base      http.RoundTripper
	userAgent string
}

// ended reports whether the term has passed; then it cancels the submit first,
// so the SDK stops instead of trying again.
func (k *keyTerm) ended() bool {
	if k.now().Before(k.until) {
		return false
	}
	k.cancel(errKeyExpired)
	return true
}

func (t *apiTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	term, ok := req.Context().Value(keyTermKey{}).(*keyTerm)
	ok = ok && req.Header.Get("Idempotency-Key") == term.key
	if ok && term.ended() {
		return nil, errKeyExpired
	}
	clone := req.Clone(req.Context())
	clone.Header.Set("User-Agent", t.userAgent)
	if ok && clone.GetBody != nil {
		// http.Transport repeats a request with an Idempotency-Key on its own
		// after a reused connection broke; it takes the body again from here.
		getBody := clone.GetBody
		clone.GetBody = func() (io.ReadCloser, error) {
			if term.ended() {
				return nil, errKeyExpired
			}
			return getBody()
		}
	}
	if ok {
		term.markAttempted()
	}
	resp, err := t.base.RoundTrip(clone)
	if err != nil {
		return resp, err
	}
	if holder, ok := req.Context().Value(pauseKey{}).(*pauseHolder); ok {
		seconds := 0
		if parsed, err := strconv.Atoi(strings.TrimSpace(resp.Header.Get("Retry-After"))); err == nil && parsed > 0 {
			seconds = min(parsed, maxRetryAfterSeconds)
		}
		holder.mu.Lock()
		holder.seconds = seconds
		holder.mu.Unlock()
	}
	return resp, nil
}

// newAPIClient mirrors the HTTP client of the Go SDK, which WithHTTPClient replaces.
func newAPIClient(userAgent string) *http.Client {
	dialer := &net.Dialer{Timeout: 5 * time.Second, KeepAlive: 30 * time.Second}
	return &http.Client{
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
		Transport: &apiTransport{
			userAgent: userAgent,
			base: &http.Transport{
				Proxy:                 http.ProxyFromEnvironment,
				DialContext:           dialer.DialContext,
				ForceAttemptHTTP2:     true,
				MaxIdleConns:          100,
				MaxIdleConnsPerHost:   100,
				IdleConnTimeout:       90 * time.Second,
				TLSHandshakeTimeout:   5 * time.Second,
				ExpectContinueTimeout: time.Second,
			},
		},
	}
}
