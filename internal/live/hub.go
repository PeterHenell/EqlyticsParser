package live

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"sync"
	"time"
)

// Hub serves snapshots as Server-Sent Events: one full snapshot on connect,
// then one per Interval. Snapshots are encoded once per tick and shared by
// all clients; a slow client skips ticks instead of blocking others.
type Hub struct {
	Interval time.Duration
	snap     func() any

	mu      sync.Mutex
	clients map[chan []byte]struct{}
}

// NewHub publishes whatever snap returns (usually a Snapshot with status).
func NewHub(snap func() any) *Hub {
	return &Hub{Interval: time.Second, snap: snap, clients: map[chan []byte]struct{}{}}
}

// Run ticks until ctx is done.
func (h *Hub) Run(ctx context.Context) {
	t := time.NewTicker(h.Interval)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			h.mu.Lock()
			n := len(h.clients)
			h.mu.Unlock()
			if n == 0 {
				continue
			}
			msg, err := h.encode()
			if err != nil {
				continue
			}
			h.mu.Lock()
			for c := range h.clients {
				select {
				case c <- msg:
				default: // client still busy with the previous one
				}
			}
			h.mu.Unlock()
		}
	}
}

func (h *Hub) encode() ([]byte, error) {
	b, err := json.Marshal(h.snap())
	if err != nil {
		return nil, err
	}
	return []byte(fmt.Sprintf("event: snapshot\ndata: %s\n\n", b)), nil
}

// Clients returns the number of connected browsers.
func (h *Hub) Clients() int {
	h.mu.Lock()
	defer h.mu.Unlock()
	return len(h.clients)
}

// ServeHTTP streams snapshots until the client goes away.
func (h *Hub) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	fl, ok := w.(http.Flusher)
	if !ok {
		http.Error(w, "streaming unsupported", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("Connection", "keep-alive")

	c := make(chan []byte, 1)
	h.mu.Lock()
	h.clients[c] = struct{}{}
	h.mu.Unlock()
	defer func() {
		h.mu.Lock()
		delete(h.clients, c)
		h.mu.Unlock()
	}()

	fmt.Fprint(w, "retry: 2000\n\n")
	if msg, err := h.encode(); err == nil {
		w.Write(msg)
	}
	fl.Flush()
	keepAlive := time.NewTicker(15 * time.Second)
	defer keepAlive.Stop()
	for {
		select {
		case <-r.Context().Done():
			return
		case msg := <-c:
			if _, err := w.Write(msg); err != nil {
				return
			}
			fl.Flush()
		case <-keepAlive.C:
			if _, err := fmt.Fprint(w, ": ping\n\n"); err != nil {
				return
			}
			fl.Flush()
		}
	}
}
