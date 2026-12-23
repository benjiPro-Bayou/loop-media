// Package erasure closes accounts (ADR 0066): it hides one its owner
// deactivates or deletes, erases a deleted one after 30 days in every
// module and in Keycloak, and exports a user's data. Each module deletes
// and exports its own tables; this package only calls them in order.
package erasure

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/benjipro-bayou/loop-media/backend/internal/analytics"
	"github.com/benjipro-bayou/loop-media/backend/internal/audit"
	"github.com/benjipro-bayou/loop-media/backend/internal/coins"
	"github.com/benjipro-bayou/loop-media/backend/internal/content"
	"github.com/benjipro-bayou/loop-media/backend/internal/helpdesk"
	"github.com/benjipro-bayou/loop-media/backend/internal/live"
	"github.com/benjipro-bayou/loop-media/backend/internal/messages"
	"github.com/benjipro-bayou/loop-media/backend/internal/moderation"
	"github.com/benjipro-bayou/loop-media/backend/internal/notifications"
	"github.com/benjipro-bayou/loop-media/backend/internal/platform/authz"
	"github.com/benjipro-bayou/loop-media/backend/internal/platform/db"
	"github.com/benjipro-bayou/loop-media/backend/internal/platform/httpx"
	"github.com/benjipro-bayou/loop-media/backend/internal/shop"
	"github.com/benjipro-bayou/loop-media/backend/internal/social"
	"github.com/benjipro-bayou/loop-media/backend/internal/users"
)

// Accounts deletes sign-in accounts. Deleting one that is gone is fine.
type Accounts interface {
	DeleteUser(ctx context.Context, id uuid.UUID) error
}

// Deps are what erasing needs outside the database; both may be nil in a
// setup without them.
type Deps struct {
	Accounts Accounts
	Photos   users.PhotoStore
}

// Service closes, reopens, erases and exports accounts.
type Service struct {
	Pool *pgxpool.Pool
	Deps Deps
}

// Lookup returns the closure of an account, or nil. No caller check.
func (s *Service) Lookup(ctx context.Context, user uuid.UUID) (*users.Closure, error) {
	return users.GetClosure(ctx, s.Pool, user)
}

// Closed says whether an account is closed.
func (s *Service) Closed(ctx context.Context, user uuid.UUID) (bool, error) {
	c, err := s.Lookup(ctx, user)
	return c != nil, err
}

// staffRoles hold powers that an administrator has to take back first.
var staffRoles = []string{authz.RoleStaff, authz.RoleAdmin, authz.RoleModerator, authz.RoleFinance, authz.RoleSupport, authz.RoleAds}

// Close deactivates the caller's account or asks for its deletion. Asking
// again changes nothing; the other kind replaces the first.
func (s *Service) Close(ctx context.Context, kind string) (users.Closure, error) {
	p, err := authz.FromContext(ctx)
	if err != nil {
		return users.Closure{}, err
	}
	for _, r := range staffRoles {
		if p.HasRole(r) {
			return users.Closure{}, httpx.Unprocessable("staff-account", "Staff account", "ask an administrator to remove your staff roles first")
		}
	}
	if on, err := live.OnAir(ctx, s.Pool, p.UserID); err != nil {
		return users.Closure{}, err
	} else if on {
		return users.Closure{}, httpx.Unprocessable("live-running", "You are LIVE", "end your LIVE first")
	}
	if n, err := shop.OpenOrders(ctx, s.Pool, p.UserID); err != nil {
		return users.Closure{}, err
	} else if n > 0 {
		return users.Closure{}, httpx.Unprocessable("open-orders", "Open orders", "finish or cancel your Shop orders first")
	}
	var out users.Closure
	err = db.InTx(ctx, s.Pool, func(tx pgx.Tx) error {
		if out, err = users.Close(ctx, tx, p.UserID, kind, time.Now()); err != nil {
			return err
		}
		if err := shop.SetAway(ctx, tx, p.UserID, true); err != nil {
			return err
		}
		return audit.Record(ctx, tx, audit.Entry{ActorID: p.UserID, Action: "account.closed", SubjectType: "user", SubjectID: p.UserID, Details: map[string]any{"kind": kind}})
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return out, httpx.NotFound("this account was deleted")
	}
	return out, err
}

// Reopen brings the caller's account back. An open account stays open.
func (s *Service) Reopen(ctx context.Context) error {
	p, err := authz.FromContext(ctx)
	if err != nil {
		return err
	}
	return db.InTx(ctx, s.Pool, func(tx pgx.Tx) error {
		was, err := users.Reopen(ctx, tx, p.UserID)
		if err != nil || !was {
			return err
		}
		if err := shop.SetAway(ctx, tx, p.UserID, false); err != nil {
			return err
		}
		return audit.Record(ctx, tx, audit.Entry{ActorID: p.UserID, Action: "account.reopened", SubjectType: "user", SubjectID: p.UserID})
	})
}

// Export gathers what Loop keeps about the caller, one part per module.
func (s *Service) Export(ctx context.Context) (map[string]any, error) {
	p, err := authz.FromContext(ctx)
	if err != nil {
		return nil, err
	}
	out := map[string]any{"exported_at": time.Now().UTC()}
	for _, part := range []struct {
		name string
		from func(context.Context, *pgxpool.Pool, uuid.UUID) ([]byte, error)
	}{
		{"account", users.Export}, {"posts", content.Export}, {"activity", social.Export}, {"messages", messages.Export},
		{"live", live.Export}, {"watch_history", analytics.Export}, {"coins", coins.Export}, {"shop", shop.Export},
		{"support", helpdesk.Export}, {"safety", moderation.Export},
	} {
		b, err := part.from(ctx, s.Pool, p.UserID)
		if err != nil {
			return nil, fmt.Errorf("export %s: %w", part.name, err)
		}
		out[part.name] = json.RawMessage(b)
	}
	return out, nil
}

// holdFor is how long an erasure waits before it is tried again when
// something still needs the data.
const holdFor = 24 * time.Hour

// Run erases the accounts that are due and returns how many. One that
// fails is tried again on the next run and does not stop the others.
func (s *Service) Run(ctx context.Context, now time.Time) (int, error) {
	due, err := users.DueForErasure(ctx, s.Pool, now, 100)
	if err != nil {
		return 0, err
	}
	n := 0
	var errs []error
	for _, id := range due {
		done, err := s.erase(ctx, id, now)
		if err != nil {
			errs = append(errs, fmt.Errorf("erase %s: %w", id, err))
		} else if done {
			n++
		}
	}
	return n, errors.Join(errs...)
}

func (s *Service) erase(ctx context.Context, user uuid.UUID, now time.Time) (bool, error) {
	orders, err := shop.OpenOrders(ctx, s.Pool, user)
	if err != nil {
		return false, err
	}
	done := false
	err = db.InTx(ctx, s.Pool, func(tx pgx.Tx) error {
		// From here on the owner cannot change their mind.
		if due, err := users.LockForErasure(ctx, tx, user, now); err != nil || !due {
			return err
		}
		held, err := moderation.SafetyHold(ctx, tx, user)
		if err != nil {
			return err
		}
		if held || orders > 0 {
			return users.PostponeErasure(ctx, tx, user, now.Add(holdFor))
		}
		for _, erase := range []func(context.Context, pgx.Tx, uuid.UUID) error{
			content.Erase, social.Erase, messages.Erase, notifications.Erase, live.Erase,
			analytics.Erase, helpdesk.Erase, moderation.Erase, shop.Erase,
		} {
			if err := erase(ctx, tx, user); err != nil {
				return err
			}
		}
		photo, err := users.Erase(ctx, tx, user)
		if err != nil {
			return err
		}
		if err := audit.Record(ctx, tx, audit.Entry{Action: "account.erased", SubjectType: "user", SubjectID: user}); err != nil {
			return err
		}
		// Last, because these cannot be rolled back. Both can be repeated.
		if photo != "" && s.Deps.Photos != nil {
			if err := s.Deps.Photos.Remove(ctx, photo); err != nil {
				return err
			}
		}
		if s.Deps.Accounts != nil {
			if err := s.Deps.Accounts.DeleteUser(ctx, user); err != nil {
				return err
			}
		}
		done = true
		return nil
	})
	return done && err == nil, err
}
