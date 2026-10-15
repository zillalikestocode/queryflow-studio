package account

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/zillalikestocode/queryflow-studio/core/internal/driver"
)

// cloud is our own API — entitlements, quota, and AI. Its shapes mirror the
// cloud module's responses by hand: core must never import cloud, so this is
// the deliberate cost of the two modules staying independent.
type cloud struct {
	base string
	http *http.Client
}

func newCloud(base string) *cloud {
	return &cloud{
		base: strings.TrimRight(base, "/"),
		http: &http.Client{Timeout: 20 * time.Second},
	}
}

func (c *cloud) get(ctx context.Context, path, bearer string, into any) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.base+path, nil)
	if err != nil {
		return driver.Wrap(driver.CodeInternal, err, "build request")
	}
	if bearer != "" {
		req.Header.Set("Authorization", "Bearer "+bearer)
	}

	return c.do(req, into)
}

func (c *cloud) do(req *http.Request, into any) error {
	resp, err := c.http.Do(req)
	if err != nil {
		// A context error has to be checked first: a cancelled request also
		// surfaces as a transport failure, and reporting that as "unreachable"
		// would send the user chasing their network.
		if ctxErr := req.Context().Err(); ctxErr != nil {
			return driver.Wrap(driver.CodeCanceled, ctxErr, "the request was cancelled")
		}
		return driver.Wrap(driver.CodeUpstream, err, "could not reach the QueryFlow service")
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		return driver.Wrap(driver.CodeUpstream, err, "could not read the response")
	}

	if resp.StatusCode >= 400 {
		return decodeCloudError(resp.StatusCode, body)
	}
	if into == nil {
		return nil
	}

	if err := json.Unmarshal(body, into); err != nil {
		return driver.Wrap(driver.CodeUpstream, err, "the service returned something unexpected")
	}
	return nil
}

// The cloud's codes are carried through unchanged rather than remapped, so the
// frontend keeps interpreting `code` in exactly one place.
func decodeCloudError(status int, body []byte) error {
	var envelope struct {
		Error struct {
			Code    string         `json:"code"`
			Message string         `json:"message"`
			Details map[string]any `json:"details,omitempty"`
		} `json:"error"`
	}

	if err := json.Unmarshal(body, &envelope); err != nil || envelope.Error.Code == "" {
		return &driver.Error{
			Code:    driver.CodeUpstream,
			Message: "the QueryFlow service returned an error",
			Details: map[string]any{"status": status},
		}
	}

	return &driver.Error{
		Code:    envelope.Error.Code,
		Message: envelope.Error.Message,
		Details: envelope.Error.Details,
	}
}

type meResponse struct {
	UserID      string      `json:"userId"`
	Email       string      `json:"email"`
	Entitlement Entitlement `json:"entitlement"`
	Remaining   int         `json:"remaining"`
	Features    []string    `json:"features"`
}

func (c *cloud) me(ctx context.Context, bearer string) (meResponse, error) {
	var out meResponse
	err := c.get(ctx, "/v1/me", bearer, &out)
	return out, err
}

type User struct {
	ID          string `json:"id"`
	Email       string `json:"email"`
	DisplayName string `json:"displayName,omitempty"`
	AvatarURL   string `json:"avatarUrl,omitempty"`
}

type Entitlement struct {
	PlanID      string `json:"planId"`
	Tier        string `json:"tier"`
	Status      string `json:"status"`
	PromptCount int    `json:"promptCount"`
	PromptLimit int    `json:"promptLimit"`
	// Set when access has a known end (cancelled, or an NGN prepaid period).
	ExpiresAt *time.Time `json:"expiresAt,omitempty"`
}

type AIResult struct {
	Feature   string          `json:"feature"`
	Model     string          `json:"model"`
	Data      json.RawMessage `json:"data"`
	Remaining int             `json:"remaining"`
	TookMS    int64           `json:"tookMs"`
}

func (c *cloud) runAI(ctx context.Context, bearer, feature string, input any) (AIResult, error) {
	payload, err := json.Marshal(input)
	if err != nil {
		return AIResult{}, driver.Wrap(driver.CodeInternal, err, "encode request")
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodPost,
		c.base+"/v1/ai/"+url.PathEscape(feature), bytes.NewReader(payload))
	if err != nil {
		return AIResult{}, driver.Wrap(driver.CodeInternal, err, "build request")
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+bearer)

	var out AIResult
	if err := c.do(req, &out); err != nil {
		return AIResult{}, err
	}
	return out, nil
}

// idp talks to Supabase Auth's own REST API directly — GoTrue, addressed by
// its OpenAPI spec (github.com/supabase/auth). cloud is out of this loop
// entirely: sign-in, refresh, and sign-out never touch our own service, only
// verifying the session it's handed does. anonKey is Supabase's public API
// key — safe to embed, the same way any web or mobile client embeds it;
// Supabase's own security boundary is the JWT's signature and claims, not
// secrecy of this key.
type idp struct {
	url     string
	anonKey string
	http    *http.Client
}

func newIDP(baseURL, anonKey string) *idp {
	return &idp{
		url:     strings.TrimRight(baseURL, "/"),
		anonKey: anonKey,
		http:    &http.Client{Timeout: 20 * time.Second},
	}
}

// authorizeURL is opened in the system browser, never fetched by us — GoTrue
// redirects the browser through the external provider and back to
// redirectTo, appending `?code=<auth_code>` (or `?error=...`) alongside
// whatever query redirectTo already carries, which is what lets the loopback
// nonce in redirectTo survive the round trip.
func (i *idp) authorizeURL(provider, redirectTo, scopes, codeChallenge string) string {
	q := url.Values{
		"provider":              {provider},
		"redirect_to":           {redirectTo},
		"scopes":                {scopes},
		"code_challenge":        {codeChallenge},
		"code_challenge_method": {"s256"},
	}
	return i.url + "/auth/v1/authorize?" + q.Encode()
}

type session struct {
	AccessToken  string `json:"access_token"`
	RefreshToken string `json:"refresh_token"`
	TokenType    string `json:"token_type"`
	ExpiresIn    int    `json:"expires_in"`
	ExpiresAt    int64  `json:"expires_at"` // unix seconds, not RFC3339
	User         struct {
		ID    string `json:"id"`
		Email string `json:"email"`
	} `json:"user"`
}

func (i *idp) exchangePKCE(ctx context.Context, authCode, verifier string) (session, error) {
	var out session
	err := i.post(ctx, "/auth/v1/token?grant_type=pkce",
		map[string]string{"auth_code": authCode, "code_verifier": verifier}, &out)
	return out, err
}

func (i *idp) refresh(ctx context.Context, token string) (session, error) {
	var out session
	err := i.post(ctx, "/auth/v1/token?grant_type=refresh_token",
		map[string]string{"refresh_token": token}, &out)
	return out, err
}

// requestOTP asks Supabase to email a one-time code. create_user:true means
// the first sign-in with a given address is also the sign-up — there is no
// separate account-creation step under Supabase, matching how the OAuth path
// already works (a new provider identity just becomes a new user on first use).
func (i *idp) requestOTP(ctx context.Context, email string) error {
	return i.post(ctx, "/auth/v1/otp", map[string]any{"email": email, "create_user": true}, nil)
}

func (i *idp) verifyOTP(ctx context.Context, email, code string) (session, error) {
	var out session
	err := i.post(ctx, "/auth/v1/verify",
		map[string]string{"type": "email", "email": email, "token": code}, &out)
	return out, err
}

// logout takes the access token, not the refresh token — Supabase's /logout
// is bearer-authenticated, the opposite of every other call here. scope=local
// ends only this session, not every device signed into the account.
func (i *idp) logout(ctx context.Context, accessToken string) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, i.url+"/auth/v1/logout?scope=local", nil)
	if err != nil {
		return driver.Wrap(driver.CodeInternal, err, "build request")
	}
	req.Header.Set("apikey", i.anonKey)
	req.Header.Set("Authorization", "Bearer "+accessToken)

	return i.do(req, nil)
}

func (i *idp) post(ctx context.Context, path string, body, into any) error {
	payload, err := json.Marshal(body)
	if err != nil {
		return driver.Wrap(driver.CodeInternal, err, "encode request")
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, i.url+path, bytes.NewReader(payload))
	if err != nil {
		return driver.Wrap(driver.CodeInternal, err, "build request")
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("apikey", i.anonKey)

	return i.do(req, into)
}

func (i *idp) do(req *http.Request, into any) error {
	resp, err := i.http.Do(req)
	if err != nil {
		if ctxErr := req.Context().Err(); ctxErr != nil {
			return driver.Wrap(driver.CodeCanceled, ctxErr, "the request was cancelled")
		}
		return driver.Wrap(driver.CodeUpstream, err, "could not reach the sign-in service")
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		return driver.Wrap(driver.CodeUpstream, err, "could not read the sign-in service's response")
	}

	if resp.StatusCode >= 400 {
		return decodeIDPError(resp.StatusCode, body)
	}
	if into == nil {
		return nil
	}

	if err := json.Unmarshal(body, into); err != nil {
		return driver.Wrap(driver.CodeUpstream, err, "the sign-in service returned something unexpected")
	}
	return nil
}

// GoTrue's own docs warn its error shape is inconsistent across endpoints and
// that 400 and 422 are used interchangeably for the same underlying problem,
// so this classifies by status rather than trying to match a specific
// error/error_code string. Every remaining 4xx here means "this credential —
// an auth code, a refresh token, an OTP — was rejected", which is exactly
// what Token() needs to decide the keychain entry is dead and clear it.
//
// A 5xx maps to CodeUpstream deliberately, unlike the cloud client's
// decodeCloudError (which only does that for an unparseable body, and passes
// a well-formed 5xx through as its own code). The difference is on purpose:
// our own cloud being broken is something worth surfacing distinctly so it
// gets noticed and fixed; Supabase being broken is not ours to fix either
// way, and to the person staring at the app "Supabase is down" and "my wifi
// is down" both mean the same thing — keep using the local features and try
// again later — which is exactly what CodeUpstream triggers in Status().
func decodeIDPError(status int, body []byte) error {
	var envelope struct {
		Error            string `json:"error"`
		ErrorDescription string `json:"error_description"`
		ErrorCode        string `json:"error_code"`
		Msg              string `json:"msg"`
	}

	if err := json.Unmarshal(body, &envelope); err != nil {
		return &driver.Error{
			Code:    driver.CodeUpstream,
			Message: "the sign-in service returned something unexpected",
			Details: map[string]any{"status": status},
		}
	}

	message := envelope.ErrorDescription
	if message == "" {
		message = envelope.Msg
	}
	if message == "" {
		message = "the sign-in service rejected the request"
	}

	detail := envelope.ErrorCode
	if detail == "" {
		detail = envelope.Error
	}

	code := driver.CodeUnauthenticated
	switch {
	case status == http.StatusTooManyRequests:
		code = "rate_limited"
	case status >= 500:
		code = driver.CodeUpstream
	}

	return &driver.Error{
		Code:    code,
		Message: message,
		Details: map[string]any{"status": status, "supabaseError": detail},
	}
}
