// Package admin holds platform administration features that are not part
// of another module. Logs (ADR 0025) reads container logs from Loki for
// the admin portal's Logs screen.
package admin

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/benjipro-bayou/loop-media/backend/internal/platform/authz"
	"github.com/benjipro-bayou/loop-media/backend/internal/platform/httpx"
)

// Limits on a log search.
const (
	MaxLogLines  = 500
	MaxRange     = 24 * time.Hour
	MaxTextRunes = 200
	maxBody      = 16 << 20
)

// Levels a search can filter on.
var Levels = []string{"error", "warn", "info", "debug"}

// LogQuery is a structured log search. The service builds the LogQL from
// it, so staff never send raw LogQL.
type LogQuery struct {
	Services []string // compose service or app label; empty means all
	Level    string   // one of Levels, or ""
	Contains string
	Excludes string
	TraceID  string
	Start    time.Time
	End      time.Time
	Limit    int
	Before   *time.Time // older than this (the cursor)
}

// LogLine is one log entry.
type LogLine struct {
	At      time.Time
	Service string
	Level   string
	Message string
	TraceID string
	Raw     string
}

// Bucket is one bar of the volume chart.
type Bucket struct {
	At    time.Time
	Count int64
}

// LogPage is one page of lines, newest first, with the volume over the
// whole range.
type LogPage struct {
	Items      []LogLine
	Volume     []Bucket
	Total      int64
	NextBefore *time.Time
}

// Logs is the admin API. Admin role and step-up MFA.
type Logs interface {
	Search(ctx context.Context, q LogQuery) (LogPage, error)
	Services(ctx context.Context) ([]string, error)
}

// LokiConfig points at Loki's HTTP API. An empty URL turns the feature off.
type LokiConfig struct {
	URL    string
	CAFile string
	Tenant string // X-Scope-OrgID when Loki runs multi-tenant
}

// NewLogs returns the Loki-backed Logs.
func NewLogs(cfg LokiConfig, stepUp authz.StepUpPolicy) (Logs, error) {
	tr := http.DefaultTransport.(*http.Transport).Clone()
	tr.TLSClientConfig = &tls.Config{MinVersion: tls.VersionTLS12}
	if cfg.CAFile != "" {
		pem, err := os.ReadFile(cfg.CAFile)
		if err != nil {
			return nil, err
		}
		tr.TLSClientConfig.RootCAs = x509.NewCertPool()
		if !tr.TLSClientConfig.RootCAs.AppendCertsFromPEM(pem) {
			return nil, fmt.Errorf("logs: no certificates in %s", cfg.CAFile)
		}
	}
	return &loki{base: strings.TrimRight(cfg.URL, "/"), tenant: cfg.Tenant, stepUp: stepUp,
		http: &http.Client{Transport: tr, Timeout: 10 * time.Second}}, nil
}

type loki struct {
	base   string
	tenant string
	stepUp authz.StepUpPolicy
	http   *http.Client
}

func (l *loki) authorize(ctx context.Context) error {
	p, err := authz.RequireRole(ctx, authz.RoleAdmin)
	if err != nil {
		return err
	}
	if err := l.stepUp.Check(p); err != nil {
		return err
	}
	if l.base == "" {
		return httpx.Unavailable("logs-unavailable", "Logs not configured", "This environment has no log store (LOOP_LOKI_URL).")
	}
	return nil
}

var serviceRe = regexp.MustCompile(`^[a-z0-9][a-z0-9_-]{0,62}$`)
var traceRe = regexp.MustCompile(`^[A-Za-z0-9_-]{6,64}$`)

func cleanText(field, s string) (string, error) {
	s = strings.TrimSpace(s)
	if utf8.RuneCountInString(s) > MaxTextRunes || strings.ContainsFunc(s, unicode.IsControl) {
		return "", httpx.Validation("", httpx.FieldError{Field: field, Message: "must be up to 200 characters, without control characters"})
	}
	return s, nil
}

// LogQL builds the query for q. Every value is validated or quoted, so a
// search can't inject LogQL.
func LogQL(q LogQuery) (string, error) {
	var b strings.Builder
	if len(q.Services) == 0 {
		b.WriteString(`{service=~".+"}`)
	} else {
		for _, s := range q.Services {
			if !serviceRe.MatchString(s) {
				return "", httpx.Validation("", httpx.FieldError{Field: "service", Message: "must be a service name"})
			}
		}
		b.WriteString(`{service=~"` + strings.Join(q.Services, "|") + `"}`)
	}
	contains, err := cleanText("contains", q.Contains)
	if err != nil {
		return "", err
	}
	excludes, err := cleanText("excludes", q.Excludes)
	if err != nil {
		return "", err
	}
	if contains != "" {
		b.WriteString(" |= " + strconv.Quote(contains))
	}
	if excludes != "" {
		b.WriteString(" != " + strconv.Quote(excludes))
	}
	if q.TraceID != "" {
		if !traceRe.MatchString(q.TraceID) {
			return "", httpx.Validation("", httpx.FieldError{Field: "trace_id", Message: "must be a request or trace id"})
		}
		b.WriteString(" |= " + strconv.Quote(q.TraceID))
	}
	switch q.Level {
	case "":
	case "error", "warn", "info", "debug":
		// JSON lines carry "level"; the line filter keeps it fast.
		b.WriteString(` | json lvl="level" | lvl=~"(?i)` + q.Level + `.*"`)
	default:
		return "", httpx.Validation("", httpx.FieldError{Field: "level", Message: "must be error, warn, info or debug"})
	}
	return b.String(), nil
}

func (l *loki) Search(ctx context.Context, q LogQuery) (LogPage, error) {
	if err := l.authorize(ctx); err != nil {
		return LogPage{}, err
	}
	if q.End.IsZero() {
		q.End = time.Now()
	}
	if q.Start.IsZero() {
		q.Start = q.End.Add(-15 * time.Minute)
	}
	if !q.Start.Before(q.End) || q.End.Sub(q.Start) > MaxRange {
		// How start and end relate is a rule the schema can't state: 422.
		return LogPage{}, httpx.Unprocessable("log-range", "Bad time range", "start must be before end, at most 24 hours apart.")
	}
	if q.Limit < 1 || q.Limit > MaxLogLines {
		q.Limit = 100
	}
	query, err := LogQL(q)
	if err != nil {
		return LogPage{}, err
	}
	end := q.End
	if q.Before != nil && q.Before.Before(end) {
		end = *q.Before
	}
	var page LogPage
	lines, err := l.streams(ctx, query, q.Start, end, q.Limit+1)
	if err != nil {
		return LogPage{}, err
	}
	if len(lines) > q.Limit {
		lines = lines[:q.Limit]
		at := lines[len(lines)-1].At
		page.NextBefore = &at
	}
	page.Items = lines
	// The chart covers the whole range, in about 60 bars.
	step := q.End.Sub(q.Start) / 60
	if step < time.Second {
		step = time.Second
	}
	page.Volume, page.Total, err = l.volume(ctx, query, q.Start, q.End, step)
	if err != nil {
		return LogPage{}, err
	}
	return page, nil
}

func (l *loki) get(ctx context.Context, path string, v url.Values, out any) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, l.base+path+"?"+v.Encode(), nil)
	if err != nil {
		return err
	}
	if l.tenant != "" {
		req.Header.Set("X-Scope-OrgID", l.tenant)
	}
	res, err := l.http.Do(req)
	if err != nil {
		return httpx.Unavailable("logs-unavailable", "Log store unreachable", "Loki did not answer. Try again in a moment.")
	}
	defer res.Body.Close()
	body, err := io.ReadAll(io.LimitReader(res.Body, maxBody))
	if err != nil {
		return err
	}
	if res.StatusCode == http.StatusBadRequest {
		return httpx.Unprocessable("log-query", "Log search refused", strings.TrimSpace(string(clip(body, 300))))
	}
	if res.StatusCode != http.StatusOK {
		return fmt.Errorf("loki %s: status %d", path, res.StatusCode)
	}
	return json.Unmarshal(body, out)
}

func clip(b []byte, n int) []byte {
	if len(b) > n {
		return b[:n]
	}
	return b
}

type lokiResponse struct {
	Data struct {
		ResultType string `json:"resultType"`
		Result     []struct {
			Stream map[string]string `json:"stream"`
			Metric map[string]string `json:"metric"`
			Values [][2]any          `json:"values"`
		} `json:"result"`
	} `json:"data"`
}

func (l *loki) streams(ctx context.Context, query string, start, end time.Time, limit int) ([]LogLine, error) {
	v := url.Values{"query": {query}, "start": {strconv.FormatInt(start.UnixNano(), 10)},
		"end": {strconv.FormatInt(end.UnixNano(), 10)}, "limit": {strconv.Itoa(limit)}, "direction": {"backward"}}
	var r lokiResponse
	if err := l.get(ctx, "/loki/api/v1/query_range", v, &r); err != nil {
		return nil, err
	}
	var out []LogLine
	for _, s := range r.Data.Result {
		for _, val := range s.Values {
			ts, _ := val[0].(string)
			line, _ := val[1].(string)
			ns, err := strconv.ParseInt(ts, 10, 64)
			if err != nil {
				continue
			}
			out = append(out, parseLine(time.Unix(0, ns).UTC(), s.Stream["service"], line))
		}
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].At.After(out[j].At) })
	if len(out) > limit {
		out = out[:limit]
	}
	return out, nil
}

func (l *loki) volume(ctx context.Context, query string, start, end time.Time, step time.Duration) ([]Bucket, int64, error) {
	secs := int64(step / time.Second)
	metric := fmt.Sprintf("sum(count_over_time(%s [%ds]))", query, secs)
	v := url.Values{"query": {metric}, "start": {strconv.FormatInt(start.UnixNano(), 10)},
		"end": {strconv.FormatInt(end.UnixNano(), 10)}, "step": {strconv.FormatInt(secs, 10)}}
	var r lokiResponse
	if err := l.get(ctx, "/loki/api/v1/query_range", v, &r); err != nil {
		return nil, 0, err
	}
	var out []Bucket
	var total int64
	for _, s := range r.Data.Result {
		for _, val := range s.Values {
			sec, _ := val[0].(float64)
			cs, _ := val[1].(string)
			n, err := strconv.ParseInt(cs, 10, 64)
			if err != nil {
				continue
			}
			out = append(out, Bucket{At: time.Unix(int64(sec), 0).UTC(), Count: n})
			total += n
		}
	}
	return out, total, nil
}

// parseLine reads the level, message and request id from a JSON log line
// (core-api, media-worker); other lines keep their text.
func parseLine(at time.Time, service, line string) LogLine {
	out := LogLine{At: at, Service: service, Message: line, Raw: line}
	var m map[string]any
	if strings.HasPrefix(strings.TrimSpace(line), "{") && json.Unmarshal([]byte(line), &m) == nil {
		if s, ok := m["level"].(string); ok {
			out.Level = strings.ToLower(s)
		}
		if s, ok := m["msg"].(string); ok {
			out.Message = s
		}
		for _, k := range []string{"trace_id", "request_id", "req_id"} {
			if s, ok := m[k].(string); ok {
				out.TraceID = s
				break
			}
		}
	}
	if out.Level == "" {
		up := strings.ToUpper(line)
		switch {
		case strings.Contains(up, "ERROR") || strings.Contains(up, " FATAL"):
			out.Level = "error"
		case strings.Contains(up, "WARN"):
			out.Level = "warn"
		case strings.Contains(up, "DEBUG"):
			out.Level = "debug"
		default:
			out.Level = "info"
		}
	}
	if len(out.Raw) > 8192 {
		out.Raw = out.Raw[:8192]
	}
	if utf8.RuneCountInString(out.Message) > 2000 {
		out.Message = string([]rune(out.Message)[:2000])
	}
	return out
}

func (l *loki) Services(ctx context.Context) ([]string, error) {
	if err := l.authorize(ctx); err != nil {
		return nil, err
	}
	var r struct {
		Data []string `json:"data"`
	}
	now := time.Now()
	v := url.Values{"start": {strconv.FormatInt(now.Add(-MaxRange).UnixNano(), 10)}, "end": {strconv.FormatInt(now.UnixNano(), 10)}}
	if err := l.get(ctx, "/loki/api/v1/label/service/values", v, &r); err != nil {
		return nil, err
	}
	sort.Strings(r.Data)
	return r.Data, nil
}
