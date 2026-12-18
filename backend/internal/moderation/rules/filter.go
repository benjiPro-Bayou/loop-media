// Package rules screens user text (video captions, comments and direct
// messages) against the automated rules moderators keep in the admin
// portal (ADR 0024). A rule matches a keyword list or a link to a blocked
// domain. A "block" rule refuses the text; a "review" rule lets it through
// and files a report from the safety filter for moderators.
//
// The package only depends on the moderation store, so content, social and
// messages can call it without importing the moderation service.
package rules

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"regexp"
	"strings"
	"sync"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/benjipro-bayou/loop-media/backend/internal/moderation/store"
	"github.com/benjipro-bayou/loop-media/backend/internal/platform/httpx"
)

// Surfaces a rule can apply to.
const (
	SurfaceCaption = "caption"
	SurfaceComment = "comment"
	SurfaceMessage = "message"
)

// Rule kinds and actions.
const (
	KindKeyword  = "keyword"
	KindLink     = "link"
	ActionReview = "review"
	ActionBlock  = "block"
)

// SystemReporter is the reporter id on reports the safety filter files.
// No account has it.
var SystemReporter = uuid.MustParse("00000000-0000-0000-0000-0000000000f1")

// TTL is how long a loaded rule set is reused before it is read again.
const TTL = 15 * time.Second

// Match is one rule that matched.
type Match struct {
	RuleID   uuid.UUID
	Rule     string // RL-0007
	List     string // KW-SCAM-EN, or "" for a link rule
	Action   string
	Evidence string // the term or domain that matched
}

// Verdict is the outcome of screening one text.
type Verdict struct {
	Surface string
	Matches []Match
}

// Action is the strongest action among the matches: block, review or "".
func (v Verdict) Action() string {
	a := ""
	for _, m := range v.Matches {
		if m.Action == ActionBlock {
			return ActionBlock
		}
		a = ActionReview
	}
	return a
}

// Target is what a review report points at.
type Target struct {
	Type string // video, comment or user
	ID   uuid.UUID
}

// Filter screens text.
type Filter interface {
	// Screen checks text on a surface. A block rule returns a 422
	// problem (and records the hit); otherwise the verdict says whether
	// the text needs review once it is saved.
	Screen(ctx context.Context, surface string, author uuid.UUID, text string) (Verdict, error)
	// Review files a report for a saved text that matched review rules
	// and records the hits. db is the caller's transaction or pool.
	Review(ctx context.Context, db store.DBTX, v Verdict, author uuid.UUID, t Target) error
}

// None is a filter that never matches (unit tests).
type None struct{}

func (None) Screen(context.Context, string, uuid.UUID, string) (Verdict, error) {
	return Verdict{}, nil
}
func (None) Review(context.Context, store.DBTX, Verdict, uuid.UUID, Target) error {
	return nil
}

type compiled struct {
	id      uuid.UUID
	code    string
	list    string
	kind    string
	action  string
	surface map[string]bool
	re      *regexp.Regexp
}

type snapshot struct {
	rules   []compiled
	domains map[string]bool
	exp     time.Time
}

// Engine is the Filter backed by the moderation schema, with an
// in-process cache of the enabled rules.
type Engine struct {
	pool *pgxpool.Pool
	q    *store.Queries
	ttl  time.Duration
	mu   sync.Mutex
	snap *snapshot
}

// NewEngine returns the filter. ttl 0 reads the rules on every call.
func NewEngine(pool *pgxpool.Pool, ttl time.Duration) *Engine {
	return &Engine{pool: pool, q: store.New(pool), ttl: ttl}
}

// Invalidate drops the cached rules so the next call reads them again.
func (e *Engine) Invalidate() {
	e.mu.Lock()
	e.snap = nil
	e.mu.Unlock()
}

func (e *Engine) load(ctx context.Context) (*snapshot, error) {
	now := time.Now()
	e.mu.Lock()
	s := e.snap
	e.mu.Unlock()
	if s != nil && now.Before(s.exp) {
		return s, nil
	}
	rows, err := e.q.EnabledRules(ctx)
	if err != nil {
		return nil, err
	}
	s = &snapshot{exp: now.Add(e.ttl), domains: map[string]bool{}}
	needDomains := false
	for _, r := range rows {
		c := compiled{id: r.ID, code: r.Code, list: r.ListCode, kind: r.Kind, action: r.Action, surface: map[string]bool{}}
		for _, sf := range r.Surfaces {
			c.surface[sf] = true
		}
		if r.Kind == KindKeyword {
			if len(r.Terms) == 0 {
				continue
			}
			re, err := TermsRegexp(r.Terms)
			if err != nil {
				slog.Warn("rules: skipping rule with a bad keyword list", "rule", r.Code, "err", err)
				continue
			}
			c.re = re
		} else {
			needDomains = true
		}
		s.rules = append(s.rules, c)
	}
	if needDomains {
		ds, err := e.q.AllBlockedDomains(ctx)
		if err != nil {
			return nil, err
		}
		for _, d := range ds {
			s.domains[d] = true
		}
	}
	e.mu.Lock()
	e.snap = s
	e.mu.Unlock()
	return s, nil
}

// Evaluate returns the rules that match text on surface, without
// recording anything (used by Screen and by the admin "Test a rule").
func (e *Engine) Evaluate(ctx context.Context, surface, text string) (Verdict, error) {
	s, err := e.load(ctx)
	if err != nil {
		return Verdict{}, err
	}
	return s.evaluate(surface, text), nil
}

func (s *snapshot) evaluate(surface, text string) Verdict {
	v := Verdict{Surface: surface}
	if len(s.rules) == 0 {
		return v
	}
	norm := Normalize(text)
	var hosts []string
	for _, r := range s.rules {
		if surface != "" && !r.surface[surface] {
			continue
		}
		switch r.kind {
		case KindKeyword:
			if m := r.re.FindString(norm); m != "" {
				v.Matches = append(v.Matches, Match{RuleID: r.id, Rule: r.code, List: r.list, Action: r.action, Evidence: strings.TrimSpace(m)})
			}
		case KindLink:
			if hosts == nil {
				hosts = Hosts(text)
			}
			for _, h := range hosts {
				if d := blockedParent(s.domains, h); d != "" {
					v.Matches = append(v.Matches, Match{RuleID: r.id, Rule: r.code, Action: r.action, Evidence: d})
					break
				}
			}
		}
	}
	return v
}

// Screen implements Filter.
func (e *Engine) Screen(ctx context.Context, surface string, author uuid.UUID, text string) (Verdict, error) {
	v, err := e.Evaluate(ctx, surface, text)
	if err != nil {
		return Verdict{}, err
	}
	if v.Action() != ActionBlock {
		return v, nil
	}
	for _, m := range v.Matches {
		if m.Action != ActionBlock {
			continue
		}
		if err := e.q.InsertRuleHit(ctx, store.InsertRuleHitParams{ID: uuid.New(), RuleID: m.RuleID, Surface: surface, AuthorID: author}); err != nil {
			return Verdict{}, err
		}
	}
	return v, httpx.Unprocessable("blocked-by-rule", "Not allowed on Loop",
		"This text matches a Community Guidelines safety rule, so it can't be posted. Edit it and try again.")
}

// Review implements Filter.
func (e *Engine) Review(ctx context.Context, db store.DBTX, v Verdict, author uuid.UUID, t Target) error {
	if v.Action() != ActionReview {
		return nil
	}
	q := store.New(db)
	codes := make([]string, 0, len(v.Matches))
	for _, m := range v.Matches {
		label := m.Rule
		if m.List != "" {
			label += " (" + m.List + ")"
		}
		codes = append(codes, label)
	}
	details := clip("Matched "+strings.Join(codes, ", ")+" on a "+v.Surface+".", 300)
	id, err := FileReview(ctx, db, t, "Automated rule", clip(v.Matches[0].Rule, 80), details)
	if err != nil {
		return err
	}
	reportID := uuid.NullUUID{UUID: id, Valid: true}
	tt := t.Type
	for _, m := range v.Matches {
		if err := q.InsertRuleHit(ctx, store.InsertRuleHitParams{
			ID: uuid.New(), RuleID: m.RuleID, Surface: v.Surface, AuthorID: author,
			TargetType: &tt, TargetID: uuid.NullUUID{UUID: t.ID, Valid: true}, ReportID: reportID,
		}); err != nil {
			return err
		}
	}
	return nil
}

// FileReview files a system report on a target for the moderation queue
// and returns its id. If an open system report on the target exists, it
// returns that one instead. db is the caller's transaction or pool.
func FileReview(ctx context.Context, db store.DBTX, t Target, reason, subReason, details string) (uuid.UUID, error) {
	q := store.New(db)
	r, err := q.InsertReport(ctx, store.InsertReportParams{
		ID: uuid.New(), ReporterID: SystemReporter, TargetType: t.Type, TargetID: t.ID,
		Reason: reason, SubReason: subReason, Details: details,
	})
	if errors.Is(err, pgx.ErrNoRows) {
		open, err := q.OpenReportFor(ctx, store.OpenReportForParams{ReporterID: SystemReporter, TargetType: t.Type, TargetID: t.ID})
		return open.ID, err
	}
	return r.ID, err
}

func clip(s string, n int) string {
	r := []rune(s)
	if len(r) <= n {
		return s
	}
	return string(r[:n-1]) + "…"
}

var space = regexp.MustCompile(`\s+`)

// Normalize lower-cases text, folds Amharic homophone letters and
// collapses runs of white space, so terms match regardless of case,
// spelling variant and spacing (ADR 0057).
func Normalize(s string) string {
	return space.ReplaceAllString(strings.Map(foldEthiopic, strings.ToLower(s)), " ")
}

// ethiopicFold maps the first letter of each Ge'ez homophone series to the
// series written for it: ሐ and ኀ are said as ሀ, ሠ as ሰ, ዐ as አ, ፀ as ጸ.
// Writers swap them freely, and so do people dodging a keyword list.
var ethiopicFold = []struct {
	from, to rune
	n        rune // letters in the series
}{
	{'ሐ', 'ሀ', 8}, // U+1210 -> U+1200
	{'ኀ', 'ሀ', 8}, // U+1280 -> U+1200
	{'ሠ', 'ሰ', 8}, // U+1220 -> U+1230
	{'ዐ', 'አ', 8}, // U+12D0 -> U+12A0
	{'ፀ', 'ጸ', 8}, // U+1340 -> U+1338
}

func foldEthiopic(r rune) rune {
	if r < 0x1200 || r > 0x137F {
		return r
	}
	for _, f := range ethiopicFold {
		if r >= f.from && r < f.from+f.n {
			return f.to + (r - f.from)
		}
	}
	return r
}

// TermsRegexp compiles a keyword list into one regular expression. Terms
// match case-insensitively anywhere in the text; "*" stands for up to 40
// characters. Go's RE2 engine runs in linear time, so a list can't cause
// catastrophic backtracking.
func TermsRegexp(terms []string) (*regexp.Regexp, error) {
	parts := make([]string, 0, len(terms))
	for _, t := range terms {
		t = Normalize(strings.TrimSpace(t))
		if t == "" {
			continue
		}
		pieces := strings.Split(t, "*")
		for i, p := range pieces {
			pieces[i] = regexp.QuoteMeta(p)
		}
		parts = append(parts, strings.Join(pieces, `.{0,40}?`))
	}
	if len(parts) == 0 {
		return nil, fmt.Errorf("no terms")
	}
	return regexp.Compile("(?:" + strings.Join(parts, "|") + ")")
}

var hostRe = regexp.MustCompile(`(?i)(?:https?://)?(?:[a-z0-9-]+\.)+[a-z]{2,63}\b`)

// Hosts returns the lower-case host names that look like links in text.
func Hosts(text string) []string {
	found := hostRe.FindAllString(text, 50)
	out := make([]string, 0, len(found))
	for _, f := range found {
		f = strings.ToLower(f)
		f = strings.TrimPrefix(strings.TrimPrefix(f, "https://"), "http://")
		out = append(out, strings.TrimPrefix(f, "www."))
	}
	return out
}

// blockedParent returns the blocked domain that host is, or is under.
func blockedParent(domains map[string]bool, host string) string {
	for h := host; strings.Contains(h, "."); h = h[strings.Index(h, ".")+1:] {
		if domains[h] {
			return h
		}
	}
	return ""
}

// Purge deletes rule hits older than 90 days.
func (e *Engine) Purge(ctx context.Context) (int64, error) {
	return e.q.PurgeRuleHits(ctx)
}
