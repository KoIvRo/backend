package handler

import (
	"encoding/json"
	"fmt"
	"net/http"
	"sync"
	"time"
)

type Events struct {
	mu      sync.Mutex
	clients map[chan []byte]struct{}
}

func NewEvents() *Events                { return &Events{clients: make(map[chan []byte]struct{})} }
func (h *Handler) Events() http.Handler { return h.events }

func (e *Events) Publish(kind string, value any) {
	data, err := json.Marshal(value)
	if err != nil {
		return
	}
	message := []byte(fmt.Sprintf("event: %s\ndata: %s\n\n", kind, data))
	e.mu.Lock()
	defer e.mu.Unlock()
	for ch := range e.clients {
		select {
		case ch <- message:
		default:
		}
	}
}

func (e *Events) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("X-Accel-Buffering", "no")
	flusher, ok := w.(http.Flusher)
	if !ok {
		http.Error(w, "stream unavailable", 500)
		return
	}
	ch := make(chan []byte, 16)
	e.mu.Lock()
	e.clients[ch] = struct{}{}
	e.mu.Unlock()
	defer func() { e.mu.Lock(); delete(e.clients, ch); e.mu.Unlock() }()
	fmt.Fprint(w, ": connected\n\n")
	flusher.Flush()
	ticker := time.NewTicker(20 * time.Second)
	defer ticker.Stop()
	for {
		select {
		case msg := <-ch:
			if _, err := w.Write(msg); err != nil {
				return
			}
			flusher.Flush()
		case <-ticker.C:
			if _, err := fmt.Fprint(w, ": keepalive\n\n"); err != nil {
				return
			}
			flusher.Flush()
		case <-r.Context().Done():
			return
		}
	}
}
