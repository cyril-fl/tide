package restartmcp

import (
	"context"
	"testing"
	"time"

	"github.com/cyril-fl/tide/core/services/postgrey"
	"github.com/uptrace/bun/driver/pgdriver"
)

// The order reaches a listener of the channel, with its payload.
func TestRestartIsNotified(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	env := postgrey.NewEnvironment()
	env.ReadEnv()
	db := env.Connect()
	defer db.Close()

	listener := pgdriver.NewListener(db)
	defer listener.Close()
	if err := listener.Listen(ctx, Channel); err != nil {
		t.Fatal(err)
	}
	process := Process(ctx, db)
	process.Run()
	if process.HasErr() {
		t.Fatalf("restart: %v", process.GetErr())
	}
	channel, payload, err := listener.Receive(ctx)
	if err != nil || channel != Channel || payload != Payload {
		t.Fatalf("heard %q %q, %v; want %q %q", channel, payload, err, Channel, Payload)
	}
}
