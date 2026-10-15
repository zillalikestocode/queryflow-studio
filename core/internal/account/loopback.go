package account

import (
	"context"
	"crypto/rand"
	"crypto/subtle"
	"encoding/base64"
	"fmt"
	"net"
	"net/http"
	"net/url"
	"time"

	"github.com/zillalikestocode/queryflow-studio/core/internal/driver"
)

const landing = `<!doctype html>
<meta charset="utf-8">
<title>QueryFlow</title>
<style>
  body { background:#131316; color:#e7e7ea; font:15px/1.6 -apple-system,BlinkMacSystemFont,sans-serif;
         display:flex; align-items:center; justify-content:center; height:100vh; margin:0 }
  div { text-align:center }
  b { display:block; font-size:19px; margin-bottom:6px }
  span { color:#71717c }
</style>
<div><b>%s</b><span>%s</span></div>
`

type result struct {
	code string
	err  error
}

// A listener bound to 127.0.0.1:0 for the seconds a sign-in takes. This is the
// documented exception to "no listening socket": it is loopback-only, accepts
// one request carrying a nonce it generated, and closes. The rule exists to
// stop a long-lived data path being reachable on the LAN, which is what made
// v1's agent a hole.
type listener struct {
	server   *http.Server
	tcp      net.Listener
	nonce    string
	incoming chan result
}

func listen() (*listener, error) {
	tcp, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return nil, driver.Wrap(driver.CodeInternal, err, "could not open a local port for sign-in")
	}

	raw := make([]byte, 24)
	if _, err := rand.Read(raw); err != nil {
		tcp.Close()
		return nil, driver.Wrap(driver.CodeInternal, err, "could not generate a sign-in nonce")
	}

	l := &listener{
		tcp:      tcp,
		nonce:    base64.RawURLEncoding.EncodeToString(raw),
		incoming: make(chan result, 1),
	}

	mux := http.NewServeMux()
	mux.HandleFunc("/callback", l.callback)
	l.server = &http.Server{Handler: mux, ReadHeaderTimeout: 5 * time.Second}

	go l.server.Serve(tcp)
	return l, nil
}

func (l *listener) callback(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()

	// Any local process can reach a loopback port. Without this check another
	// program could deliver its own exchange code and sign this app into an
	// account the user does not own. subtle.ConstantTimeCompare keeps the
	// comparison from leaking the nonce a byte at a time.
	got := q.Get("s")
	if subtle.ConstantTimeCompare([]byte(got), []byte(l.nonce)) != 1 {
		w.WriteHeader(http.StatusForbidden)
		fmt.Fprintf(w, landing, "That didn't come from QueryFlow", "You can close this tab.")
		return
	}

	if denial := q.Get("error"); denial != "" {
		l.finish(result{err: driver.Errf(driver.CodeUnauthenticated, "sign-in was not completed: %s", denial)})
		w.WriteHeader(http.StatusOK)
		fmt.Fprintf(w, landing, "Sign-in was cancelled", "You can close this tab and try again.")
		return
	}

	code := q.Get("code")
	if code == "" {
		l.finish(result{err: driver.Errf(driver.CodeUnauthenticated, "sign-in returned no code")})
		w.WriteHeader(http.StatusBadRequest)
		fmt.Fprintf(w, landing, "Something went wrong", "You can close this tab and try again.")
		return
	}

	l.finish(result{code: code})
	fmt.Fprintf(w, landing, "You're signed in", "You can close this tab and return to QueryFlow.")
}

// The channel is buffered and only ever read once, so a duplicate callback
// cannot block a handler goroutine forever.
func (l *listener) finish(r result) {
	select {
	case l.incoming <- r:
	default:
	}
}

func (l *listener) redirect() string {
	return (&url.URL{
		Scheme:   "http",
		Host:     l.tcp.Addr().String(),
		Path:     "/callback",
		RawQuery: url.Values{"s": {l.nonce}}.Encode(),
	}).String()
}

func (l *listener) wait(ctx context.Context) (string, error) {
	select {
	case r := <-l.incoming:
		return r.code, r.err
	case <-ctx.Done():
		return "", driver.Wrap(driver.CodeCanceled, ctx.Err(), "sign-in was cancelled")
	}
}

// Shutdown is given its own context because the caller's is usually already
// cancelled by the time this runs — deriving from it would abort the close.
func (l *listener) close() {
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	l.server.Shutdown(ctx)
}
