package rpc

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/zillalikestocode/queryflow-studio/core/internal/driver"
)

type harness struct {
	t      *testing.T
	server *Server
	in     *io.PipeWriter
	out    *bufio.Reader
	done   chan error
	cancel context.CancelFunc
}

func newHarness(t *testing.T) *harness {
	t.Helper()

	inReader, inWriter := io.Pipe()
	outReader, outWriter := io.Pipe()

	ctx, cancel := context.WithCancel(context.Background())
	server := NewServer()
	done := make(chan error, 1)

	go func() {
		done <- server.Serve(ctx, inReader, outWriter)
		_ = outWriter.Close()
	}()

	h := &harness{
		t:      t,
		server: server,
		in:     inWriter,
		out:    bufio.NewReader(outReader),
		done:   done,
		cancel: cancel,
	}

	t.Cleanup(func() {
		cancel()
		_ = inWriter.Close()
	})

	return h
}

func (h *harness) send(raw string) {
	h.t.Helper()
	if _, err := io.WriteString(h.in, raw+"\n"); err != nil {
		h.t.Fatalf("write request: %v", err)
	}
}

func (h *harness) receive() Response {
	h.t.Helper()

	line, err := h.out.ReadBytes('\n')
	if err != nil {
		h.t.Fatalf("read response: %v", err)
	}

	var resp Response
	if err := json.Unmarshal(line, &resp); err != nil {
		h.t.Fatalf("decode response %q: %v", line, err)
	}
	return resp
}

func TestRoundTrip(t *testing.T) {
	h := newHarness(t)
	h.server.Register("echo", func(_ context.Context, params json.RawMessage) (any, error) {
		return map[string]any{"got": string(params)}, nil
	})

	h.send(`{"id":"1","method":"echo","params":{"a":1}}`)

	got := h.receive()
	if got.ID != "1" {
		t.Fatalf("want id 1, got %q", got.ID)
	}
	if got.Error != nil {
		t.Fatalf("unexpected error: %+v", got.Error)
	}
}

func TestUnknownMethod(t *testing.T) {
	h := newHarness(t)

	h.send(`{"id":"1","method":"nope"}`)

	got := h.receive()
	if got.Error == nil || got.Error.Code != driver.CodeInvalidRequest {
		t.Fatalf("want %s, got %+v", driver.CodeInvalidRequest, got.Error)
	}
}

func TestMalformedRequestDoesNotStopTheLoop(t *testing.T) {
	h := newHarness(t)
	h.server.Register("ping", func(context.Context, json.RawMessage) (any, error) {
		return "pong", nil
	})

	h.send(`{"id":"1", this is not json`)
	h.send(`{"id":"2","method":"ping"}`)

	got := h.receive()
	if got.ID != "2" {
		t.Fatalf("want the loop to survive and answer id 2, got %q", got.ID)
	}
}

func TestHandlerErrorCarriesCodeAndDetails(t *testing.T) {
	h := newHarness(t)
	h.server.Register("boom", func(context.Context, json.RawMessage) (any, error) {
		err := driver.Errf(driver.CodeUnknownTable, "no such table")
		err.Details = map[string]any{"table": "users"}
		return nil, err
	})

	h.send(`{"id":"1","method":"boom"}`)

	got := h.receive()
	if got.Error == nil {
		t.Fatal("want an error")
	}
	if got.Error.Code != driver.CodeUnknownTable {
		t.Errorf("want %s, got %s", driver.CodeUnknownTable, got.Error.Code)
	}
	if got.Error.Message != "no such table" {
		t.Errorf("want the bare message, got %q", got.Error.Message)
	}
	if got.Error.Details["table"] != "users" {
		t.Errorf("want details preserved, got %v", got.Error.Details)
	}
}

func TestPanicIsRecovered(t *testing.T) {
	h := newHarness(t)
	h.server.Register("panic", func(context.Context, json.RawMessage) (any, error) {
		panic("deliberate")
	})
	h.server.Register("ping", func(context.Context, json.RawMessage) (any, error) {
		return "pong", nil
	})

	h.send(`{"id":"1","method":"panic"}`)

	got := h.receive()
	if got.Error == nil || got.Error.Code != driver.CodeInternal {
		t.Fatalf("want %s, got %+v", driver.CodeInternal, got.Error)
	}

	h.send(`{"id":"2","method":"ping"}`)
	if next := h.receive(); next.ID != "2" {
		t.Fatalf("server must keep serving after a panic, got %q", next.ID)
	}
}

func TestCancel(t *testing.T) {
	h := newHarness(t)

	started := make(chan struct{})
	h.server.Register("block", func(ctx context.Context, _ json.RawMessage) (any, error) {
		close(started)
		<-ctx.Done()
		return nil, driver.Errf(driver.CodeCanceled, "canceled")
	})

	h.send(`{"id":"slow","method":"block"}`)
	<-started

	h.send(`{"id":"c1","method":"cancel","params":{"requestId":"slow"}}`)

	seen := map[string]Response{}
	for range 2 {
		resp := h.receive()
		seen[resp.ID] = resp
	}

	slow, ok := seen["slow"]
	if !ok {
		t.Fatal("no response for the cancelled request")
	}
	if slow.Error == nil || slow.Error.Code != driver.CodeCanceled {
		t.Fatalf("want %s, got %+v", driver.CodeCanceled, slow.Error)
	}

	cancelResp, ok := seen["c1"]
	if !ok {
		t.Fatal("no response for the cancel request")
	}
	result, _ := cancelResp.Result.(map[string]any)
	if result["canceled"] != true {
		t.Fatalf("want canceled true, got %v", cancelResp.Result)
	}
}

func TestCancelUnknownRequest(t *testing.T) {
	h := newHarness(t)

	h.send(`{"id":"1","method":"cancel","params":{"requestId":"ghost"}}`)

	got := h.receive()
	result, _ := got.Result.(map[string]any)
	if result["canceled"] != false {
		t.Fatalf("want canceled false for an unknown request, got %v", got.Result)
	}
}

func TestConcurrentRequestsDoNotInterleave(t *testing.T) {
	h := newHarness(t)

	var release sync.WaitGroup
	release.Add(1)

	h.server.Register("slow", func(_ context.Context, params json.RawMessage) (any, error) {
		release.Wait()
		return map[string]any{"padding": strings.Repeat("x", 4096), "params": string(params)}, nil
	})

	const requests = 50
	for i := range requests {
		h.send(fmt.Sprintf(`{"id":"%d","method":"slow","params":{"n":%d}}`, i, i))
	}

	release.Done()

	seen := map[string]bool{}
	for range requests {
		resp := h.receive()
		if resp.Error != nil {
			t.Fatalf("unexpected error for %q: %+v", resp.ID, resp.Error)
		}
		if seen[resp.ID] {
			t.Fatalf("duplicate response for id %q", resp.ID)
		}
		seen[resp.ID] = true
	}

	if len(seen) != requests {
		t.Fatalf("want %d distinct responses, got %d", requests, len(seen))
	}
}

func TestOutOfOrderCompletion(t *testing.T) {
	h := newHarness(t)

	h.server.Register("slow", func(context.Context, json.RawMessage) (any, error) {
		time.Sleep(200 * time.Millisecond)
		return "slow", nil
	})
	h.server.Register("fast", func(context.Context, json.RawMessage) (any, error) {
		return "fast", nil
	})

	h.send(`{"id":"slow","method":"slow"}`)
	h.send(`{"id":"fast","method":"fast"}`)

	if first := h.receive(); first.ID != "fast" {
		t.Fatalf("want the fast request to answer first, got %q", first.ID)
	}
	if second := h.receive(); second.ID != "slow" {
		t.Fatalf("want the slow request second, got %q", second.ID)
	}
}

func TestEOFEndsServeCleanly(t *testing.T) {
	h := newHarness(t)

	if err := h.in.Close(); err != nil {
		t.Fatalf("close stdin: %v", err)
	}

	select {
	case err := <-h.done:
		if err != nil {
			t.Fatalf("want a clean return on EOF, got %v", err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("Serve did not return after EOF")
	}
}

func TestRequestWithoutIDIsIgnored(t *testing.T) {
	h := newHarness(t)
	h.server.Register("ping", func(context.Context, json.RawMessage) (any, error) {
		return "pong", nil
	})

	h.send(`{"method":"ping"}`)
	h.send(`{"id":"2","method":"ping"}`)

	if got := h.receive(); got.ID != "2" {
		t.Fatalf("want only the identified request answered, got %q", got.ID)
	}
}
