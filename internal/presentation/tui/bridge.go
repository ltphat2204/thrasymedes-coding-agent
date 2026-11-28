package tui

import (
	"context"
	"sync"

	tea "github.com/charmbracelet/bubbletea"

	"thrasymedes/internal/domain/textsafe"
	core "thrasymedes/internal/usecase/session"
)

type progress struct{ event core.TurnEvent }
type deltaBatch struct {
	text      string
	coalesced bool
}

// A bounded, ordered presentation bridge, not an event bus. At most 32 queued
// messages, each transient batch at most 16 KiB. Only adjacent deltas coalesce;
// typed decisions/results and the final Turn return wait for capacity. Lifetime
// is NOT the canceled turn context, so exit can still drain terminal outcomes.
type bridge struct {
	lifetime     context.Context
	mu           sync.Mutex
	queue        []tea.Msg
	ready, space chan struct{}
	omitted      bool
}

func newBridge(lifetime context.Context) bridge {
	return bridge{lifetime: lifetime, ready: make(chan struct{}, 1), space: make(chan struct{}, 1)}
}
func notify(ch chan struct{}) {
	select {
	case ch <- struct{}{}:
	default:
	}
}
func (b *bridge) send(msg tea.Msg) bool {
	for {
		if b.lifetime.Err() != nil {
			return false
		}
		b.mu.Lock()
		if len(b.queue) < 32 {
			b.queue = append(b.queue, msg)
			b.mu.Unlock()
			notify(b.ready)
			return true
		}
		b.mu.Unlock()
		select {
		case <-b.space:
		case <-b.lifetime.Done():
			return false
		}
	}
}
func (b *bridge) observe(e core.TurnEvent) error {
	if e.Type == "model.delta" {
		b.mu.Lock()
		n := len(b.queue)
		if n > 0 {
			if tail, ok := b.queue[n-1].(deltaBatch); ok {
				text, cut := textsafe.CapUTF8(e.Delta, max(0, 16*1024-len(tail.text)))
				tail.text += text
				tail.coalesced = true
				b.omitted = b.omitted || cut
				b.queue[n-1] = tail
				b.mu.Unlock()
				return nil
			}
		}
		if n < 32 {
			text, cut := textsafe.CapUTF8(e.Delta, 16*1024)
			b.queue = append(b.queue, deltaBatch{text, cut})
			b.mu.Unlock()
			notify(b.ready)
			return nil
		}
		b.omitted = true
		b.mu.Unlock()
		return nil
	}
	b.publish(progress{e})
	return nil
}

// publish also flushes any notice not yet attached to transient text. This is
// used for the returned terminal outcome as well as ordinary typed progress.
func (b *bridge) publish(msg tea.Msg) bool {
	b.mu.Lock()
	omitted := b.omitted
	b.omitted = false
	b.mu.Unlock()
	if omitted && !b.send(deltaBatch{coalesced: true}) {
		return false
	}
	return b.send(msg)
}
func (b *bridge) next() tea.Msg {
	for {
		b.mu.Lock()
		if len(b.queue) > 0 {
			msg := b.queue[0]
			b.queue[0] = nil
			b.queue = b.queue[1:]
			b.mu.Unlock()
			notify(b.space)
			return msg
		}
		b.mu.Unlock()
		select {
		case <-b.ready:
		case <-b.lifetime.Done():
			return nil
		}
	}
}
