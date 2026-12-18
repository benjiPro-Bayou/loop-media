// Package ads owns ads operations (design board "Ops portals", O2 Ads
// ops; ADR 0019): advertisers and their business verification (KYB), and
// campaigns that promote a published video of the advertiser's own Loop
// account. Ads ops (role ads, recent MFA login) create, verify and review;
// a campaign can only be approved for a verified advertiser. Every
// decision is written to the audit log. Authorization is checked here.
package ads

import (
	"context"
	"errors"
	"net/url"
	"regexp"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/benjipro-bayou/loop-media/backend/internal/ads/store"
	"github.com/benjipro-bayou/loop-media/backend/internal/audit"
	"github.com/benjipro-bayou/loop-media/backend/internal/content"
	"github.com/benjipro-bayou/loop-media/backend/internal/platform/authz"
	"github.com/benjipro-bayou/loop-media/backend/internal/platform/db"
	"github.com/benjipro-bayou/loop-media/backend/internal/platform/httpx"
	"github.com/benjipro-bayou/loop-media/backend/internal/users"
)

// Values the API accepts.
var (
	Categories = []string{"alcohol", "beauty", "electronics", "entertainment", "financial", "food", "gaming", "health", "retail", "travel", "other"}
	// BannedCategories are never advertised (ADR 0033 row 4); the API
	// knows them so that the refusal says why.
	BannedCategories = []string{"gambling", "crypto", "weapons", "adult", "tobacco_vaping"}
	Formats          = []string{"spark", "in_feed"}
	RejectReasons    = []string{"misleading_claims", "restricted_category", "targets_minors", "landing_page", "brand_safety", "creative_quality", "other"}
	// RestrictedCategories need extra review (shown to reviewers):
	// alcohol only to adults and where legal, financial services with a
	// licence number, health and pharmacy.
	RestrictedCategories = []string{"alcohol", "financial", "health"}
	// LicenceCategories must give a licence number, checked at KYB.
	LicenceCategories = []string{"financial"}
)

const (
	KYBPending  = "pending"
	KYBVerified = "verified"
	KYBRejected = "rejected"

	StatusInReview = "in_review"
	StatusApproved = "approved"
	StatusRejected = "rejected"
	StatusPaused   = "paused"
)

var (
	countryCode  = regexp.MustCompile(`^[A-Z]{2}$`)
	currencyCode = regexp.MustCompile(`^[A-Z]{3}$`)
)

// Advertiser is a business account.
type Advertiser struct {
	ID           uuid.UUID
	Name         string
	Category     string
	Country      string
	AccountID    uuid.UUID
	KYBStatus    string
	KYBNote      string
	KYBDecidedAt *time.Time
	CreatedAt    time.Time
	// LicenceNumber is the regulator's licence number (financial services).
	LicenceNumber string
}

// NewAdvertiser is the input to CreateAdvertiser.
type NewAdvertiser struct {
	Name, Category, Country string
	AccountID               uuid.UUID
	LicenceNumber           string
}

// Campaign promotes one video.
type Campaign struct {
	ID           uuid.UUID
	AdvertiserID uuid.UUID
	Name         string
	Format       string
	VideoID      uuid.UUID
	LandingURL   string
	Countries    []string
	MinAge       int
	Currency     string
	BudgetMinor  int64
	StartsOn     time.Time
	EndsOn       time.Time
	Status       string
	ReviewReason string
	ReviewNote   string
	ReviewedAt   *time.Time
	CreatedAt    time.Time
	ExcludedTags []string
	// ReservedMinor is budget committed on the ledger; SpentMinor is budget
	// recognised as ad revenue (ADR 0019 "Billing and categories").
	ReservedMinor int64
	SpentMinor    int64
}

// NewCampaign is the input to CreateCampaign.
type NewCampaign struct {
	AdvertiserID     uuid.UUID
	Name, Format     string
	VideoID          uuid.UUID
	LandingURL       string
	Countries        []string
	MinAge           int
	Currency         string
	BudgetMinor      int64
	StartsOn, EndsOn time.Time
	// ExcludedTags are hashtags (without #) the ad must not appear next to.
	ExcludedTags []string
}

// Review is a decision on a campaign: approve, reject (with a reason) or
// pause an approved campaign.
type Review struct {
	Decision string // approve, reject, pause
	Reason   string
	Note     string
}

// Stats are the ads ops overview figures.
type Stats struct {
	InReview         int64
	OldestInReview   *time.Time
	Reviewed30d      int64
	Rejected30d      int64
	TopRejectReasons []ReasonCount
	KYBPending       int64
	OldestKYBPending *time.Time
	Running          int64
}

// ReasonCount is a reject reason and how often it was used.
type ReasonCount struct {
	Reason string
	Count  int64
}

// Service is the ads module's public interface. Ads ops methods need the ads
// role and a recent MFA sign-in.
type Service interface {
	CreateAdvertiser(ctx context.Context, in NewAdvertiser) (Advertiser, error)
	Advertisers(ctx context.Context, kyb string, after *httpx.Cursor, limit int) (httpx.Page[Advertiser], error)
	Advertiser(ctx context.Context, id uuid.UUID) (Advertiser, error)
	DecideKYB(ctx context.Context, id uuid.UUID, status, note string) (Advertiser, error)
	CreateCampaign(ctx context.Context, in NewCampaign) (Campaign, error)
	// Campaigns lists campaigns, newest first; the in_review queue is
	// oldest first.
	Campaigns(ctx context.Context, status string, advertiser *uuid.UUID, after *httpx.Cursor, limit int) (httpx.Page[Campaign], error)
	Campaign(ctx context.Context, id uuid.UUID) (Campaign, error)
	ReviewCampaign(ctx context.Context, id uuid.UUID, r Review) (Campaign, error)
	Stats(ctx context.Context, now time.Time) (Stats, error)

	// Billing (ads or finance role): money per currency.
	Billing(ctx context.Context, advertiserID uuid.UUID) (Billing, error)
	// TopUp records a bank transfer received (finance role).
	TopUp(ctx context.Context, advertiserID uuid.UUID, currency string, amount int64, bankReference string) (TopUp, error)
	// RequestCreditLimit sets a credit line, applied once a second finance
	// user approves it (finance role).
	RequestCreditLimit(ctx context.Context, advertiserID uuid.UUID, currency string, limit int64) (CreditLimitRequest, error)
	ApproveCreditLimit(ctx context.Context, requestID uuid.UUID) (CreditLimitRequest, error)
	CreditLimitRequests(ctx context.Context, status string, after *httpx.Cursor, limit int) (httpx.Page[CreditLimitRequest], error)

	SelfService
}

// Option configures the service.
type Option func(*service)

// WithAlcoholBlockedCountries refuses alcohol campaigns aimed at these
// countries (ISO 3166-1 alpha-2), the list legal confirms (ADR 0033).
func WithAlcoholBlockedCountries(codes []string) Option {
	return func(s *service) { s.alcoholBlocked = codes }
}

// New returns the PostgreSQL-backed service.
func New(pool *pgxpool.Pool, videos content.Service, people users.Service, stepUp authz.StepUpPolicy, opts ...Option) Service {
	s := &service{pool: pool, q: store.New(pool), videos: videos, users: people, stepUp: stepUp}
	for _, o := range opts {
		o(s)
	}
	return s
}

type service struct {
	pool   *pgxpool.Pool
	q      *store.Queries
	videos content.Service
	users  users.Service
	stepUp authz.StepUpPolicy
	// alcoholBlocked: countries where alcohol ads are not allowed.
	alcoholBlocked []string
}

func (s *service) authorize(ctx context.Context) (authz.Principal, error) {
	p, err := authz.RequireRole(ctx, authz.RoleAds)
	if err != nil {
		return p, err
	}
	return p, s.stepUp.Check(p)
}

func toAdvertiser(a store.AdsAdvertiser) Advertiser {
	return Advertiser{ID: a.ID, Name: a.Name, Category: a.Category, Country: a.Country, AccountID: a.AccountID, KYBStatus: a.KybStatus, LicenceNumber: a.LicenceNumber,
		KYBNote: a.KybNote, KYBDecidedAt: a.KybDecidedAt, CreatedAt: a.CreatedAt}
}

func toCampaign(c store.AdsCampaign) Campaign {
	return Campaign{ID: c.ID, AdvertiserID: c.AdvertiserID, Name: c.Name, Format: c.Format, VideoID: c.VideoID, LandingURL: c.LandingUrl,
		Countries: c.Countries, MinAge: int(c.MinAge), Currency: c.Currency, BudgetMinor: c.BudgetMinor, StartsOn: c.StartsOn.Time,
		EndsOn: c.EndsOn.Time, Status: c.Status, ReviewReason: c.ReviewReason, ReviewNote: c.ReviewNote, ReviewedAt: c.ReviewedAt,
		CreatedAt: c.CreatedAt, ExcludedTags: c.ExcludedTags, ReservedMinor: c.ReservedMinor, SpentMinor: c.SpentMinor}
}

func cursorOf[T any](at func(T) (time.Time, uuid.UUID)) func(T) httpx.Cursor {
	return func(v T) httpx.Cursor { t, id := at(v); return httpx.Cursor{At: t, ID: id} }
}

func (s *service) CreateAdvertiser(ctx context.Context, in NewAdvertiser) (Advertiser, error) {
	p, err := s.authorize(ctx)
	if err != nil {
		return Advertiser{}, err
	}
	return s.createAdvertiser(ctx, p.UserID, in)
}

// createAdvertiser validates and stores an advertiser; actor is ads ops or,
// for self-service, the account itself (ADR 0044).
func (s *service) createAdvertiser(ctx context.Context, actor uuid.UUID, in NewAdvertiser) (Advertiser, error) {
	in.Name = strings.TrimSpace(in.Name)
	var fields []httpx.FieldError
	if in.Name == "" || utf8.RuneCountInString(in.Name) > 80 {
		fields = append(fields, httpx.FieldError{Field: "name", Message: "must be 1 to 80 characters"})
	}
	in.LicenceNumber = strings.TrimSpace(in.LicenceNumber)
	switch {
	case slices.Contains(BannedCategories, in.Category):
		// Checked below, after field errors, so the refusal is a 422.
	case !slices.Contains(Categories, in.Category):
		fields = append(fields, httpx.FieldError{Field: "category", Message: "unknown category"})
	case slices.Contains(LicenceCategories, in.Category) && in.LicenceNumber == "":
		fields = append(fields, httpx.FieldError{Field: "licence_number", Message: "is required for financial services"})
	}
	if utf8.RuneCountInString(in.LicenceNumber) > 60 {
		fields = append(fields, httpx.FieldError{Field: "licence_number", Message: "must be at most 60 characters"})
	}
	if !countryCode.MatchString(in.Country) {
		fields = append(fields, httpx.FieldError{Field: "country", Message: "must be an ISO 3166-1 alpha-2 code"})
	}
	if len(fields) > 0 {
		return Advertiser{}, httpx.Validation("", fields...)
	}
	if slices.Contains(BannedCategories, in.Category) {
		return Advertiser{}, httpx.Unprocessable("banned-category", "Category not allowed",
			"Loop does not advertise gambling, crypto, weapons, adult content, tobacco or vaping")
	}
	if _, err := s.users.Get(ctx, in.AccountID); err != nil {
		if httpx.IsStatus(err, 404) {
			return Advertiser{}, httpx.Unprocessable("unknown-account", "Unknown account", "account_id is not a Loop account")
		}
		return Advertiser{}, err
	}
	var out Advertiser
	err := db.InTx(ctx, s.pool, func(tx pgx.Tx) error {
		a, err := s.q.WithTx(tx).InsertAdvertiser(ctx, store.InsertAdvertiserParams{ID: uuid.New(), Name: in.Name, Category: in.Category,
			Country: in.Country, AccountID: in.AccountID, LicenceNumber: in.LicenceNumber, CreatedBy: actor})
		if errors.Is(err, pgx.ErrNoRows) {
			return httpx.Conflict("this account already belongs to an advertiser")
		}
		if err != nil {
			return err
		}
		if err := audit.Record(ctx, tx, audit.Entry{ActorID: actor, Action: "advertiser.created", SubjectType: "advertiser", SubjectID: a.ID,
			Details: map[string]any{"name": a.Name, "account_id": a.AccountID.String()}}); err != nil {
			return err
		}
		out = toAdvertiser(a)
		return nil
	})
	return out, err
}

func (s *service) Advertisers(ctx context.Context, kyb string, after *httpx.Cursor, limit int) (httpx.Page[Advertiser], error) {
	if _, err := s.authorizeRead(ctx); err != nil {
		return httpx.Page[Advertiser]{}, err
	}
	arg := store.ListAdvertisersParams{RowLimit: httpx.RowLimit(limit)}
	if kyb != "" {
		if kyb != KYBPending && kyb != KYBVerified && kyb != KYBRejected {
			return httpx.Page[Advertiser]{}, httpx.Validation("", httpx.FieldError{Field: "kyb_status", Message: "must be pending, verified or rejected"})
		}
		arg.KybStatus = &kyb
	}
	if after != nil {
		arg.AfterAt = &after.At
		arg.AfterID = uuid.NullUUID{UUID: after.ID, Valid: true}
	}
	rows, err := s.q.ListAdvertisers(ctx, arg)
	if err != nil {
		return httpx.Page[Advertiser]{}, err
	}
	out := make([]Advertiser, len(rows))
	for i, r := range rows {
		out[i] = toAdvertiser(r)
	}
	return httpx.BuildPage(out, limit, cursorOf(func(a Advertiser) (time.Time, uuid.UUID) { return a.CreatedAt, a.ID })), nil
}

func (s *service) Advertiser(ctx context.Context, id uuid.UUID) (Advertiser, error) {
	if _, err := s.authorizeRead(ctx); err != nil {
		return Advertiser{}, err
	}
	a, err := s.q.GetAdvertiser(ctx, id)
	if errors.Is(err, pgx.ErrNoRows) {
		return Advertiser{}, httpx.NotFound("")
	}
	if err != nil {
		return Advertiser{}, err
	}
	return toAdvertiser(a), nil
}

func (s *service) DecideKYB(ctx context.Context, id uuid.UUID, status, note string) (Advertiser, error) {
	p, err := s.authorize(ctx)
	if err != nil {
		return Advertiser{}, err
	}
	note = strings.TrimSpace(note)
	if status != KYBVerified && status != KYBRejected {
		return Advertiser{}, httpx.Validation("", httpx.FieldError{Field: "status", Message: "must be verified or rejected"})
	}
	if utf8.RuneCountInString(note) > 500 {
		return Advertiser{}, httpx.Validation("", httpx.FieldError{Field: "note", Message: "must be at most 500 characters"})
	}
	var out Advertiser
	err = db.InTx(ctx, s.pool, func(tx pgx.Tx) error {
		q := s.q.WithTx(tx)
		a, err := q.GetAdvertiserForUpdate(ctx, id)
		if errors.Is(err, pgx.ErrNoRows) {
			return httpx.NotFound("")
		}
		if err != nil {
			return err
		}
		if a.KybStatus == status {
			out = toAdvertiser(a) // same decision again
			return nil
		}
		a, err = q.DecideKYB(ctx, store.DecideKYBParams{ID: id, KybStatus: status, KybNote: note, DecidedBy: uuid.NullUUID{UUID: p.UserID, Valid: true}})
		if err != nil {
			return err
		}
		if err := audit.Record(ctx, tx, audit.Entry{ActorID: p.UserID, Action: "advertiser.kyb_decided", SubjectType: "advertiser", SubjectID: id,
			Details: map[string]any{"status": status}}); err != nil {
			return err
		}
		out = toAdvertiser(a)
		return nil
	})
	return out, err
}

func date(t time.Time) pgtype.Date { return pgtype.Date{Time: t, Valid: true} }

// today is the start of the current UTC day.
func today() time.Time {
	n := time.Now().UTC()
	return time.Date(n.Year(), n.Month(), n.Day(), 0, 0, 0, 0, time.UTC)
}

func (s *service) CreateCampaign(ctx context.Context, in NewCampaign) (Campaign, error) {
	p, err := s.authorize(ctx)
	if err != nil {
		return Campaign{}, err
	}
	return s.createCampaign(ctx, p.UserID, in)
}

// createCampaign validates and stores a campaign for review; actor is ads
// ops or the advertiser's own account (ADR 0044).
func (s *service) createCampaign(ctx context.Context, actor uuid.UUID, in NewCampaign) (Campaign, error) {
	in.Name = strings.TrimSpace(in.Name)
	var fields []httpx.FieldError
	bad := func(f, m string) { fields = append(fields, httpx.FieldError{Field: f, Message: m}) }
	if in.Name == "" || utf8.RuneCountInString(in.Name) > 80 {
		bad("name", "must be 1 to 80 characters")
	}
	if !slices.Contains(Formats, in.Format) {
		bad("format", "must be spark or in_feed")
	}
	if u, err := url.Parse(in.LandingURL); err != nil || u.Scheme != "https" || u.Host == "" || len(in.LandingURL) > 500 || u.User != nil {
		bad("landing_url", "must be an https URL of at most 500 characters")
	}
	if len(in.Countries) == 0 || len(in.Countries) > 50 {
		bad("countries", "must list 1 to 50 countries")
	}
	for _, c := range in.Countries {
		if !countryCode.MatchString(c) {
			bad("countries", "must be ISO 3166-1 alpha-2 codes")
			break
		}
	}
	if in.MinAge == 0 {
		in.MinAge = 18
	}
	if in.MinAge < 18 || in.MinAge > 99 {
		bad("min_age", "must be 18 to 99: ads never target minors")
	}
	if !currencyCode.MatchString(in.Currency) {
		bad("budget.currency", "must be an ISO 4217 code")
	}
	if in.BudgetMinor < 1 {
		bad("budget.minor_units", "must be at least 1")
	}
	if in.StartsOn.IsZero() || in.EndsOn.Before(in.StartsOn) {
		bad("ends_on", "must be on or after starts_on")
	}
	if len(in.ExcludedTags) > MaxExcluded {
		bad("excluded_tags", "must list at most 20 hashtags")
	}
	for i, t := range in.ExcludedTags {
		t = strings.ToLower(strings.TrimPrefix(strings.TrimSpace(t), "#"))
		if !tagWord.MatchString(t) {
			bad("excluded_tags", "must be hashtags of letters, digits and _")
			break
		}
		in.ExcludedTags[i] = t
	}
	if len(fields) > 0 {
		return Campaign{}, httpx.Validation("", fields...)
	}
	if in.ExcludedTags == nil {
		in.ExcludedTags = []string{}
	}
	slices.Sort(in.ExcludedTags)
	in.ExcludedTags = slices.Compact(in.ExcludedTags)
	slices.Sort(in.Countries)
	in.Countries = slices.Compact(in.Countries)
	adv, err := s.q.GetAdvertiser(ctx, in.AdvertiserID)
	if errors.Is(err, pgx.ErrNoRows) {
		return Campaign{}, httpx.Unprocessable("unknown-advertiser", "Unknown advertiser", "advertiser_id does not exist")
	}
	if err != nil {
		return Campaign{}, err
	}
	if adv.Category == "alcohol" {
		for _, c := range in.Countries {
			if slices.Contains(s.alcoholBlocked, c) {
				return Campaign{}, httpx.Unprocessable("restricted-category", "Alcohol ads not allowed there",
					"alcohol may not be advertised in "+c)
			}
		}
	}
	v, err := s.videos.Get(ctx, in.VideoID)
	if err != nil && !httpx.IsStatus(err, 404) {
		return Campaign{}, err
	}
	// Only the advertiser's own published videos for everyone can be
	// promoted (ADR 0045).
	if err != nil || v.State != content.StatePublished || v.CreatorID != adv.AccountID || v.Options.Audience != content.AudienceEveryone {
		return Campaign{}, httpx.Unprocessable("video-not-promotable", "Video can't be promoted",
			"the video must be published for everyone by the advertiser's own Loop account")
	}
	var out Campaign
	err = db.InTx(ctx, s.pool, func(tx pgx.Tx) error {
		c, err := s.q.WithTx(tx).InsertCampaign(ctx, store.InsertCampaignParams{ID: uuid.New(), AdvertiserID: adv.ID, Name: in.Name,
			Format: in.Format, VideoID: in.VideoID, LandingUrl: in.LandingURL, Countries: in.Countries, MinAge: int16(in.MinAge), // #nosec G115 -- checked 18..99 above
			Currency: in.Currency, BudgetMinor: in.BudgetMinor, StartsOn: date(in.StartsOn), EndsOn: date(in.EndsOn), CreatedBy: actor,
			ExcludedTags: in.ExcludedTags})
		if err != nil {
			return err
		}
		if err := audit.Record(ctx, tx, audit.Entry{ActorID: actor, Action: "campaign.created", SubjectType: "campaign", SubjectID: c.ID,
			Details: map[string]any{"advertiser_id": adv.ID.String(), "currency": c.Currency, "budget_minor": c.BudgetMinor}}); err != nil {
			return err
		}
		out = toCampaign(c)
		return nil
	})
	return out, err
}

func (s *service) Campaigns(ctx context.Context, status string, advertiser *uuid.UUID, after *httpx.Cursor, limit int) (httpx.Page[Campaign], error) {
	if _, err := s.authorize(ctx); err != nil {
		return httpx.Page[Campaign]{}, err
	}
	return s.campaigns(ctx, status, advertiser, after, limit)
}

func (s *service) campaigns(ctx context.Context, status string, advertiser *uuid.UUID, after *httpx.Cursor, limit int) (httpx.Page[Campaign], error) {
	arg := store.ListCampaignsParams{RowLimit: httpx.RowLimit(limit), OldestFirst: status == StatusInReview}
	if status != "" {
		if !slices.Contains([]string{StatusInReview, StatusApproved, StatusRejected, StatusPaused}, status) {
			return httpx.Page[Campaign]{}, httpx.Validation("", httpx.FieldError{Field: "status", Message: "must be in_review, approved, rejected or paused"})
		}
		arg.Status = &status
	}
	if advertiser != nil {
		arg.AdvertiserID = uuid.NullUUID{UUID: *advertiser, Valid: true}
	}
	if after != nil {
		arg.AfterAt = &after.At
		arg.AfterID = uuid.NullUUID{UUID: after.ID, Valid: true}
	}
	rows, err := s.q.ListCampaigns(ctx, arg)
	if err != nil {
		return httpx.Page[Campaign]{}, err
	}
	out := make([]Campaign, len(rows))
	for i, r := range rows {
		out[i] = toCampaign(r)
	}
	return httpx.BuildPage(out, limit, cursorOf(func(c Campaign) (time.Time, uuid.UUID) { return c.CreatedAt, c.ID })), nil
}

func (s *service) Campaign(ctx context.Context, id uuid.UUID) (Campaign, error) {
	if _, err := s.authorize(ctx); err != nil {
		return Campaign{}, err
	}
	c, err := s.q.GetCampaign(ctx, id)
	if errors.Is(err, pgx.ErrNoRows) {
		return Campaign{}, httpx.NotFound("")
	}
	if err != nil {
		return Campaign{}, err
	}
	return toCampaign(c), nil
}

func (s *service) ReviewCampaign(ctx context.Context, id uuid.UUID, r Review) (Campaign, error) {
	p, err := s.authorize(ctx)
	if err != nil {
		return Campaign{}, err
	}
	r.Note = strings.TrimSpace(r.Note)
	next := map[string]string{"approve": StatusApproved, "reject": StatusRejected, "pause": StatusPaused}[r.Decision]
	switch {
	case next == "":
		return Campaign{}, httpx.Validation("", httpx.FieldError{Field: "decision", Message: "must be approve, reject or pause"})
	case r.Decision == "reject" && !slices.Contains(RejectReasons, r.Reason):
		return Campaign{}, httpx.Validation("", httpx.FieldError{Field: "reason", Message: "a rejection needs a known reason"})
	case r.Decision != "reject" && r.Reason != "":
		return Campaign{}, httpx.Validation("", httpx.FieldError{Field: "reason", Message: "only a rejection has a reason"})
	case utf8.RuneCountInString(r.Note) > 500:
		return Campaign{}, httpx.Validation("", httpx.FieldError{Field: "note", Message: "must be at most 500 characters"})
	}
	var out Campaign
	err = db.InTx(ctx, s.pool, func(tx pgx.Tx) error {
		q := s.q.WithTx(tx)
		c, err := q.GetCampaignForUpdate(ctx, id)
		if errors.Is(err, pgx.ErrNoRows) {
			return httpx.NotFound("")
		}
		if err != nil {
			return err
		}
		if c.Status == next {
			out = toCampaign(c) // same decision again
			return nil
		}
		allowed := (c.Status == StatusInReview && next != StatusPaused) || (c.Status == StatusApproved && next == StatusPaused) ||
			(c.Status == StatusPaused && next != StatusPaused)
		if !allowed {
			return httpx.Conflict("a " + c.Status + " campaign cannot be changed this way")
		}
		if next == StatusApproved {
			a, err := q.GetAdvertiser(ctx, c.AdvertiserID)
			if err != nil {
				return err
			}
			if a.KybStatus != KYBVerified {
				return httpx.Unprocessable("advertiser-not-verified", "Advertiser not verified", "verify the advertiser (KYB) before approving its campaigns")
			}
		}
		// Money: approving reserves the unspent budget; pausing recognises
		// what the days so far earned and returns the rest.
		switch next {
		case StatusApproved:
			if err := reserve(ctx, tx, q, c, p.UserID); err != nil {
				return err
			}
		case StatusPaused:
			if err := settle(ctx, tx, q, c, today(), true, p.UserID); err != nil {
				return err
			}
		}
		c, err = q.ReviewCampaign(ctx, store.ReviewCampaignParams{ID: id, Status: next, ReviewReason: r.Reason, ReviewNote: r.Note,
			ReviewedBy: uuid.NullUUID{UUID: p.UserID, Valid: true}})
		if err != nil {
			return err
		}
		if err := audit.Record(ctx, tx, audit.Entry{ActorID: p.UserID, Action: "campaign.reviewed", SubjectType: "campaign", SubjectID: id,
			Details: map[string]any{"status": next, "reason": r.Reason}}); err != nil {
			return err
		}
		out = toCampaign(c)
		return nil
	})
	return out, err
}

func (s *service) Stats(ctx context.Context, now time.Time) (Stats, error) {
	if _, err := s.authorize(ctx); err != nil {
		return Stats{}, err
	}
	since := now.Add(-30 * 24 * time.Hour)
	r, err := s.q.AdsStats(ctx, store.AdsStatsParams{Since: &since, Today: date(now.UTC().Truncate(24 * time.Hour))})
	if err != nil {
		return Stats{}, err
	}
	out := Stats{InReview: r.InReview, Reviewed30d: r.Reviewed30d, Rejected30d: r.Rejected30d, KYBPending: r.KybPending, Running: r.Running}
	if r.OldestInReview.Unix() != 0 { // epoch: nothing waiting
		t := r.OldestInReview
		out.OldestInReview = &t
	}
	if r.OldestKybPending.Unix() != 0 {
		t := r.OldestKybPending
		out.OldestKYBPending = &t
	}
	reasons, err := s.q.TopRejectReasons(ctx, &since)
	if err != nil {
		return Stats{}, err
	}
	for _, x := range reasons {
		out.TopRejectReasons = append(out.TopRejectReasons, ReasonCount{Reason: x.ReviewReason, Count: x.N})
	}
	return out, nil
}
