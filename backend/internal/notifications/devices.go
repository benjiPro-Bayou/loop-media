package notifications

import (
	"context"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/benjipro-bayou/loop-media/backend/internal/notifications/store"
	"github.com/benjipro-bayou/loop-media/backend/internal/platform/authz"
	"github.com/benjipro-bayou/loop-media/backend/internal/platform/httpx"
)

// MaxDevices is how many installs one user keeps for push (ADR 0031).
const MaxDevices = 10

// Push platforms.
const (
	PlatformAndroid = "android"
	PlatformIOS     = "ios"
)

func (s *service) RegisterDevice(ctx context.Context, deviceID uuid.UUID, token, platform string) error {
	p, err := authz.FromContext(ctx)
	if err != nil {
		return err
	}
	if token == "" || len(token) > 4096 || (platform != PlatformAndroid && platform != PlatformIOS) {
		return httpx.Validation("", httpx.FieldError{Field: "token", Message: "token and platform (android or ios) are required"})
	}
	return pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		q := store.New(tx)
		if err := q.ReleasePushToken(ctx, store.ReleasePushTokenParams{Token: token, ID: deviceID}); err != nil {
			return err
		}
		if err := q.UpsertPushDevice(ctx, store.UpsertPushDeviceParams{ID: deviceID, UserID: p.UserID, Token: token, Platform: platform}); err != nil {
			return err
		}
		return q.TrimPushDevices(ctx, store.TrimPushDevicesParams{Owner: p.UserID, Keep: MaxDevices})
	})
}

func (s *service) UnregisterDevice(ctx context.Context, deviceID uuid.UUID) error {
	p, err := authz.FromContext(ctx)
	if err != nil {
		return err
	}
	return s.q.DeletePushDevice(ctx, store.DeletePushDeviceParams{ID: deviceID, UserID: p.UserID})
}
