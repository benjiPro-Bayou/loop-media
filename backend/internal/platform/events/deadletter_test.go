package events

import (
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/nats-io/nats.go"
	"github.com/nats-io/nats.go/jetstream"
)

func TestParseDelivery(t *testing.T) {
	id := uuid.New()
	normal := nats.Header{}
	normal.Set(jetstream.MsgIDHeader, id.String())
	replay := nats.Header{}
	replay.Set(jetstream.MsgIDHeader, uuid.NewString())
	replay.Set(EventIDHeader, id.String())

	if s, got, ok := parseDelivery("loop.user.followed", normal, "loop.replay.notifications."); !ok || s != "user.followed" || got != id {
		t.Fatalf("normal event: %q %v %v", s, got, ok)
	}
	// A replay carries the original event ID, not its own message ID.
	if s, got, ok := parseDelivery("loop.replay.notifications.user.followed", replay, "loop.replay.notifications."); !ok || s != "user.followed" || got != id {
		t.Fatalf("replay: %q %v %v", s, got, ok)
	}
	for _, c := range []struct {
		subject string
		h       nats.Header
	}{
		{"loop.user.followed", nats.Header{}},               // no ID
		{"other.user.followed", normal},                     // outside the stream
		{"loop.replay.notifications.", replay},              // no subject
		{"loop.replay.notifications.user.followed", normal}, // replay without Loop-Event-Id
	} {
		if _, _, ok := parseDelivery(c.subject, c.h, "loop.replay.notifications."); ok {
			t.Errorf("%s accepted", c.subject)
		}
	}
}

func TestClipError(t *testing.T) {
	long := strings.Repeat("é", maxErrorBytes)
	got := clipError(long)
	if len(got) > maxErrorBytes || !strings.HasPrefix(long, got) {
		t.Fatalf("clipped to %d bytes", len(got))
	}
	if clipError("short") != "short" {
		t.Fatal("short error changed")
	}
}
