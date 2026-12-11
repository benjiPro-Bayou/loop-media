// Package realtime tells signed-in apps about new notifications and
// messages while they are open, over Server-Sent Events (ADR 0032).
//
// Frames are hints, not data: they carry IDs only, and the app re-reads
// the item through the REST API, which keeps every authorization check in
// one place. A frame that is lost (app closed, reconnect) costs nothing,
// because the app re-reads its inbox each time a stream starts.
//
// Every core-api replica runs a Hub. Modules call Notify; the NATS
// notifier publishes the frame on core NATS subject "rt.user.<id>", every
// replica receives it, and the replica holding that user's streams writes
// it to them. No delivery state is kept anywhere.
package realtime

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/google/uuid"
	"github.com/nats-io/nats.go"
)

// Frame types.
const (
	TypeReady        = "ready"        // the stream is open: re-read the inbox now
	TypeNotification = "notification" // a new item in the caller's activity
	TypeMessage      = "message"      // a new direct message in one of the caller's conversations
)

// Frame is one event on the stream.
type Frame struct {
	Type string `json:"type"`
	// Data holds IDs only (never message text or other personal data).
	Data map[string]string `json:"data,omitempty"`
}

// Notifier sends a frame to every open stream of one user. It never fails
// the caller: realtime delivery is best effort.
type Notifier interface {
	Notify(ctx context.Context, userID uuid.UUID, f Frame)
}

// Nop is a Notifier that sends nothing (tests, tools).
type Nop struct{}

// Notify implements Notifier.
func (Nop) Notify(context.Context, uuid.UUID, Frame) {}

// SubjectPrefix is the core NATS subject prefix for frames. It is outside
// the LOOP JetStream stream ("loop.>"): frames are never stored.
const SubjectPrefix = "rt.user."

// NATSNotifier publishes frames for every replica's Hub.
type NATSNotifier struct{ Conn *nats.Conn }

// Notify implements Notifier.
func (n NATSNotifier) Notify(_ context.Context, userID uuid.UUID, f Frame) {
	body, err := json.Marshal(f)
	if err != nil {
		return
	}
	if err := n.Conn.Publish(SubjectPrefix+userID.String(), body); err != nil {
		slog.Warn("realtime publish", "err", err)
	}
}

// Limits of one Hub.
const (
	MaxStreamsPerUser = 5                // more open apps than this get 429
	Heartbeat         = 25 * time.Second // below common proxy idle timeouts
	MaxStreamAge      = time.Hour        // streams end at the token's expiry or this, whichever is first
	queueSize         = 32               // frames buffered per stream; a stream that falls behind is closed
)

// ErrTooMany is returned by Open when the user has MaxStreamsPerUser
// streams open on this replica.
var ErrTooMany = errors.New("realtime: too many open streams")

// Hub keeps the streams open on this replica.
type Hub struct {
	mu      sync.Mutex
	streams map[uuid.UUID]map[*stream]struct{}
	// Heartbeat and MaxAge override the defaults (tests).
	Heartbeat time.Duration
	MaxAge    time.Duration
}

type stream struct {
	frames chan Frame
	gone   chan struct{} // closed when the hub drops a stream that fell behind
	once   sync.Once
}

// NewHub returns an empty hub.
func NewHub() *Hub { return &Hub{streams: map[uuid.UUID]map[*stream]struct{}{}} }

// Notify delivers f to this replica's streams of userID. It is the local
// Notifier, used directly when only one replica runs (tests) and by
// Subscribe for frames from NATS.
func (h *Hub) Notify(_ context.Context, userID uuid.UUID, f Frame) {
	h.mu.Lock()
	defer h.mu.Unlock()
	for s := range h.streams[userID] {
		select {
		case s.frames <- f:
		default:
			// The client is not reading: drop the stream; it reconnects and
			// re-reads its inbox.
			s.once.Do(func() { close(s.gone) })
		}
	}
}

// Subscribe feeds this hub with frames published by any replica's
// NATSNotifier, until the subscription is drained with the connection.
func (h *Hub) Subscribe(nc *nats.Conn) (*nats.Subscription, error) {
	return nc.Subscribe(SubjectPrefix+"*", func(m *nats.Msg) {
		id, err := uuid.Parse(strings.TrimPrefix(m.Subject, SubjectPrefix))
		if err != nil {
			return
		}
		var f Frame
		if err := json.Unmarshal(m.Data, &f); err != nil || f.Type == "" {
			return
		}
		h.Notify(context.Background(), id, f)
	})
}

// Open counts the number of streams for a user.
func (h *Hub) open(userID uuid.UUID) (*stream, error) {
	h.mu.Lock()
	defer h.mu.Unlock()
	set := h.streams[userID]
	if len(set) >= MaxStreamsPerUser {
		return nil, ErrTooMany
	}
	if set == nil {
		set = map[*stream]struct{}{}
		h.streams[userID] = set
	}
	s := &stream{frames: make(chan Frame, queueSize), gone: make(chan struct{})}
	set[s] = struct{}{}
	return s, nil
}

func (h *Hub) close(userID uuid.UUID, s *stream) {
	h.mu.Lock()
	defer h.mu.Unlock()
	delete(h.streams[userID], s)
	if len(h.streams[userID]) == 0 {
		delete(h.streams, userID)
	}
}

// Open reserves a stream slot for userID; call Serve with it. It fails
// with ErrTooMany before any response is written, so the caller can still
// answer 429.
func (h *Hub) Open(userID uuid.UUID) (*Conn, error) {
	s, err := h.open(userID)
	if err != nil {
		return nil, err
	}
	return &Conn{hub: h, user: userID, s: s}, nil
}

// Conn is one reserved stream.
type Conn struct {
	hub  *Hub
	user uuid.UUID
	s    *stream
}

// Serve writes the event stream to w until ctx ends, the client falls
// behind, or until (the token's expiry, capped at MaxAge). It always
// releases the stream slot.
func (c *Conn) Serve(ctx context.Context, w http.ResponseWriter, until time.Time) error {
	defer c.hub.close(c.user, c.s)
	beat, maxAge := c.hub.Heartbeat, c.hub.MaxAge
	if beat <= 0 {
		beat = Heartbeat
	}
	if maxAge <= 0 {
		maxAge = MaxStreamAge
	}
	if limit := time.Now().Add(maxAge); until.IsZero() || until.After(limit) {
		until = limit
	}
	rc := http.NewResponseController(w)
	// The server's WriteTimeout is for ordinary requests; this response
	// lives until `until`, with a heartbeat well inside every deadline.
	if err := rc.SetWriteDeadline(time.Time{}); err != nil && !errors.Is(err, http.ErrNotSupported) {
		return err
	}
	h := w.Header()
	h.Set("Content-Type", "text/event-stream")
	h.Set("Cache-Control", "no-store")
	h.Set("X-Accel-Buffering", "no") // NGINX: pass each event on at once
	w.WriteHeader(http.StatusOK)
	// retry: how long EventSource-style clients wait before reconnecting.
	if _, err := fmt.Fprint(w, "retry: 3000\n\n"); err != nil {
		return err
	}
	if err := write(w, rc, Frame{Type: TypeReady}); err != nil {
		return err
	}
	ticker := time.NewTicker(beat)
	defer ticker.Stop()
	end := time.NewTimer(time.Until(until))
	defer end.Stop()
	for {
		select {
		case <-ctx.Done():
			return nil
		case <-end.C:
			return nil // the client reconnects with a fresh token
		case <-c.s.gone:
			return nil
		case <-ticker.C:
			if _, err := fmt.Fprint(w, ": ping\n\n"); err != nil {
				return err
			}
			if err := rc.Flush(); err != nil {
				return err
			}
		case f := <-c.s.frames:
			if err := write(w, rc, f); err != nil {
				return err
			}
		}
	}
}

func write(w http.ResponseWriter, rc *http.ResponseController, f Frame) error {
	body, err := json.Marshal(f.Data)
	if err != nil {
		return err
	}
	if f.Data == nil {
		body = []byte("{}")
	}
	// Type is one of our constants and JSON has no raw newlines, so the
	// frame cannot break the event-stream framing.
	if _, err := fmt.Fprintf(w, "event: %s\ndata: %s\n\n", f.Type, body); err != nil {
		return err
	}
	return rc.Flush()
}
