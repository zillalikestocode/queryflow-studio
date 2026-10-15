package api

import (
	"bytes"
	"context"
	"encoding/json"
	"log"
	"strings"
	"time"

	"github.com/zillalikestocode/queryflow-studio/core/internal/account"
	"github.com/zillalikestocode/queryflow-studio/core/internal/domain"
	"github.com/zillalikestocode/queryflow-studio/core/internal/driver"
	"github.com/zillalikestocode/queryflow-studio/core/internal/history"
	"github.com/zillalikestocode/queryflow-studio/core/internal/profiles"
	"github.com/zillalikestocode/queryflow-studio/core/internal/rpc"
	"github.com/zillalikestocode/queryflow-studio/core/internal/secrets"
	"github.com/zillalikestocode/queryflow-studio/core/internal/session"
)

type API struct {
	sessions *session.Manager
	profiles *profiles.Store
	secrets  secrets.Store
	history  *history.Store
	account  *account.Manager
}

func New(sessions *session.Manager, saved *profiles.Store, vault secrets.Store, past *history.Store, accounts *account.Manager) *API {
	return &API{sessions: sessions, profiles: saved, secrets: vault, history: past, account: accounts}
}

func (a *API) Register(s *rpc.Server) {
	s.Register("ping", a.ping)
	s.Register("connect", a.connect)
	s.Register("disconnect", a.disconnect)
	s.Register("list_connections", a.listConnections)
	s.Register("introspect", a.introspect)
	s.Register("execute", a.execute)
	s.Register("transaction", a.transaction)
	s.Register("fetch_rows", a.fetchRows)
	s.Register("update_row", a.updateRow)
	s.Register("export_csv", a.exportCSV)

	s.Register("list_history", a.listHistory)
	s.Register("delete_history", a.deleteHistory)
	s.Register("clear_history", a.clearHistory)

	s.Register("save_connection", a.saveConnection)
	s.Register("list_saved_connections", a.listSavedConnections)
	s.Register("open_saved_connection", a.openSavedConnection)
	s.Register("rename_saved_connection", a.renameSavedConnection)
	s.Register("forget_saved_connection", a.forgetSavedConnection)

	s.Register("sign_in", a.signIn)
	s.Register("request_sign_in_code", a.requestSignInCode)
	s.Register("verify_sign_in_code", a.verifySignInCode)
	s.Register("sign_out", a.signOut)
	s.Register("account_status", a.accountStatus)
	s.Register("list_plans", a.listPlans)
	s.Register("start_checkout", a.startCheckout)
	s.Register("cancel_subscription", a.cancelSubscription)

	s.Register("ai_preview", a.aiPreview)
	s.Register("ai_run", a.aiRun)
}

func (a *API) introspect(ctx context.Context, params json.RawMessage) (any, error) {
	var p connectionParams
	if err := decodeParams(params, &p); err != nil {
		return nil, err
	}
	if p.ConnectionID == "" {
		return nil, driver.Errf(driver.CodeInvalidRequest, "connectionId is required")
	}

	opened, err := a.sessions.Get(p.ConnectionID)
	if err != nil {
		return nil, err
	}

	schema, err := opened.Conn().Introspect(ctx)
	if err != nil {
		return nil, err
	}

	return schema, nil
}

func (a *API) ping(_ context.Context, _ json.RawMessage) (any, error) {
	return map[string]any{"ok": true}, nil
}

type connectParams struct {
	DSN  string `json:"dsn"`
	Name string `json:"name"`
}

func (a *API) connect(ctx context.Context, params json.RawMessage) (any, error) {
	var p connectParams
	if err := decodeParams(params, &p); err != nil {
		return nil, err
	}
	if p.DSN == "" {
		return nil, driver.Errf(driver.CodeInvalidRequest, "dsn is required")
	}

	opened, err := a.sessions.Open(ctx, session.OpenParams{DSN: p.DSN, Name: p.Name})
	if err != nil {
		return nil, err
	}

	return opened, nil
}

type connectionParams struct {
	ConnectionID string `json:"connectionId"`
}

func (a *API) disconnect(_ context.Context, params json.RawMessage) (any, error) {
	var p connectionParams
	if err := decodeParams(params, &p); err != nil {
		return nil, err
	}
	if p.ConnectionID == "" {
		return nil, driver.Errf(driver.CodeInvalidRequest, "connectionId is required")
	}
	if err := a.sessions.Close(p.ConnectionID); err != nil {
		return nil, err
	}

	return map[string]any{"ok": true}, nil
}

func (a *API) listConnections(_ context.Context, _ json.RawMessage) (any, error) {
	return a.sessions.List(), nil
}

type executeParams struct {
	ConnectionID string `json:"connectionId"`
	SQL          string `json:"sql"`
	Args         []any  `json:"args,omitempty"`
	ReadOnly     bool   `json:"readOnly,omitempty"`
	MaxRows      int    `json:"maxRows,omitempty"`
	// ManualCommit opens a transaction before the statement (if none is
	// open) and leaves it open for the "transaction" method to settle.
	ManualCommit bool `json:"manualCommit,omitempty"`
}

// executeResult carries the session's transaction state alongside every
// result so the frontend learns about pending work without a second call.
type executeResult struct {
	*domain.ResultSet
	TxState driver.TxState `json:"txState"`
}

func (a *API) execute(ctx context.Context, params json.RawMessage) (any, error) {
	var p executeParams
	if err := decodeParams(params, &p); err != nil {
		return nil, err
	}
	if p.ConnectionID == "" {
		return nil, driver.Errf(driver.CodeInvalidRequest, "connectionId is required")
	}

	opened, err := a.sessions.Get(p.ConnectionID)
	if err != nil {
		return nil, err
	}

	if p.ManualCommit && opened.TxState() == driver.TxNone {
		if _, err := opened.Execute(ctx, driver.Statement{SQL: "BEGIN"}); err != nil {
			return nil, err
		}
		// A driver with no pinned connection ran BEGIN on a pooled one that
		// was then released, so nothing is actually open.
		if opened.TxState() == driver.TxNone {
			return nil, driver.Errf(driver.CodeUnsupported, "this database cannot hold a transaction open between queries")
		}
	}

	started := time.Now()

	result, err := opened.Execute(ctx, driver.Statement{
		SQL:      p.SQL,
		Args:     p.Args,
		ReadOnly: p.ReadOnly,
		MaxRows:  p.MaxRows,
	})

	a.remember(ctx, opened, p.SQL, started, result, err)

	if err != nil {
		return nil, err
	}

	return executeResult{ResultSet: result, TxState: opened.TxState()}, nil
}

type transactionParams struct {
	ConnectionID string `json:"connectionId"`
	// Action is "commit", "rollback", or "status".
	Action string `json:"action"`
}

type transactionResult struct {
	TxState driver.TxState `json:"txState"`
}

// transaction settles or inspects the hand-driven transaction on the
// session's pinned connection. Commit and rollback are not recorded in
// history: they are bookkeeping, not queries the user wants to find again.
func (a *API) transaction(ctx context.Context, params json.RawMessage) (any, error) {
	var p transactionParams
	if err := decodeParams(params, &p); err != nil {
		return nil, err
	}
	if p.ConnectionID == "" {
		return nil, driver.Errf(driver.CodeInvalidRequest, "connectionId is required")
	}

	opened, err := a.sessions.Get(p.ConnectionID)
	if err != nil {
		return nil, err
	}

	switch p.Action {
	case "status":
	case "commit", "rollback":
		if opened.TxState() == driver.TxNone {
			break
		}
		// COMMIT of a failed transaction is a rollback on the server side,
		// which is exactly the state the user wants to leave.
		if _, err := opened.Execute(ctx, driver.Statement{SQL: strings.ToUpper(p.Action)}); err != nil {
			return nil, err
		}
	default:
		return nil, driver.Errf(driver.CodeInvalidRequest, "action must be commit, rollback, or status")
	}

	return transactionResult{TxState: opened.TxState()}, nil
}

// remember records what was run, including failures — a query that errored is
// often the one worth finding again. Bookkeeping must never fail the user's
// work, so a history error is logged and swallowed.
func (a *API) remember(ctx context.Context, opened *session.Session, sql string, started time.Time, result *domain.ResultSet, runErr error) {
	if a.history == nil {
		return
	}

	entry := history.Entry{
		Target:       opened.Name,
		SQL:          sql,
		StartedAt:    started,
		DurationMS:   time.Since(started).Milliseconds(),
		RowCount:     -1,
		RowsAffected: -1,
	}

	if result != nil {
		entry.DurationMS = result.DurationMS
		entry.RowCount = len(result.Rows)
		entry.RowsAffected = result.RowsAffected
	}
	if runErr != nil {
		entry.ErrorCode = driver.CodeOf(runErr)
		entry.ErrorMessage = runErr.Error()
	}

	if err := a.history.Record(ctx, entry); err != nil {
		log.Printf("history: %v", err)
	}
}

type fetchRowsParams struct {
	ConnectionID string          `json:"connectionId"`
	Schema       string          `json:"schema"`
	Table        string          `json:"table"`
	Limit        int             `json:"limit,omitempty"`
	Offset       int             `json:"offset,omitempty"`
	SortBy       string          `json:"sortBy,omitempty"`
	Desc         bool            `json:"desc,omitempty"`
	Filter       []domain.Filter `json:"filter,omitempty"`
}

func (a *API) fetchRows(ctx context.Context, params json.RawMessage) (any, error) {
	var p fetchRowsParams
	if err := decodeParams(params, &p); err != nil {
		return nil, err
	}
	if p.ConnectionID == "" || p.Schema == "" || p.Table == "" {
		return nil, driver.Errf(driver.CodeInvalidRequest, "connectionId, schema and table are required")
	}

	opened, err := a.sessions.Get(p.ConnectionID)
	if err != nil {
		return nil, err
	}

	result, err := opened.Conn().FetchRows(ctx,
		domain.TableRef{Schema: p.Schema, Name: p.Table},
		domain.Page{Limit: p.Limit, Offset: p.Offset, SortBy: p.SortBy, Desc: p.Desc, Filter: p.Filter},
	)
	if err != nil {
		return nil, err
	}

	return result, nil
}

type updateRowParams struct {
	ConnectionID string               `json:"connectionId"`
	Schema       string               `json:"schema"`
	Table        string               `json:"table"`
	Key          []domain.ColumnValue `json:"key"`
	Set          map[string]any       `json:"set"`
}

func (a *API) updateRow(ctx context.Context, params json.RawMessage) (any, error) {
	var p updateRowParams
	if err := decodeParams(params, &p); err != nil {
		return nil, err
	}
	if p.ConnectionID == "" || p.Schema == "" || p.Table == "" {
		return nil, driver.Errf(driver.CodeInvalidRequest, "connectionId, schema and table are required")
	}

	opened, err := a.sessions.Get(p.ConnectionID)
	if err != nil {
		return nil, err
	}

	affected, err := opened.Conn().UpdateRow(ctx,
		domain.TableRef{Schema: p.Schema, Name: p.Table}, p.Key, p.Set)
	if err != nil {
		return nil, err
	}

	return map[string]any{"rowsAffected": affected}, nil
}

func decodeParams(raw json.RawMessage, dst any) error {
	if len(raw) == 0 {
		return driver.Errf(driver.CodeInvalidRequest, "params are required")
	}
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.DisallowUnknownFields()
	if err := dec.Decode(dst); err != nil {
		return driver.Wrap(driver.CodeInvalidRequest, err, "invalid params")
	}
	return nil
}
