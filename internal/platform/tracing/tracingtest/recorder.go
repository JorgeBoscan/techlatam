// Package tracingtest is an in-memory tracing.Tracer for tests: it keeps every span with its parent and attributes,
// so a test can assert the shape of a trace. It filters nothing: it shows what the caller passed.
package tracingtest

import (
	"context"
	"sync"

	"github.com/JorgeBoscan/techlatam/internal/platform/tracing"
)

// Span is one recorded span.
type Span struct {
	Name   string
	Attrs  map[tracing.Key]string
	Parent *Span
	Err    error
	Ended  bool

	mu sync.Mutex
}

// Recorder is a tracing.Tracer that records spans.
type Recorder struct {
	mu    sync.Mutex
	spans []*Span
}

type ctxKey struct{}

// Root is the span at the top of s's parent chain: spans of one trace share it.
func (s *Span) Root() *Span {
	for s.Parent != nil {
		s = s.Parent
	}

	return s
}

// SetAttr implements tracing.Span.
func (s *Span) SetAttr(attrs ...tracing.Attr) {
	s.mu.Lock()
	defer s.mu.Unlock()

	for _, a := range attrs {
		s.Attrs[a.Key] = a.Value
	}
}

// End implements tracing.Span.
func (s *Span) End(err error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	s.Err, s.Ended = err, true
}

// Start implements tracing.Tracer like the exporter: a child of the span in ctx, and nothing without one.
func (r *Recorder) Start(ctx context.Context, name string, attrs ...tracing.Attr) (context.Context, tracing.Span) {
	if _, ok := ctx.Value(ctxKey{}).(*Span); !ok {
		return ctx, tracing.Noop{}
	}

	return r.StartRoot(ctx, name, attrs...)
}

// StartRoot implements tracing.Tracer: it records a span, a child of the one in ctx if there is one. The recorder has
// no budget: every root is granted.
func (r *Recorder) StartRoot(ctx context.Context, name string, attrs ...tracing.Attr) (context.Context, tracing.Span) {
	parent, _ := ctx.Value(ctxKey{}).(*Span)
	s := &Span{Name: name, Attrs: map[tracing.Key]string{}, Parent: parent}
	s.SetAttr(attrs...)

	r.mu.Lock()
	r.spans = append(r.spans, s)
	r.mu.Unlock()

	return context.WithValue(ctx, ctxKey{}, s), s
}

// Spans is every span started so far, in start order.
func (r *Recorder) Spans() []*Span {
	r.mu.Lock()
	defer r.mu.Unlock()

	return append([]*Span(nil), r.spans...)
}

// Named is the spans with this name, in start order.
func (r *Recorder) Named(name string) []*Span {
	var out []*Span

	for _, s := range r.Spans() {
		if s.Name == name {
			out = append(out, s)
		}
	}

	return out
}
