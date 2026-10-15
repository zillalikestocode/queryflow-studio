package account

import (
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/zillalikestocode/queryflow-studio/core/internal/driver"
	"github.com/zillalikestocode/queryflow-studio/core/internal/secrets"
)

func TestLoopbackBindsToLoopbackOnly(t *testing.T) {
	l, err := listen()
	if err != nil {
		t.Fatalf("listen: %v", err)
	}
	defer l.close()

	addr := l.tcp.Addr().String()
	if !strings.HasPrefix(addr, "127.0.0.1:") {
		t.Fatalf("listener bound to %s, not loopback", addr)
	}
	if strings.HasSuffix(addr, ":0") {
		t.Fatal("no real port was assigned")
	}
}

func TestLoopbackDeliversTheCode(t *testing.T) {
	l, err := listen()
	if err != nil {
		t.Fatalf("listen: %v", err)
	}
	defer l.close()

	go func() {
		resp, err := http.Get(l.redirect() + "&code=exchange-123")
		if err == nil {
			resp.Body.Close()
		}
	}()

	code, err := l.wait(context.Background())
	if err != nil {
		t.Fatalf("wait: %v", err)
	}
	if code != "exchange-123" {
		t.Fatalf("code = %q", code)
	}
}

// Any local process can reach a loopback port. Without the nonce another
// program could deliver its own exchange code and sign the app into an account
// the user does not own.
func TestLoopbackRejectsAForeignNonce(t *testing.T) {
	l, err := listen()
	if err != nil {
		t.Fatalf("listen: %v", err)
	}
	defer l.close()

	base := strings.Split(l.redirect(), "?")[0]

	for _, attempt := range []string{
		base + "?code=attacker",
		base + "?s=&code=attacker",
		base + "?s=wrong-nonce&code=attacker",
	} {
		resp, err := http.Get(attempt)
		if err != nil {
			t.Fatalf("get: %v", err)
		}
		resp.Body.Close()

		if resp.StatusCode != http.StatusForbidden {
			t.Errorf("%s returned %d, want 403", attempt, resp.StatusCode)
		}
	}

	// Nothing may have been delivered by any of those.
	ctx, cancel := context.WithTimeout(context.Background(), 150*time.Millisecond)
	defer cancel()

	if _, err := l.wait(ctx); driver.CodeOf(err) != driver.CodeCanceled {
		t.Errorf("a forged callback was delivered: %v", err)
	}
}

func TestLoopbackReportsProviderDenial(t *testing.T) {
	l, err := listen()
	if err != nil {
		t.Fatalf("listen: %v", err)
	}
	defer l.close()

	go func() {
		resp, err := http.Get(l.redirect() + "&error=access_denied")
		if err == nil {
			resp.Body.Close()
		}
	}()

	_, err = l.wait(context.Background())
	if driver.CodeOf(err) != driver.CodeUnauthenticated {
		t.Fatalf("want unauthenticated, got %v", err)
	}
}

func TestLoopbackCancels(t *testing.T) {
	l, err := listen()
	if err != nil {
		t.Fatalf("listen: %v", err)
	}
	defer l.close()

	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	_, err = l.wait(ctx)
	if driver.CodeOf(err) != driver.CodeCanceled {
		t.Fatalf("want canceled, got %v", err)
	}
}

func TestRedirectCarriesTheNonce(t *testing.T) {
	l, err := listen()
	if err != nil {
		t.Fatalf("listen: %v", err)
	}
	defer l.close()

	u, err := url.Parse(l.redirect())
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	if u.Query().Get("s") != l.nonce {
		t.Errorf("redirect does not carry the nonce: %s", l.redirect())
	}
}

// fakeServer stands in for both Supabase Auth (/auth/v1/*) and our own cloud
// (/v1/*) — one httptest.Server, since the path prefixes never collide and
// NewManager is happy to point cloudBase and supabaseURL at the same origin.
type fakeServer struct {
	*httptest.Server
	refreshes atomic.Int32
	issued    atomic.Int32
	rejectAll atomic.Bool
}

func newFakeServer(t *testing.T) *fakeServer {
	t.Helper()
	f := &fakeServer{}

	mux := http.NewServeMux()

	mux.HandleFunc("POST /auth/v1/token", func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Query().Get("grant_type") {
		case "refresh_token":
			f.refreshes.Add(1)
			if f.rejectAll.Load() {
				w.WriteHeader(http.StatusBadRequest)
				json.NewEncoder(w).Encode(map[string]any{
					"error": "invalid_grant", "error_description": "Invalid Refresh Token",
				})
				return
			}
			n := f.issued.Add(1)
			writeSession(w, n)

		case "pkce":
			var body struct {
				AuthCode     string `json:"auth_code"`
				CodeVerifier string `json:"code_verifier"`
			}
			json.NewDecoder(r.Body).Decode(&body)
			if body.AuthCode != "valid-code" || body.CodeVerifier == "" {
				w.WriteHeader(http.StatusBadRequest)
				json.NewEncoder(w).Encode(map[string]any{
					"error": "invalid_grant", "error_description": "invalid auth code",
				})
				return
			}
			n := f.issued.Add(1)
			writeSession(w, n)

		default:
			w.WriteHeader(http.StatusBadRequest)
		}
	})

	mux.HandleFunc("POST /auth/v1/otp", func(w http.ResponseWriter, r *http.Request) {
		json.NewEncoder(w).Encode(map[string]any{"message_id": "msg-1"})
	})

	mux.HandleFunc("POST /auth/v1/verify", func(w http.ResponseWriter, r *http.Request) {
		var body struct{ Email, Token string }
		json.NewDecoder(r.Body).Decode(&body)

		if body.Token != "424242" {
			w.WriteHeader(http.StatusUnauthorized)
			json.NewEncoder(w).Encode(map[string]any{
				"error_code": "otp_expired", "msg": "Token has expired or is invalid",
			})
			return
		}
		writeSession(w, f.issued.Add(1))
	})

	mux.HandleFunc("POST /auth/v1/logout", func(w http.ResponseWriter, r *http.Request) {
		if !strings.HasPrefix(r.Header.Get("Authorization"), "Bearer access-") {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	})

	mux.HandleFunc("GET /v1/me", func(w http.ResponseWriter, r *http.Request) {
		if !strings.HasPrefix(r.Header.Get("Authorization"), "Bearer access-") {
			w.WriteHeader(http.StatusUnauthorized)
			json.NewEncoder(w).Encode(map[string]any{
				"error": map[string]any{"code": "unauthenticated", "message": "no"},
			})
			return
		}
		json.NewEncoder(w).Encode(map[string]any{
			"userId":      "11111111-1111-4111-8111-111111111111",
			"email":       "ada@example.test",
			"entitlement": map[string]any{"planId": "free", "tier": "free", "status": "active", "promptCount": 3, "promptLimit": 10},
			"remaining":   7,
			"features":    []string{"query_explainer", "auto_summarize"},
		})
	})

	f.Server = httptest.NewServer(mux)
	t.Cleanup(f.Close)
	return f
}

func writeSession(w http.ResponseWriter, n int32) {
	json.NewEncoder(w).Encode(map[string]any{
		"access_token":  "access-" + string(rune('a'+n)),
		"refresh_token": "refresh-" + string(rune('a'+n)),
		"token_type":    "bearer",
		"expires_in":    900,
		"expires_at":    time.Now().Add(15 * time.Minute).Unix(),
		"user": map[string]any{
			"id":    "11111111-1111-4111-8111-111111111111",
			"email": "ada@example.test",
		},
	})
}

func testManager(t *testing.T) (*Manager, *fakeServer, *secrets.Memory) {
	t.Helper()
	srv := newFakeServer(t)
	vault := secrets.NewMemory()
	return NewManager(srv.URL, srv.URL, "test-anon-key", vault), srv, vault
}

func TestSignedOutStatus(t *testing.T) {
	m, _, _ := testManager(t)

	got, err := m.Status(context.Background())
	if err != nil {
		t.Fatalf("status: %v", err)
	}
	if got.SignedIn {
		t.Error("reported signed in with an empty keychain")
	}
}

func TestVerifyCodeStoresTheRefreshToken(t *testing.T) {
	m, _, vault := testManager(t)

	got, err := m.VerifyCode(context.Background(), "ada@example.test", "424242")
	if err != nil {
		t.Fatalf("verify: %v", err)
	}
	if !got.SignedIn || got.User == nil || got.User.Email != "ada@example.test" {
		t.Fatalf("unexpected status: %+v", got)
	}

	stored, err := vault.Get(m.refreshKey)
	if err != nil {
		t.Fatalf("keychain: %v", err)
	}
	if !strings.HasPrefix(stored, "refresh-") {
		t.Errorf("stored %q", stored)
	}
	if strings.Contains(stored, "access-") {
		t.Error("an access token was persisted")
	}
}

func TestWrongCodeIsRejected(t *testing.T) {
	m, _, vault := testManager(t)

	if _, err := m.VerifyCode(context.Background(), "ada@example.test", "000000"); err == nil {
		t.Fatal("a wrong code signed in")
	}
	if _, err := vault.Get(m.refreshKey); err == nil {
		t.Error("a failed sign-in wrote to the keychain")
	}
}

func TestTokenRefreshesWhenExpired(t *testing.T) {
	m, srv, vault := testManager(t)
	vault.Set(m.refreshKey, "refresh-stored")

	token, err := m.Token(context.Background())
	if err != nil {
		t.Fatalf("token: %v", err)
	}
	if !strings.HasPrefix(token, "access-") {
		t.Fatalf("token = %q", token)
	}
	if srv.refreshes.Load() != 1 {
		t.Errorf("made %d refresh calls, want 1", srv.refreshes.Load())
	}

	// The rotated refresh token has to replace the old one, or the next
	// refresh replays a spent token and Supabase kills the family.
	stored, _ := vault.Get(m.refreshKey)
	if stored == "refresh-stored" {
		t.Error("the rotated refresh token was not stored")
	}
}

func TestValidTokenIsReused(t *testing.T) {
	m, srv, vault := testManager(t)
	vault.Set(m.refreshKey, "refresh-stored")

	first, err := m.Token(context.Background())
	if err != nil {
		t.Fatalf("first: %v", err)
	}
	second, err := m.Token(context.Background())
	if err != nil {
		t.Fatalf("second: %v", err)
	}
	if first != second {
		t.Error("a still-valid token was refreshed again")
	}
	if srv.refreshes.Load() != 1 {
		t.Errorf("made %d refresh calls, want 1", srv.refreshes.Load())
	}
}

// Two clients racing to refresh the same stored token must not both send it —
// Supabase rotates on every use and treats a replay as theft, so two parallel
// refreshes with the same value would revoke the whole family.
func TestConcurrentTokenCallsRefreshOnce(t *testing.T) {
	m, srv, vault := testManager(t)
	vault.Set(m.refreshKey, "refresh-stored")

	var wg sync.WaitGroup
	for range 20 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if _, err := m.Token(context.Background()); err != nil {
				t.Errorf("token: %v", err)
			}
		}()
	}
	wg.Wait()

	if srv.refreshes.Load() != 1 {
		t.Errorf("made %d refresh calls, want 1", srv.refreshes.Load())
	}
}

func TestRejectedRefreshClearsTheKeychain(t *testing.T) {
	m, srv, vault := testManager(t)
	vault.Set(m.refreshKey, "refresh-stored")
	srv.rejectAll.Store(true)

	if _, err := m.Token(context.Background()); err == nil {
		t.Fatal("a rejected refresh succeeded")
	}
	if _, err := vault.Get(m.refreshKey); err == nil {
		t.Error("a dead refresh token survived in the keychain")
	}
}

func TestSignOutClearsEverything(t *testing.T) {
	m, _, vault := testManager(t)

	if _, err := m.VerifyCode(context.Background(), "ada@example.test", "424242"); err != nil {
		t.Fatalf("verify: %v", err)
	}
	if err := m.SignOut(context.Background()); err != nil {
		t.Fatalf("sign out: %v", err)
	}

	if _, err := vault.Get(m.refreshKey); err == nil {
		t.Error("the refresh token survived sign-out")
	}

	got, _ := m.Status(context.Background())
	if got.SignedIn {
		t.Error("still signed in")
	}
}

// Sign-out must work offline: the user asked to be signed out on this machine,
// and the refresh token expires on its own.
func TestSignOutSucceedsWhenTheServiceIsDown(t *testing.T) {
	m, srv, vault := testManager(t)
	vault.Set(m.refreshKey, "refresh-stored")
	srv.Close()

	if err := m.SignOut(context.Background()); err != nil {
		t.Fatalf("sign out failed with the service down: %v", err)
	}
	if _, err := vault.Get(m.refreshKey); err == nil {
		t.Error("the refresh token survived")
	}
}

// Status must degrade rather than error when the cloud is unreachable: only
// AI is supposed to require connectivity, so a signed-in user going offline
// should still see their last known plan, not a broken account panel.
func TestStatusDegradesWhenOfflineAfterASuccessfulFetch(t *testing.T) {
	m, srv, vault := testManager(t)
	vault.Set(m.refreshKey, "refresh-stored")

	first, err := m.Status(context.Background())
	if err != nil {
		t.Fatalf("status: %v", err)
	}
	if !first.SignedIn || first.Offline {
		t.Fatalf("unexpected first status: %+v", first)
	}

	srv.Close()

	second, err := m.Status(context.Background())
	if err != nil {
		t.Fatalf("status while offline returned an error instead of degrading: %v", err)
	}
	if !second.SignedIn {
		t.Error("reported signed out while offline, but a refresh token is stored")
	}
	if !second.Offline {
		t.Error("did not report Offline")
	}
	if second.Remaining != first.Remaining {
		t.Errorf("remaining = %d, want the cached %d", second.Remaining, first.Remaining)
	}
}

// A cold start while already offline has no cached status to fall back on.
// SignedIn must still be true — a stored refresh token is what SignedIn
// certifies — but nothing about the user's plan can be invented.
func TestStatusOfflineOnColdStart(t *testing.T) {
	m, srv, vault := testManager(t)
	vault.Set(m.refreshKey, "refresh-stored")
	srv.Close()

	got, err := m.Status(context.Background())
	if err != nil {
		t.Fatalf("status while offline returned an error instead of degrading: %v", err)
	}
	if !got.SignedIn {
		t.Error("reported signed out while offline, but a refresh token is stored")
	}
	if !got.Offline {
		t.Error("did not report Offline")
	}
	if got.User != nil {
		t.Errorf("fabricated a user on a cold offline start: %+v", got.User)
	}
}

func TestUnknownProviderIsRejected(t *testing.T) {
	m, _, _ := testManager(t)

	for _, provider := range []string{"", "facebook", "twitter"} {
		_, err := m.SignIn(context.Background(), provider)
		if driver.CodeOf(err) != driver.CodeInvalidRequest {
			t.Errorf("%q: want invalid_request, got %v", provider, err)
		}
	}
}

func TestPKCEChallengeMatchesVerifier(t *testing.T) {
	verifier, challenge, err := newPKCE()
	if err != nil {
		t.Fatalf("newPKCE: %v", err)
	}
	if len(verifier) < 43 {
		t.Errorf("verifier is only %d characters, RFC 7636 requires at least 43", len(verifier))
	}

	sum := sha256.Sum256([]byte(verifier))
	want := base64.RawURLEncoding.EncodeToString(sum[:])
	if challenge != want {
		t.Error("challenge is not S256(verifier)")
	}

	verifier2, _, err := newPKCE()
	if err != nil {
		t.Fatalf("newPKCE: %v", err)
	}
	if verifier == verifier2 {
		t.Error("two calls produced the same verifier")
	}
}

func TestAuthorizeURLCarriesProviderScopesAndPKCE(t *testing.T) {
	i := newIDP("https://abcdefgh.supabase.co", "anon-key")

	got := i.authorizeURL("google", "http://127.0.0.1:5000/callback?s=abc", "openid email profile", "the-challenge")
	u, err := url.Parse(got)
	if err != nil {
		t.Fatalf("parse: %v", err)
	}

	if u.Host != "abcdefgh.supabase.co" || u.Path != "/auth/v1/authorize" {
		t.Fatalf("url = %s", got)
	}
	if u.Query().Get("provider") != "google" {
		t.Error("provider missing")
	}
	// The nonce must survive round-tripping through the query encoding.
	if u.Query().Get("redirect_to") != "http://127.0.0.1:5000/callback?s=abc" {
		t.Errorf("redirect_to = %q", u.Query().Get("redirect_to"))
	}
	if u.Query().Get("scopes") != "openid email profile" {
		t.Errorf("scopes = %q", u.Query().Get("scopes"))
	}
	if u.Query().Get("code_challenge") != "the-challenge" {
		t.Error("code_challenge missing")
	}
	if u.Query().Get("code_challenge_method") != "s256" {
		t.Errorf("code_challenge_method = %q, want s256", u.Query().Get("code_challenge_method"))
	}
}

func TestPKCEExchangeRejectsAWrongCode(t *testing.T) {
	m, _, _ := testManager(t)

	_, err := m.idp.exchangePKCE(context.Background(), "not-the-code", "some-verifier")
	if driver.CodeOf(err) != driver.CodeUnauthenticated {
		t.Fatalf("want unauthenticated, got %v", err)
	}
}

func TestPKCEExchangeSucceeds(t *testing.T) {
	m, _, _ := testManager(t)

	sess, err := m.idp.exchangePKCE(context.Background(), "valid-code", "some-verifier")
	if err != nil {
		t.Fatalf("exchange: %v", err)
	}
	if sess.User.Email != "ada@example.test" {
		t.Errorf("user = %+v", sess.User)
	}
}

// GoTrue's own docs warn its error shape is inconsistent across endpoints, so
// decodeIDPError classifies by HTTP status rather than a specific
// error/error_code string — every non-5xx, non-429 4xx means "rejected".
func TestIDPErrorClassification(t *testing.T) {
	cases := []struct {
		status int
		body   string
		want   string
	}{
		{http.StatusBadRequest, `{"error":"invalid_grant","error_description":"Invalid Refresh Token"}`, driver.CodeUnauthenticated},
		{http.StatusUnauthorized, `{"error_code":"otp_expired","msg":"expired"}`, driver.CodeUnauthenticated},
		{http.StatusForbidden, `{"error_code":"user_banned","msg":"banned"}`, driver.CodeUnauthenticated},
		{http.StatusTooManyRequests, `{"error_code":"over_request_rate_limit"}`, "rate_limited"},
		{http.StatusInternalServerError, `{"msg":"internal error"}`, driver.CodeUpstream},
		{http.StatusBadGateway, `<html>gateway timeout</html>`, driver.CodeUpstream},
	}

	for _, c := range cases {
		err := decodeIDPError(c.status, []byte(c.body))
		if got := driver.CodeOf(err); got != c.want {
			t.Errorf("status %d: got %q, want %q", c.status, got, c.want)
		}
	}
}

// The cloud's codes pass through unchanged so the frontend keeps interpreting
// `code` in one place.
func TestCloudErrorCodesArePreserved(t *testing.T) {
	body := []byte(`{"error":{"code":"tier_too_low","message":"nixie_write requires the team plan","details":{"requiredTier":"team"}}}`)

	err := decodeCloudError(http.StatusPaymentRequired, body)
	if driver.CodeOf(err) != "tier_too_low" {
		t.Fatalf("code = %q", driver.CodeOf(err))
	}

	var e *driver.Error
	if !as(err, &e) {
		t.Fatal("not a driver.Error")
	}
	if e.Details["requiredTier"] != "team" {
		t.Errorf("details lost: %v", e.Details)
	}
}

func TestUnparsableCloudErrorBodyStillFails(t *testing.T) {
	err := decodeCloudError(http.StatusBadGateway, []byte("<html>gateway timeout</html>"))
	if driver.CodeOf(err) != driver.CodeUpstream {
		t.Fatalf("code = %q, want %s", driver.CodeOf(err), driver.CodeUpstream)
	}
}

func as(err error, target **driver.Error) bool {
	e, ok := err.(*driver.Error)
	if ok {
		*target = e
	}
	return ok
}

// Two managers against different identity providers must not share a
// keychain slot: a dev build on staging and a release build on prod used to
// overwrite each other's refresh token and sign each other out.
func TestRefreshTokenIsKeyedByProvider(t *testing.T) {
	vault := secrets.NewMemory()
	prod := NewManager("https://api.test", "https://prod.supabase.test", "k", vault)
	staging := NewManager("https://api.test", "https://staging.supabase.test", "k", vault)

	vault.Set(prod.refreshKey, "prod-token")
	if _, ok := staging.storedRefresh(); ok {
		t.Fatalf("staging manager can see prod's refresh token")
	}
	if tok, ok := prod.storedRefresh(); !ok || tok != "prod-token" {
		t.Fatalf("prod manager lost its own token: %q %v", tok, ok)
	}
}
