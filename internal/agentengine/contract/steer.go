package contract

import (
	"context"
	"sort"
	"strings"
	"sync"
)

// SteerBuffer collects text the user sends while a turn is already running.
// Runtimes pull the buffered text through TurnInputUpdates and acknowledge the
// highest sequence they accepted. A runtime that cannot accept input mid-turn
// never acknowledges, which lets the caller deliver the text as a follow-up
// turn instead of losing it.
type SteerBuffer struct {
	mu    sync.Mutex
	seq   uint64
	acked uint64
	items map[uint64]string
	ready chan struct{}
}

// NewSteerBuffer returns a buffer suitable for one running turn.
func NewSteerBuffer() *SteerBuffer {
	return &SteerBuffer{items: make(map[uint64]string), ready: make(chan struct{}, 1)}
}

// Push records text and returns the sequence assigned to it. Empty text is
// ignored and reports the current head sequence.
func (b *SteerBuffer) Push(text string) uint64 {
	if b == nil {
		return 0
	}
	text = strings.TrimSpace(text)
	b.mu.Lock()
	if text == "" {
		seq := b.seq
		b.mu.Unlock()
		return seq
	}
	b.seq++
	seq := b.seq
	b.items[seq] = text
	b.mu.Unlock()
	select {
	case b.ready <- struct{}{}:
	default:
	}
	return seq
}

// Updates exposes the buffer to a runtime through the turn context.
func (b *SteerBuffer) Updates() TurnInputUpdates {
	if b == nil {
		return TurnInputUpdates{}
	}
	return TurnInputUpdates{Ready: b.ready, Latest: b.Latest, Ack: b.ack}
}

// Latest returns the text buffered after the supplied sequence.
func (b *SteerBuffer) Latest(after uint64) (uint64, string) {
	if b == nil {
		return after, ""
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	var seqs []uint64
	for seq := range b.items {
		if seq > after {
			seqs = append(seqs, seq)
		}
	}
	if len(seqs) == 0 {
		return after, ""
	}
	sort.Slice(seqs, func(i, j int) bool { return seqs[i] < seqs[j] })
	texts := make([]string, 0, len(seqs))
	for _, seq := range seqs {
		texts = append(texts, b.items[seq])
	}
	return seqs[len(seqs)-1], strings.Join(texts, "\n\n")
}

func (b *SteerBuffer) ack(through uint64) {
	if b == nil {
		return
	}
	b.mu.Lock()
	if through > b.acked {
		b.acked = through
	}
	b.mu.Unlock()
}

// Acked reports the highest sequence a runtime confirmed it delivered.
func (b *SteerBuffer) Acked() uint64 {
	if b == nil {
		return 0
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.acked
}

type steerBufferKey struct{}

// WithSteerBuffer attaches a buffer that the turn's caller wants delivered to
// the running runtime as mid-turn input.
func WithSteerBuffer(ctx context.Context, buffer *SteerBuffer) context.Context {
	if buffer == nil {
		return ctx
	}
	return context.WithValue(ctx, steerBufferKey{}, buffer)
}

// SteerBufferFromContext returns the attached buffer, if any.
func SteerBufferFromContext(ctx context.Context) *SteerBuffer {
	buffer, _ := ctx.Value(steerBufferKey{}).(*SteerBuffer)
	return buffer
}
