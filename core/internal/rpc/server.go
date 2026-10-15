package rpc

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"log"
	"runtime/debug"
	"sort"
	"sync"

	"github.com/zillalikestocode/queryflow-studio/core/internal/driver"
)

type Handler func(ctx context.Context, params json.RawMessage) (any, error)

type Server struct {
	handlers map[string]Handler

	inflightMu sync.Mutex
	inflight   map[string]context.CancelFunc
}

func NewServer() *Server {
	s := &Server{
		handlers: make(map[string]Handler),
		inflight: make(map[string]context.CancelFunc),
	}
	s.Register("cancel", s.handleCancel)
	return s
}

func (s *Server) Register(method string, h Handler) {
	s.handlers[method] = h
}

func (s *Server) methods() []string {
	names := make([]string, 0, len(s.handlers))
	for name := range s.handlers {
		names = append(names, name)
	}
	sort.Strings(names)
	return names
}

func (s *Server) Serve(ctx context.Context, in io.Reader, out io.Writer) error {
	reader := bufio.NewReader(in)
	writer := newResponseWriter(out)

	var wg sync.WaitGroup
	defer wg.Wait()
	defer s.cancelAll()

	for {
		line, err := reader.ReadBytes('\n')

		if len(bytes.TrimSpace(line)) > 0 {
			s.dispatch(ctx, &wg, writer, line)
		}

		if err != nil {
			if errors.Is(err, io.EOF) {
				return nil
			}
			return err
		}
	}
}

func (s *Server) dispatch(ctx context.Context, wg *sync.WaitGroup, writer *responseWriter, line []byte) {
	var req Request
	if err := json.Unmarshal(line, &req); err != nil {
		log.Printf("rpc: discarding malformed request: %v", err)
		return
	}
	if req.ID == "" {
		log.Printf("rpc: discarding request with no id (method %q)", req.Method)
		return
	}

	wg.Add(1)
	go func() {
		defer wg.Done()
		s.handle(ctx, writer, req)
	}()
}

func (s *Server) handle(parent context.Context, writer *responseWriter, req Request) {
	defer func() {
		if recovered := recover(); recovered != nil {
			log.Printf("rpc: panic in method %q: %v\n%s", req.Method, recovered, debug.Stack())
			writer.write(Response{
				ID: req.ID,
				Error: &ErrorBody{
					Code:    driver.CodeInternal,
					Message: "the request failed unexpectedly",
				},
			})
		}
	}()

	handler, ok := s.handlers[req.Method]
	if !ok {
		unknown := driver.Errf(driver.CodeInvalidRequest, "unknown method %q", req.Method)
		// Listing what this build does serve turns "unknown method" from a
		// mystery into a diagnosis: during development the usual cause is a
		// frontend calling a method the running engine was built before.
		unknown.Details = map[string]any{"knownMethods": s.methods()}
		writer.write(errorResponse(req.ID, unknown))
		return
	}

	ctx, cancel := context.WithCancel(parent)
	defer cancel()

	s.track(req.ID, cancel)
	defer s.forget(req.ID)

	result, err := handler(ctx, req.Params)
	if err != nil {
		writer.write(errorResponse(req.ID, err))
		return
	}

	writer.write(Response{ID: req.ID, Result: result})
}

func (s *Server) track(id string, cancel context.CancelFunc) {
	s.inflightMu.Lock()
	s.inflight[id] = cancel
	s.inflightMu.Unlock()
}

func (s *Server) forget(id string) {
	s.inflightMu.Lock()
	delete(s.inflight, id)
	s.inflightMu.Unlock()
}

func (s *Server) Cancel(id string) bool {
	s.inflightMu.Lock()
	cancel, ok := s.inflight[id]
	s.inflightMu.Unlock()

	if ok {
		cancel()
	}
	return ok
}

func (s *Server) cancelAll() {
	s.inflightMu.Lock()
	pending := make([]context.CancelFunc, 0, len(s.inflight))
	for _, cancel := range s.inflight {
		pending = append(pending, cancel)
	}
	s.inflightMu.Unlock()

	for _, cancel := range pending {
		cancel()
	}
}

func (s *Server) handleCancel(_ context.Context, params json.RawMessage) (any, error) {
	var target struct {
		RequestID string `json:"requestId"`
	}
	if err := json.Unmarshal(params, &target); err != nil {
		return nil, driver.Wrap(driver.CodeInvalidRequest, err, "invalid params for cancel")
	}
	if target.RequestID == "" {
		return nil, driver.Errf(driver.CodeInvalidRequest, "requestId is required")
	}

	return map[string]any{"canceled": s.Cancel(target.RequestID)}, nil
}

type responseWriter struct {
	mu  sync.Mutex
	enc *json.Encoder
}

func newResponseWriter(out io.Writer) *responseWriter {
	return &responseWriter{enc: json.NewEncoder(out)}
}

func (w *responseWriter) write(resp Response) {
	w.mu.Lock()
	defer w.mu.Unlock()

	if err := w.enc.Encode(resp); err != nil {
		log.Printf("rpc: could not write response for %q: %v", resp.ID, err)
	}
}

func errorResponse(id string, err error) Response {
	body := &ErrorBody{
		Code:    driver.CodeOf(err),
		Message: err.Error(),
	}

	var typed *driver.Error
	if errors.As(err, &typed) {
		body.Message = typed.Message
		body.Details = typed.Details
	}

	return Response{ID: id, Error: body}
}
