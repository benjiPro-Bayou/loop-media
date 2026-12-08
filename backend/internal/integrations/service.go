// Package integrations owns connector instances and their versions. A
// version's secrets are Vault references only; secret values never reach
// this module or its tables.
package integrations

import (
	"context"
	"encoding/json"
	"errors"
	"net/url"
	"regexp"
	"sort"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/benjipro-bayou/loop-media/backend/internal/audit"
	"github.com/benjipro-bayou/loop-media/backend/internal/integrations/store"
	"github.com/benjipro-bayou/loop-media/backend/internal/platform/authz"
	"github.com/benjipro-bayou/loop-media/backend/internal/platform/db"
	"github.com/benjipro-bayou/loop-media/backend/internal/platform/httpx"
)

// Kinds of connector.
var Kinds = map[string]bool{"bank": true, "mobile_money": true, "sms": true, "kyc": true}

// Connector is a configured connector instance.
type Connector struct {
	ID            uuid.UUID
	Name          string
	Kind          string
	ActiveVersion *int
	CreatedAt     time.Time
}

// Version is one saved configuration of a connector.
type Version struct {
	ID          uuid.UUID
	ConnectorID uuid.UUID
	Number      int
	State       string
	BaseURL     string
	Settings    map[string]any
	SecretRefs  map[string]string
	CreatedBy   uuid.UUID
	CreatedAt   time.Time
}

// VersionInput is the input to Service.CreateVersion.
type VersionInput struct {
	BaseURL    string
	Settings   map[string]any
	SecretRefs map[string]string
}

// Service is the integrations module's public interface.
type Service interface {
	List(ctx context.Context, after *httpx.Cursor, limit int) (httpx.Page[Connector], error)
	Create(ctx context.Context, name, kind string) (Connector, error)
	CreateVersion(ctx context.Context, connectorID uuid.UUID, in VersionInput) (Version, error)
}

// New returns the PostgreSQL-backed service.
func New(pool *pgxpool.Pool) Service { return &service{pool: pool, q: store.New(pool)} }

type service struct {
	pool *pgxpool.Pool
	q    *store.Queries
}

var (
	secretLikeKey = regexp.MustCompile(`(?i)(pass|secret|token|credential|private|api[_-]?key|client[_-]?key)`)
	vaultRef      = regexp.MustCompile(`^vault:[a-z0-9/_-]+#[a-z0-9_]+$`)
)

// ValidateVersion checks a version input. Settings must not carry
// secret-looking keys; secrets must be Vault references.
func ValidateVersion(in VersionInput) error {
	var fe []httpx.FieldError
	if u, err := url.Parse(in.BaseURL); err != nil || u.Scheme != "https" || u.Host == "" {
		fe = append(fe, httpx.FieldError{Field: "base_url", Message: "must be an https URL"})
	}
	keys := make([]string, 0, len(in.Settings))
	for k := range in.Settings {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		if secretLikeKey.MatchString(k) {
			fe = append(fe, httpx.FieldError{Field: "settings." + k, Message: "looks like a secret; put it in Vault and use secret_refs"})
		}
	}
	refs := make([]string, 0, len(in.SecretRefs))
	for k := range in.SecretRefs {
		refs = append(refs, k)
	}
	sort.Strings(refs)
	for _, k := range refs {
		if !vaultRef.MatchString(in.SecretRefs[k]) {
			fe = append(fe, httpx.FieldError{Field: "secret_refs." + k, Message: "must be a Vault reference vault:<path>#<key>"})
		}
	}
	if len(fe) > 0 {
		return httpx.Validation("", fe...)
	}
	return nil
}

func toConnector(c store.IntegrationsConnector) Connector {
	out := Connector{ID: c.ID, Name: c.Name, Kind: string(c.Kind), CreatedAt: c.CreatedAt}
	if c.ActiveVersion.Valid {
		v := int(c.ActiveVersion.Int32)
		out.ActiveVersion = &v
	}
	return out
}

func (s *service) List(ctx context.Context, after *httpx.Cursor, limit int) (httpx.Page[Connector], error) {
	if _, err := authz.RequireRole(ctx, authz.RoleAdmin); err != nil {
		return httpx.Page[Connector]{}, err
	}
	arg := store.ListConnectorsParams{RowLimit: httpx.RowLimit(limit)}
	if after != nil {
		arg.AfterAt = &after.At
		arg.AfterID = uuid.NullUUID{UUID: after.ID, Valid: true}
	}
	rows, err := s.q.ListConnectors(ctx, arg)
	if err != nil {
		return httpx.Page[Connector]{}, err
	}
	cs := make([]Connector, len(rows))
	for i, r := range rows {
		cs[i] = toConnector(r)
	}
	return httpx.BuildPage(cs, limit, func(c Connector) httpx.Cursor { return httpx.Cursor{At: c.CreatedAt, ID: c.ID} }), nil
}

func (s *service) Create(ctx context.Context, name, kind string) (Connector, error) {
	p, err := authz.RequireRole(ctx, authz.RoleAdmin)
	if err != nil {
		return Connector{}, err
	}
	if !Kinds[kind] {
		return Connector{}, httpx.Validation("", httpx.FieldError{Field: "kind", Message: "is not a known connector kind"})
	}
	var out Connector
	err = db.InTx(ctx, s.pool, func(tx pgx.Tx) error {
		c, err := s.q.WithTx(tx).InsertConnector(ctx, store.InsertConnectorParams{
			ID: uuid.New(), Name: name, Kind: store.IntegrationsConnectorKind(kind), CreatedBy: p.UserID,
		})
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == "23505" {
			return httpx.Conflict("a connector with this name already exists")
		}
		if err != nil {
			return err
		}
		if err := audit.Record(ctx, tx, audit.Entry{
			ActorID: p.UserID, Action: audit.ActionConnectorCreated, SubjectType: "connector", SubjectID: c.ID,
			Details: map[string]any{"name": c.Name, "kind": c.Kind},
		}); err != nil {
			return err
		}
		out = toConnector(c)
		return nil
	})
	return out, err
}

func (s *service) CreateVersion(ctx context.Context, connectorID uuid.UUID, in VersionInput) (Version, error) {
	p, err := authz.RequireRole(ctx, authz.RoleAdmin)
	if err != nil {
		return Version{}, err
	}
	if err := ValidateVersion(in); err != nil {
		return Version{}, err
	}
	settings, err := json.Marshal(in.Settings)
	if err != nil {
		return Version{}, err
	}
	refs, err := json.Marshal(in.SecretRefs)
	if err != nil {
		return Version{}, err
	}
	var out Version
	err = db.InTx(ctx, s.pool, func(tx pgx.Tx) error {
		q := s.q.WithTx(tx)
		if _, err := q.LockConnector(ctx, connectorID); errors.Is(err, pgx.ErrNoRows) {
			return httpx.NotFound("")
		} else if err != nil {
			return err
		}
		n, err := q.NextVersionNumber(ctx, connectorID)
		if err != nil {
			return err
		}
		v, err := q.InsertConnectorVersion(ctx, store.InsertConnectorVersionParams{
			ID: uuid.New(), ConnectorID: connectorID, Number: n, BaseUrl: in.BaseURL,
			Settings: settings, SecretRefs: refs, CreatedBy: p.UserID,
		})
		if err != nil {
			return err
		}
		// Secret references are Vault paths, not secret values, so they are
		// safe to record and let an auditor see which secrets a version uses.
		if err := audit.Record(ctx, tx, audit.Entry{
			ActorID: p.UserID, Action: audit.ActionConnectorVersionCreated, SubjectType: "connector", SubjectID: connectorID,
			Details: map[string]any{"version_id": v.ID, "number": v.Number, "base_url": v.BaseUrl, "secret_refs": in.SecretRefs},
		}); err != nil {
			return err
		}
		out = Version{ID: v.ID, ConnectorID: v.ConnectorID, Number: int(v.Number), State: string(v.State),
			BaseURL: v.BaseUrl, Settings: in.Settings, SecretRefs: in.SecretRefs, CreatedBy: v.CreatedBy, CreatedAt: v.CreatedAt}
		return nil
	})
	return out, err
}
