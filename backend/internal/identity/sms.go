package identity

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"strings"
	"sync"
	"time"
)

// SMSSender sends one text message (ADR 0052).
type SMSSender interface {
	Send(ctx context.Context, to, text string) error
}

// AfroMessage sends SMS through AfroMessage (afromessage.com), which
// delivers to Ethio Telecom and Safaricom Ethiopia numbers with a
// registered sender name (decision D3).
type AfroMessage struct {
	Token string
	// IdentifierID is the "from" short code identifier; SenderName the
	// approved sender name. Either may be empty for the account default.
	IdentifierID, SenderName string
	// BaseURL is https://api.afromessage.com/api unless testing.
	BaseURL string
	HTTP    *http.Client
}

// Send implements SMSSender.
func (a AfroMessage) Send(ctx context.Context, to, text string) error {
	base := a.BaseURL
	if base == "" {
		base = "https://api.afromessage.com/api"
	}
	body := map[string]string{"to": to, "message": text}
	if a.IdentifierID != "" {
		body["from"] = a.IdentifierID
	}
	if a.SenderName != "" {
		body["sender"] = a.SenderName
	}
	b, err := json.Marshal(body)
	if err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, strings.TrimRight(base, "/")+"/send", bytes.NewReader(b))
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Bearer "+a.Token)
	req.Header.Set("Content-Type", "application/json")
	c := a.HTTP
	if c == nil {
		c = &http.Client{Timeout: 10 * time.Second}
	}
	res, err := c.Do(req)
	if err != nil {
		return fmt.Errorf("afromessage: %w", err)
	}
	defer res.Body.Close()
	raw, _ := io.ReadAll(io.LimitReader(res.Body, 1<<20))
	var out struct {
		Acknowledge string `json:"acknowledge"`
	}
	_ = json.Unmarshal(raw, &out)
	if res.StatusCode/100 != 2 || out.Acknowledge != "success" {
		return fmt.Errorf("afromessage: HTTP %d: %.200s", res.StatusCode, raw)
	}
	return nil
}

// FakeSMS logs messages instead of sending them (development, CI). Last
// returns the newest message to a number, for tests.
type FakeSMS struct {
	mu   sync.Mutex
	last map[string]string
}

// Send implements SMSSender.
func (f *FakeSMS) Send(ctx context.Context, to, text string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.last == nil {
		f.last = map[string]string{}
	}
	f.last[to] = text
	slog.WarnContext(ctx, "sms: FAKE sender, not delivered", "to", to, "text", text)
	return nil
}

// Last is the newest message sent to a number.
func (f *FakeSMS) Last(to string) string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.last[to]
}
