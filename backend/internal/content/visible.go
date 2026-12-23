package content

import (
	"context"
	"slices"

	"github.com/google/uuid"

	"github.com/benjipro-bayou/loop-media/backend/internal/platform/authz"
)

// HiddenFunc returns those of owners whose videos viewer may not see:
// private accounts the viewer does not follow (ADR 0063).
type HiddenFunc func(ctx context.Context, viewer uuid.UUID, owners []uuid.UUID) ([]uuid.UUID, error)

// Visible leaves out videos of private accounts the caller does not
// follow. Moderators see everything.
func (s *service) Visible(ctx context.Context, vs []Video) ([]Video, error) {
	p, err := authz.FromContext(ctx)
	if err != nil {
		return nil, err
	}
	if s.cfg.Hidden == nil || p.HasRole(authz.RoleModerator) {
		return vs, nil
	}
	var owners []uuid.UUID
	for _, v := range vs {
		if v.CreatorID != p.UserID && !slices.Contains(owners, v.CreatorID) {
			owners = append(owners, v.CreatorID)
		}
	}
	if len(owners) == 0 {
		return vs, nil
	}
	hidden, err := s.cfg.Hidden(ctx, p.UserID, owners)
	if err != nil || len(hidden) == 0 {
		return vs, err
	}
	out := make([]Video, 0, len(vs))
	for _, v := range vs {
		if !slices.Contains(hidden, v.CreatorID) {
			out = append(out, v)
		}
	}
	return out, nil
}
