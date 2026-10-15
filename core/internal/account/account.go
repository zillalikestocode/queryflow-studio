package account

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"net/url"
	"os"
	"strings"
	"sync"
	"time"

	"github.com/zillalikestocode/queryflow-studio/core/internal/driver"
	"github.com/zillalikestocode/queryflow-studio/core/internal/secrets"
)

const (
	signInLimit = 5 * time.Minute
	earlyWindow = 60 * time.Second
)

func BaseURL() string {
	if v := os.Getenv("QUERYFLOW_CLOUD_URL"); v != "" {
		return v
	}
	return "https://api.queryflow.studio"
}

// SupabaseURL and SupabaseAnonKey have no safe hardcoded fallback the way
// BaseURL does: unlike our own cloud, there's no QueryFlow-operated Supabase
// project to default to. Both must be supplied at build/deploy time. The
// anon key is meant to be public — Supabase's security boundary is the JWT's
// signature and claims, never secrecy of this key — so embedding it in a
// desktop build carries no more risk than any web or mobile client doing
// the same, provided every table Supabase exposes has row level security on
// (cloud migration 00007), since this key is what the REST API checks.
//
// A release build bakes them in with the linker (`-ldflags "-X ...=..."`),
// because a double-clicked app inherits no shell environment; the env var
// still wins so a dev shell can point at staging without rebuilding.
var (
	builtSupabaseURL     string
	builtSupabaseAnonKey string
)

func SupabaseURL() string {
	if v := os.Getenv("QUERYFLOW_SUPABASE_URL"); v != "" {
		return v
	}
	return builtSupabaseURL
}

func SupabaseAnonKey() string {
	if v := os.Getenv("QUERYFLOW_SUPABASE_ANON_KEY"); v != "" {
		return v
	}
	return builtSupabaseAnonKey
}

// Scopes per provider, matching what the old hand-rolled OAuth client
// requested before Supabase took over as the provider — Google needs openid
// for an ID token.
var providerScopes = map[string]string{
	"google": "openid email profile",
}

type Status struct {
	SignedIn    bool         `json:"signedIn"`
	User        *User        `json:"user,omitempty"`
	Entitlement *Entitlement `json:"entitlement,omitempty"`
	Remaining   int          `json:"remaining"`
	Features    []string     `json:"features,omitempty"`
	Offline     bool         `json:"offline"`
}

type Manager struct {
	cloud   *cloud
	idp     *idp
	secrets secrets.Store
	// Keychain entry for the refresh token, namespaced by the identity
	// provider's host. A refresh token only means something to the project
	// that issued it; one shared slot let a dev build against staging and a
	// release build against prod overwrite each other's token, and whichever
	// launched second had its token rejected — and deleted — as revoked.
	refreshKey string

	mu         sync.Mutex
	access     string
	expiresAt  time.Time
	user       *User
	refreshing bool
	cached     Status // last Status successfully fetched from the cloud this run
}

func NewManager(cloudBase, supabaseURL, supabaseAnonKey string, vault secrets.Store) *Manager {
	return &Manager{
		cloud:      newCloud(cloudBase),
		idp:        newIDP(supabaseURL, supabaseAnonKey),
		secrets:    vault,
		refreshKey: "account.refresh:" + hostOf(supabaseURL),
	}
}

func hostOf(rawURL string) string {
	if u, err := url.Parse(rawURL); err == nil && u.Host != "" {
		return u.Host
	}
	return rawURL
}

// Signed-in state survives a restart because the refresh token is in the OS
// keychain, alongside connection secrets. The access token is memory-only and
// deliberately not persisted: it lives minutes, so storing it buys nothing
// and widens what a stolen keychain yields.
func (m *Manager) storedRefresh() (string, bool) {
	token, err := m.secrets.Get(m.refreshKey)
	if err != nil || token == "" {
		return "", false
	}
	return token, true
}

// newPKCE generates the verifier/challenge pair for one sign-in attempt. 32
// random bytes base64url-encoded gives a 43-character verifier — the RFC 7636
// minimum, comfortably inside its [43,128] bound — using the same
// crypto/rand-then-base64.RawURLEncoding shape already used for the loopback
// nonce in loopback.go. The challenge is what travels to Supabase up front;
// the verifier stays only in memory for this call and is sent once, at
// exchange, to prove the code came back to the same process that started it.
func newPKCE() (verifier, challenge string, err error) {
	raw := make([]byte, 32)
	if _, err := rand.Read(raw); err != nil {
		return "", "", driver.Wrap(driver.CodeInternal, err, "generate a sign-in challenge")
	}
	verifier = base64.RawURLEncoding.EncodeToString(raw)

	sum := sha256.Sum256([]byte(verifier))
	challenge = base64.RawURLEncoding.EncodeToString(sum[:])
	return verifier, challenge, nil
}

func (m *Manager) SignIn(ctx context.Context, provider string) (Status, error) {
	provider = strings.ToLower(strings.TrimSpace(provider))
	scopes, ok := providerScopes[provider]
	if !ok {
		return Status{}, driver.Errf(driver.CodeInvalidRequest,
			"unknown sign-in provider %q", provider)
	}

	verifier, challenge, err := newPKCE()
	if err != nil {
		return Status{}, err
	}

	l, err := listen()
	if err != nil {
		return Status{}, err
	}
	defer l.close()

	// A sign-in that is never completed must not hold the port forever, and the
	// caller's own cancellation still applies through the parent.
	ctx, cancel := context.WithTimeout(ctx, signInLimit)
	defer cancel()

	if err := openBrowser(m.idp.authorizeURL(provider, l.redirect(), scopes, challenge)); err != nil {
		return Status{}, err
	}

	code, err := l.wait(ctx)
	if err != nil {
		return Status{}, err
	}

	sess, err := m.idp.exchangePKCE(ctx, code, verifier)
	if err != nil {
		return Status{}, err
	}
	return m.adopt(ctx, sess)
}

func (m *Manager) RequestCode(ctx context.Context, email string) error {
	return m.idp.requestOTP(ctx, email)
}

func (m *Manager) VerifyCode(ctx context.Context, email, code string) (Status, error) {
	sess, err := m.idp.verifyOTP(ctx, email, code)
	if err != nil {
		return Status{}, err
	}
	return m.adopt(ctx, sess)
}

func (m *Manager) adopt(ctx context.Context, sess session) (Status, error) {
	if err := m.secrets.Set(m.refreshKey, sess.RefreshToken); err != nil {
		return Status{}, err
	}

	user := User{ID: sess.User.ID, Email: sess.User.Email}
	m.mu.Lock()
	m.access = sess.AccessToken
	m.expiresAt = time.Unix(sess.ExpiresAt, 0)
	m.user = &user
	m.mu.Unlock()

	return m.Status(ctx)
}

func (m *Manager) SignOut(ctx context.Context) error {
	_, hadRefresh := m.storedRefresh()

	m.mu.Lock()
	access := m.access
	m.access = ""
	m.expiresAt = time.Time{}
	m.user = nil
	m.mu.Unlock()

	// The local session is cleared first and unconditionally. If the network
	// call fails, the user is still signed out on this machine, which is what
	// they asked for; the refresh token expires on its own.
	if err := m.secrets.Delete(m.refreshKey); err != nil {
		return err
	}

	// Supabase's /logout is bearer-authenticated on the access token, unlike
	// our old one, which took the very refresh token just deleted above. Cost
	// accepted: if this run never made an authenticated call, access is still
	// empty here, and the server-side session outlives local sign-out until
	// the refresh token's own TTL ends it — not worth a blocking refresh on
	// every sign-out just to close that gap.
	if hadRefresh && access != "" {
		m.idp.logout(ctx, access)
	}
	return nil
}

// Token returns an access token good for the next call, refreshing when it is
// missing or close to expiry. `refreshing` collapses concurrent callers onto
// one network round trip — and matters more than usual here, because
// Supabase rotates the refresh token on every use and treats a replay as
// theft. Two parallel refreshes with the same stored token would revoke the
// whole family.
func (m *Manager) Token(ctx context.Context) (string, error) {
	m.mu.Lock()
	if m.access != "" && time.Until(m.expiresAt) > earlyWindow {
		token := m.access
		m.mu.Unlock()
		return token, nil
	}
	for m.refreshing {
		m.mu.Unlock()
		select {
		case <-ctx.Done():
			return "", driver.Wrap(driver.CodeCanceled, ctx.Err(), "cancelled while waiting to refresh")
		case <-time.After(25 * time.Millisecond):
		}
		m.mu.Lock()
		if m.access != "" && time.Until(m.expiresAt) > earlyWindow {
			token := m.access
			m.mu.Unlock()
			return token, nil
		}
	}
	m.refreshing = true
	m.mu.Unlock()

	defer func() {
		m.mu.Lock()
		m.refreshing = false
		m.mu.Unlock()
	}()

	stored, ok := m.storedRefresh()
	if !ok {
		return "", driver.Errf(driver.CodeUnauthenticated, "sign in to use this")
	}

	sess, err := m.idp.refresh(ctx, stored)
	if err != nil {
		// A rejected refresh token is terminal: expired, revoked, or its
		// family killed by a replay. decodeIDPError already folds every
		// non-5xx, non-429 rejection down to CodeUnauthenticated — Supabase's
		// own error shape is inconsistent enough across endpoints that
		// matching a specific error/error_code string here would be fragile.
		if driver.CodeOf(err) == driver.CodeUnauthenticated {
			m.secrets.Delete(m.refreshKey)
			m.mu.Lock()
			m.access, m.user = "", nil
			m.expiresAt = time.Time{}
			m.mu.Unlock()
		}
		return "", err
	}

	if err := m.secrets.Set(m.refreshKey, sess.RefreshToken); err != nil {
		return "", err
	}

	m.mu.Lock()
	m.access = sess.AccessToken
	m.expiresAt = time.Unix(sess.ExpiresAt, 0)
	m.mu.Unlock()

	return sess.AccessToken, nil
}

func (m *Manager) Status(ctx context.Context) (Status, error) {
	if _, ok := m.storedRefresh(); !ok {
		return Status{SignedIn: false, Remaining: 0}, nil
	}

	token, err := m.Token(ctx)
	if err != nil {
		if driver.CodeOf(err) == driver.CodeUnauthenticated {
			return Status{SignedIn: false}, nil
		}
		// The identity provider or our own cloud not being reachable is not
		// the same failure as either one rejecting us: everything except AI
		// is supposed to keep working offline, so this degrades to the last
		// known status instead of surfacing an error the frontend has no
		// defined way to render.
		if driver.CodeOf(err) == driver.CodeUpstream {
			return m.offlineStatus(), nil
		}
		return Status{}, err
	}

	me, err := m.cloud.me(ctx, token)
	if err != nil {
		if driver.CodeOf(err) == driver.CodeUpstream {
			return m.offlineStatus(), nil
		}
		return Status{}, err
	}

	entitlement := me.Entitlement
	m.mu.Lock()
	if m.user == nil || m.user.ID != me.UserID {
		m.user = &User{ID: me.UserID, Email: me.Email}
	}
	user := *m.user

	status := Status{
		SignedIn:    true,
		User:        &user,
		Entitlement: &entitlement,
		Remaining:   me.Remaining,
		Features:    me.Features,
	}
	m.cached = status
	m.mu.Unlock()

	return status, nil
}

// offlineStatus reports the last status this Manager fetched successfully,
// with Offline set so the caller can tell "signed in, stale" from "signed
// in, current" without a second round trip. Only called for
// driver.CodeUpstream — a real error from a reachable cloud (an internal 500
// with a valid error envelope, say) is a different problem and is not
// swallowed here.
//
// If nothing has been fetched yet this run — the app launched while already
// offline — m.cached is still its zero value. SignedIn is forced to true
// regardless: a stored refresh token is what SignedIn actually certifies,
// and reporting false here would route an already-signed-in user through
// sign-in again for no reason.
func (m *Manager) offlineStatus() Status {
	m.mu.Lock()
	status := m.cached
	m.mu.Unlock()

	status.SignedIn = true
	status.Offline = true
	return status
}

// RunAI attaches a valid access token and forwards. The context has already
// been built and disclosed by the caller; nothing here reaches a database.
func (m *Manager) RunAI(ctx context.Context, feature string, input any) (AIResult, error) {
	token, err := m.Token(ctx)
	if err != nil {
		return AIResult{}, err
	}
	return m.cloud.runAI(ctx, token, feature, input)
}
