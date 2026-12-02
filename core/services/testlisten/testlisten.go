// Package testlisten gives tests a Postgres listener that is really listening: pgdriver's Listen sends LISTEN without
// waiting for Postgres, so a notification sent right after it can be lost.
package testlisten

import (
	"context"
	"testing"
	"time"

	"github.com/uptrace/bun"
	"github.com/uptrace/bun/driver/pgdriver"
)

// ready is the channel the listener is checked on, apart from the test's.
const ready = "testlisten_ready"

// Listen listens to channels and returns their notifications once Postgres delivers them: it notifies ready until one
// comes back. The listener closes at the end of the test.
func Listen(t *testing.T, ctx context.Context, db *bun.DB, channels ...string) <-chan pgdriver.Notification {
	t.Helper()
	listener := pgdriver.NewListener(db)
	t.Cleanup(func() { listener.Close() })
	if err := listener.Listen(ctx, append(channels, ready)...); err != nil {
		t.Fatal(err)
	}

	heard := listener.Channel()
	deadline := time.After(5 * time.Second)
	for {
		if _, err := db.ExecContext(ctx, "SELECT pg_notify(?, '')", ready); err != nil {
			t.Fatal(err)
		}
		select {
		case notification := <-heard:
			if notification.Channel == ready {
				return skipReady(heard)
			}
		case <-time.After(50 * time.Millisecond):
		case <-deadline:
			t.Fatal("listener not ready after 5s")
		}
	}
}

// skipReady leaves out the checks still on their way.
func skipReady(heard <-chan pgdriver.Notification) <-chan pgdriver.Notification {
	out := make(chan pgdriver.Notification)
	go func() {
		defer close(out)
		for notification := range heard {
			if notification.Channel != ready {
				out <- notification
			}
		}
	}()
	return out
}
