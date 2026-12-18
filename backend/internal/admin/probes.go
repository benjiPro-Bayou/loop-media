package admin

import (
	"context"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

// Probes core-api runs on the platform schema for the health panel.

// OutboxLag is how old the oldest unsent event may be before the event
// relay counts as degraded.
const OutboxLag = time.Minute

// DatabaseProbe checks PostgreSQL.
func DatabaseProbe(pool *pgxpool.Pool) Probe {
	return Probe{Name: "database", Check: func(ctx context.Context) (string, bool, error) {
		if err := pool.Ping(ctx); err != nil {
			return "", false, err
		}
		st := pool.Stat()
		return fmt.Sprintf("%d of %d connections in use", st.AcquiredConns(), st.MaxConns()), false, nil
	}}
}

// OutboxProbe checks that events leave the outbox.
func OutboxProbe(pool *pgxpool.Pool) Probe {
	return Probe{Name: "event relay", Check: func(ctx context.Context) (string, bool, error) {
		var n int64
		var oldest *time.Time
		if err := pool.QueryRow(ctx, `SELECT count(*), min(created_at) FROM platform.outbox WHERE sent_at IS NULL`).Scan(&n, &oldest); err != nil {
			return "", false, err
		}
		if n == 0 || oldest == nil {
			return "no events waiting", false, nil
		}
		age := time.Since(*oldest).Round(time.Second)
		return fmt.Sprintf("%d events waiting, oldest %s", n, age), age > OutboxLag, nil
	}}
}

// DeadLetterProbe counts events consumers gave up on.
func DeadLetterProbe(pool *pgxpool.Pool) Probe {
	return Probe{Name: "dead letters", Check: func(ctx context.Context) (string, bool, error) {
		var n int64
		if err := pool.QueryRow(ctx, `SELECT count(*) FROM platform.dead_letters WHERE status = 'open'`).Scan(&n); err != nil {
			return "", false, err
		}
		if n == 0 {
			return "none open", false, nil
		}
		return fmt.Sprintf("%d open", n), true, nil
	}}
}
