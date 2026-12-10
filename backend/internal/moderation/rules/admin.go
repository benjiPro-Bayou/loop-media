package rules

import (
	"context"
	"errors"
	"regexp"
	"slices"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/benjipro-bayou/loop-media/backend/internal/audit"
	"github.com/benjipro-bayou/loop-media/backend/internal/moderation/store"
	"github.com/benjipro-bayou/loop-media/backend/internal/platform/authz"
	"github.com/benjipro-bayou/loop-media/backend/internal/platform/db"
	"github.com/benjipro-bayou/loop-media/backend/internal/platform/httpx"
)

// Limits on what moderators can save.
const (
	MaxTerms     = 5000
	MaxTermRunes = 100
	MaxTestRunes = 2000
)

// Rule is an automated rule with its recent activity.
type Rule struct {
	ID        uuid.UUID
	Code      string
	Name      string
	Enabled   bool
	Kind      string
	ListID    uuid.NullUUID
	ListCode  string
	Surfaces  []string
	Action    string
	UpdatedAt time.Time
	Hits24h   int64
	// Of the review reports this rule filed in the last 30 days that a
	// moderator decided, how many were "no violation". FPRate is nil when
	// none were decided.
	Reviewed30d int64
	FPRate      *float64
}

// RuleInput creates or replaces a rule.
type RuleInput struct {
	Name     string
	Enabled  bool
	Kind     string
	ListID   uuid.UUID
	Surfaces []string
	Action   string
}

// KeywordList is a named list of terms.
type KeywordList struct {
	ID        uuid.UUID
	Code      string
	Name      string
	Terms     []string
	UpdatedAt time.Time
}

// BlockedDomain is a link domain that link rules match.
type BlockedDomain struct {
	ID        uuid.UUID
	Domain    string
	Reason    string
	CreatedAt time.Time
}

// Overview is the rules tab with the counts for the other tabs.
type Overview struct {
	Rules          []Rule
	KeywordLists   int64
	BlockedDomains int64
}

// Admin is the moderator API for rules. Every method needs the moderator
// role and step-up MFA.
type Admin interface {
	Rules(ctx context.Context) (Overview, error)
	CreateRule(ctx context.Context, in RuleInput) (Rule, error)
	UpdateRule(ctx context.Context, id uuid.UUID, in RuleInput) (Rule, error)
	KeywordLists(ctx context.Context) ([]KeywordList, error)
	CreateKeywordList(ctx context.Context, code, name string, terms []string) (KeywordList, bool, error)
	UpdateKeywordList(ctx context.Context, id uuid.UUID, name string, terms []string) (KeywordList, error)
	BlockedDomains(ctx context.Context, query string, after *httpx.Cursor, limit int) (httpx.Page[BlockedDomain], error)
	BlockDomain(ctx context.Context, domain, reason string) (BlockedDomain, error)
	UnblockDomain(ctx context.Context, domain string) error
	Test(ctx context.Context, surface, text string) (Verdict, error)
}

// NewAdmin returns the admin API over the engine's pool.
func NewAdmin(e *Engine, stepUp authz.StepUpPolicy) Admin {
	return &admin{e: e, stepUp: stepUp}
}

type admin struct {
	e      *Engine
	stepUp authz.StepUpPolicy
}

func (a *admin) authorize(ctx context.Context) (authz.Principal, error) {
	p, err := authz.RequireRole(ctx, authz.RoleModerator)
	if err != nil {
		return p, err
	}
	return p, a.stepUp.Check(p)
}

func (a *admin) Rules(ctx context.Context) (Overview, error) {
	if _, err := a.authorize(ctx); err != nil {
		return Overview{}, err
	}
	rows, err := a.e.q.ListRules(ctx)
	if err != nil {
		return Overview{}, err
	}
	out := Overview{Rules: make([]Rule, len(rows))}
	for i, r := range rows {
		out.Rules[i] = Rule{ID: r.ID, Code: r.Code, Name: r.Name, Enabled: r.Enabled, Kind: r.Kind, ListID: r.ListID, ListCode: r.ListCode,
			Surfaces: r.Surfaces, Action: r.Action, UpdatedAt: r.UpdatedAt, Hits24h: r.Hits24h, Reviewed30d: r.Reviewed30d}
		if r.Reviewed30d > 0 {
			fp := float64(r.NoViolation30d) / float64(r.Reviewed30d)
			out.Rules[i].FPRate = &fp
		}
	}
	if out.KeywordLists, err = a.e.q.CountKeywordLists(ctx); err != nil {
		return Overview{}, err
	}
	if out.BlockedDomains, err = a.e.q.CountBlockedDomains(ctx); err != nil {
		return Overview{}, err
	}
	return out, nil
}

func validSurface(s string) bool {
	return s == SurfaceCaption || s == SurfaceComment || s == SurfaceMessage
}

func (a *admin) checkRule(ctx context.Context, in *RuleInput) error {
	in.Name = strings.TrimSpace(in.Name)
	var fields []httpx.FieldError
	if n := utf8.RuneCountInString(in.Name); n < 1 || n > 80 || strings.ContainsFunc(in.Name, unicode.IsControl) {
		fields = append(fields, httpx.FieldError{Field: "name", Message: "must be 1 to 80 characters"})
	}
	if in.Kind != KindKeyword && in.Kind != KindLink {
		fields = append(fields, httpx.FieldError{Field: "kind", Message: "must be keyword or link"})
	}
	if in.Action != ActionReview && in.Action != ActionBlock {
		fields = append(fields, httpx.FieldError{Field: "action", Message: "must be review or block"})
	}
	slices.Sort(in.Surfaces)
	in.Surfaces = slices.Compact(in.Surfaces)
	if len(in.Surfaces) == 0 || !all(in.Surfaces, validSurface) {
		fields = append(fields, httpx.FieldError{Field: "surfaces", Message: "must list caption, comment or message"})
	}
	if len(fields) > 0 {
		return httpx.Validation("", fields...)
	}
	// Which fields go together is a rule the schema can't state: 422.
	if (in.Kind == KindKeyword) != (in.ListID != uuid.Nil) {
		return httpx.Unprocessable("rule-list", "Wrong rule list", "A keyword rule needs list_id; a link rule takes none.")
	}
	if in.ListID != uuid.Nil {
		if _, err := a.e.q.GetKeywordList(ctx, in.ListID); errors.Is(err, pgx.ErrNoRows) {
			return httpx.Unprocessable("rule-list", "Unknown keyword list", "No keyword list has that id.")
		} else if err != nil {
			return err
		}
	}
	return nil
}

func all[T any](xs []T, f func(T) bool) bool {
	for _, x := range xs {
		if !f(x) {
			return false
		}
	}
	return true
}

func nullable(id uuid.UUID) uuid.NullUUID {
	return uuid.NullUUID{UUID: id, Valid: id != uuid.Nil}
}

func (a *admin) CreateRule(ctx context.Context, in RuleInput) (Rule, error) {
	p, err := a.authorize(ctx)
	if err != nil {
		return Rule{}, err
	}
	if err := a.checkRule(ctx, &in); err != nil {
		return Rule{}, err
	}
	var out store.ModerationRule
	err = db.InTx(ctx, a.e.pool, func(tx pgx.Tx) error {
		out, err = a.e.q.WithTx(tx).InsertRule(ctx, store.InsertRuleParams{ID: uuid.New(), Name: in.Name, Enabled: in.Enabled, Kind: in.Kind,
			ListID: nullable(in.ListID), Surfaces: in.Surfaces, Action: in.Action, UpdatedBy: p.UserID})
		if err != nil {
			return err
		}
		return audit.Record(ctx, tx, audit.Entry{ActorID: p.UserID, Action: "rule.created", SubjectType: "rule", SubjectID: out.ID, Details: ruleDetails(out)})
	})
	if err != nil {
		return Rule{}, err
	}
	a.e.Invalidate()
	return a.one(ctx, out.ID)
}

func (a *admin) UpdateRule(ctx context.Context, id uuid.UUID, in RuleInput) (Rule, error) {
	p, err := a.authorize(ctx)
	if err != nil {
		return Rule{}, err
	}
	if err := a.checkRule(ctx, &in); err != nil {
		return Rule{}, err
	}
	err = db.InTx(ctx, a.e.pool, func(tx pgx.Tx) error {
		r, err := a.e.q.WithTx(tx).UpdateRule(ctx, store.UpdateRuleParams{ID: id, Name: in.Name, Enabled: in.Enabled, Kind: in.Kind,
			ListID: nullable(in.ListID), Surfaces: in.Surfaces, Action: in.Action, UpdatedBy: p.UserID})
		if errors.Is(err, pgx.ErrNoRows) {
			return httpx.NotFound("rule not found")
		}
		if err != nil {
			return err
		}
		return audit.Record(ctx, tx, audit.Entry{ActorID: p.UserID, Action: "rule.updated", SubjectType: "rule", SubjectID: id, Details: ruleDetails(r)})
	})
	if err != nil {
		return Rule{}, err
	}
	a.e.Invalidate()
	return a.one(ctx, id)
}

func ruleDetails(r store.ModerationRule) map[string]any {
	d := map[string]any{"code": r.Code, "name": r.Name, "enabled": r.Enabled, "kind": r.Kind, "surfaces": r.Surfaces, "action": r.Action}
	if r.ListID.Valid {
		d["list_id"] = r.ListID.UUID.String()
	}
	return d
}

func (a *admin) one(ctx context.Context, id uuid.UUID) (Rule, error) {
	o, err := a.Rules(ctx)
	if err != nil {
		return Rule{}, err
	}
	for _, r := range o.Rules {
		if r.ID == id {
			return r, nil
		}
	}
	return Rule{}, httpx.NotFound("rule not found")
}

func toList(l store.ModerationKeywordList) KeywordList {
	return KeywordList{ID: l.ID, Code: l.Code, Name: l.Name, Terms: l.Terms, UpdatedAt: l.UpdatedAt}
}

func (a *admin) KeywordLists(ctx context.Context) ([]KeywordList, error) {
	if _, err := a.authorize(ctx); err != nil {
		return nil, err
	}
	rows, err := a.e.q.ListKeywordLists(ctx)
	if err != nil {
		return nil, err
	}
	out := make([]KeywordList, len(rows))
	for i, r := range rows {
		out[i] = toList(r)
	}
	return out, nil
}

var listCode = regexp.MustCompile(`^KW-[A-Z0-9-]{1,24}$`)

func checkList(name string, terms []string) (string, []string, error) {
	name = strings.TrimSpace(name)
	var fields []httpx.FieldError
	if n := utf8.RuneCountInString(name); n < 1 || n > 80 || strings.ContainsFunc(name, unicode.IsControl) {
		fields = append(fields, httpx.FieldError{Field: "name", Message: "must be 1 to 80 characters"})
	}
	clean := make([]string, 0, len(terms))
	seen := map[string]bool{}
	for _, t := range terms {
		t = Normalize(strings.TrimSpace(t))
		if t == "" || seen[t] {
			continue
		}
		if utf8.RuneCountInString(t) > MaxTermRunes || strings.ContainsFunc(t, unicode.IsControl) || strings.Trim(t, "* ") == "" {
			fields = append(fields, httpx.FieldError{Field: "terms", Message: "each term must be 1 to 100 characters and not only wildcards"})
			break
		}
		seen[t] = true
		clean = append(clean, t)
	}
	if len(clean) > MaxTerms {
		fields = append(fields, httpx.FieldError{Field: "terms", Message: "at most 5000 terms"})
	}
	if len(fields) > 0 {
		return "", nil, httpx.Validation("", fields...)
	}
	if len(clean) > 0 {
		if _, err := TermsRegexp(clean); err != nil {
			return "", nil, httpx.Validation("", httpx.FieldError{Field: "terms", Message: "could not be compiled"})
		}
	}
	return name, clean, nil
}

func (a *admin) CreateKeywordList(ctx context.Context, code, name string, terms []string) (KeywordList, bool, error) {
	p, err := a.authorize(ctx)
	if err != nil {
		return KeywordList{}, false, err
	}
	code = strings.ToUpper(strings.TrimSpace(code))
	if !listCode.MatchString(code) {
		return KeywordList{}, false, httpx.Validation("", httpx.FieldError{Field: "code", Message: "must look like KW-SCAM-EN"})
	}
	name, terms, err = checkList(name, terms)
	if err != nil {
		return KeywordList{}, false, err
	}
	var out store.ModerationKeywordList
	err = db.InTx(ctx, a.e.pool, func(tx pgx.Tx) error {
		out, err = a.e.q.WithTx(tx).InsertKeywordList(ctx, store.InsertKeywordListParams{ID: uuid.New(), Code: code, Name: name, Terms: terms, UpdatedBy: p.UserID})
		if errors.Is(err, pgx.ErrNoRows) {
			return httpx.Conflict("a keyword list with this code exists")
		}
		if err != nil {
			return err
		}
		return audit.Record(ctx, tx, audit.Entry{ActorID: p.UserID, Action: "keyword_list.created", SubjectType: "keyword_list", SubjectID: out.ID,
			Details: map[string]any{"code": code, "name": name, "terms": len(terms)}})
	})
	if err != nil {
		return KeywordList{}, false, err
	}
	return toList(out), true, nil
}

func (a *admin) UpdateKeywordList(ctx context.Context, id uuid.UUID, name string, terms []string) (KeywordList, error) {
	p, err := a.authorize(ctx)
	if err != nil {
		return KeywordList{}, err
	}
	name, terms, err = checkList(name, terms)
	if err != nil {
		return KeywordList{}, err
	}
	var out store.ModerationKeywordList
	err = db.InTx(ctx, a.e.pool, func(tx pgx.Tx) error {
		q := a.e.q.WithTx(tx)
		before, err := q.GetKeywordList(ctx, id)
		if errors.Is(err, pgx.ErrNoRows) {
			return httpx.NotFound("keyword list not found")
		}
		if err != nil {
			return err
		}
		if out, err = q.UpdateKeywordList(ctx, store.UpdateKeywordListParams{ID: id, Name: name, Terms: terms, UpdatedBy: p.UserID}); err != nil {
			return err
		}
		added, removed := diff(before.Terms, terms)
		return audit.Record(ctx, tx, audit.Entry{ActorID: p.UserID, Action: "keyword_list.updated", SubjectType: "keyword_list", SubjectID: id,
			Details: map[string]any{"code": out.Code, "name": name, "terms": len(terms), "added": added, "removed": removed}})
	})
	if err != nil {
		return KeywordList{}, err
	}
	a.e.Invalidate()
	return toList(out), nil
}

// diff counts terms added and removed between two versions of a list.
func diff(before, after []string) (added, removed int) {
	b := map[string]bool{}
	for _, t := range before {
		b[t] = true
	}
	for _, t := range after {
		if !b[t] {
			added++
		}
		delete(b, t)
	}
	return added, len(b)
}

var domainRe = regexp.MustCompile(`^[a-z0-9]([a-z0-9-]{0,62}\.)+[a-z]{2,63}$`)

// CleanDomain lower-cases a domain and checks its shape.
func CleanDomain(d string) (string, bool) {
	d = strings.TrimSuffix(strings.ToLower(strings.TrimSpace(d)), ".")
	d = strings.TrimPrefix(d, "www.")
	return d, len(d) <= 253 && domainRe.MatchString(d)
}

func (a *admin) BlockedDomains(ctx context.Context, query string, after *httpx.Cursor, limit int) (httpx.Page[BlockedDomain], error) {
	if _, err := a.authorize(ctx); err != nil {
		return httpx.Page[BlockedDomain]{}, err
	}
	query = strings.ToLower(strings.TrimSpace(query))
	if len(query) > 253 || strings.ContainsAny(query, `%_\`) {
		return httpx.Page[BlockedDomain]{}, httpx.Validation("", httpx.FieldError{Field: "q", Message: "must be part of a domain name"})
	}
	arg := store.ListBlockedDomainsParams{Query: query, RowLimit: httpx.RowLimit(limit)}
	if after != nil {
		arg.AfterAt = &after.At
		arg.AfterID = uuid.NullUUID{UUID: after.ID, Valid: true}
	}
	rows, err := a.e.q.ListBlockedDomains(ctx, arg)
	if err != nil {
		return httpx.Page[BlockedDomain]{}, err
	}
	out := make([]BlockedDomain, len(rows))
	for i, r := range rows {
		out[i] = BlockedDomain{ID: r.ID, Domain: r.Domain, Reason: r.Reason, CreatedAt: r.CreatedAt}
	}
	return httpx.BuildPage(out, limit, func(d BlockedDomain) httpx.Cursor { return httpx.Cursor{At: d.CreatedAt, ID: d.ID} }), nil
}

func (a *admin) BlockDomain(ctx context.Context, domain, reason string) (BlockedDomain, error) {
	p, err := a.authorize(ctx)
	if err != nil {
		return BlockedDomain{}, err
	}
	d, ok := CleanDomain(domain)
	reason = strings.TrimSpace(reason)
	var fields []httpx.FieldError
	if !ok {
		fields = append(fields, httpx.FieldError{Field: "domain", Message: "must be a domain name like example.com"})
	}
	if n := utf8.RuneCountInString(reason); n < 1 || n > 80 || strings.ContainsFunc(reason, unicode.IsControl) {
		fields = append(fields, httpx.FieldError{Field: "reason", Message: "must be 1 to 80 characters"})
	}
	if len(fields) > 0 {
		return BlockedDomain{}, httpx.Validation("", fields...)
	}
	var out store.ModerationBlockedDomain
	err = db.InTx(ctx, a.e.pool, func(tx pgx.Tx) error {
		out, err = a.e.q.WithTx(tx).InsertBlockedDomain(ctx, store.InsertBlockedDomainParams{ID: uuid.New(), Domain: d, Reason: reason, AddedBy: p.UserID})
		if err != nil {
			return err
		}
		return audit.Record(ctx, tx, audit.Entry{ActorID: p.UserID, Action: "domain.blocked", SubjectType: "blocked_domain", SubjectID: out.ID,
			Details: map[string]any{"domain": d, "reason": reason}})
	})
	if err != nil {
		return BlockedDomain{}, err
	}
	a.e.Invalidate()
	return BlockedDomain{ID: out.ID, Domain: out.Domain, Reason: out.Reason, CreatedAt: out.CreatedAt}, nil
}

func (a *admin) UnblockDomain(ctx context.Context, domain string) error {
	p, err := a.authorize(ctx)
	if err != nil {
		return err
	}
	d, ok := CleanDomain(domain)
	if !ok {
		return httpx.Validation("", httpx.FieldError{Field: "domain", Message: "must be a domain name like example.com"})
	}
	err = db.InTx(ctx, a.e.pool, func(tx pgx.Tx) error {
		n, err := a.e.q.WithTx(tx).DeleteBlockedDomain(ctx, d)
		if err != nil || n == 0 {
			return err // unblocking twice is harmless
		}
		return audit.Record(ctx, tx, audit.Entry{ActorID: p.UserID, Action: "domain.unblocked", SubjectType: "blocked_domain", SubjectID: uuid.NewSHA1(uuid.NameSpaceDNS, []byte(d)),
			Details: map[string]any{"domain": d}})
	})
	if err != nil {
		return err
	}
	a.e.Invalidate()
	return nil
}

func (a *admin) Test(ctx context.Context, surface, text string) (Verdict, error) {
	if _, err := a.authorize(ctx); err != nil {
		return Verdict{}, err
	}
	if surface != "" && !validSurface(surface) {
		return Verdict{}, httpx.Validation("", httpx.FieldError{Field: "surface", Message: "must be caption, comment or message"})
	}
	if n := utf8.RuneCountInString(text); n < 1 || n > MaxTestRunes {
		return Verdict{}, httpx.Validation("", httpx.FieldError{Field: "text", Message: "must be 1 to 2000 characters"})
	}
	// Read the rules fresh, so a rule saved a moment ago is tested.
	a.e.Invalidate()
	return a.e.Evaluate(ctx, surface, text)
}
