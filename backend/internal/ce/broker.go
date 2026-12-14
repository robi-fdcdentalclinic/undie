package ce

import (
	"sync"
	"time"
)

// TaskEvent represents a live Compute Engine task status transition pushed over SSE.
type TaskEvent struct {
	TaskID            string    `json:"taskId"`
	ProjectKey        string    `json:"projectKey"`
	BranchName        string    `json:"branchName"`
	Status            string    `json:"status"`
	QualityGateStatus string    `json:"qualityGateStatus,omitempty"`
	ErrorMessage      string    `json:"errorMessage,omitempty"`
	Timestamp         time.Time `json:"timestamp"`
}

// Broker fans out CE task events to active SSE subscribers without blocking workers.
type Broker struct {
	mu   sync.RWMutex
	subs map[chan TaskEvent]struct{}
}

func NewBroker() *Broker {
	return &Broker{
		subs: make(map[chan TaskEvent]struct{}),
	}
}

func (b *Broker) Subscribe() chan TaskEvent {
	ch := make(chan TaskEvent, 32)
	b.mu.Lock()
	b.subs[ch] = struct{}{}
	b.mu.Unlock()
	return ch
}

func (b *Broker) Unsubscribe(ch chan TaskEvent) {
	b.mu.Lock()
	if _, ok := b.subs[ch]; ok {
		delete(b.subs, ch)
		close(ch)
	}
	b.mu.Unlock()
}

func (b *Broker) Publish(ev TaskEvent) {
	if ev.Timestamp.IsZero() {
		ev.Timestamp = time.Now().UTC()
	}
	b.mu.RLock()
	for ch := range b.subs {
		select {
		case ch <- ev:
		default:
		}
	}
	b.mu.RUnlock()
}
