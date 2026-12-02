package restartserver

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/cyril-fl/tide/core/services/postgrey"
	"github.com/uptrace/bun/driver/pgdriver"
)

// The order reaches a listener of the channel, with the part as its payload.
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
	for _, part := range []string{MCP, API} {
		process := Process(ctx, db, part)
		process.Run()
		if process.HasErr() {
			t.Fatalf("restart %s: %v", part, process.GetErr())
		}
		channel, payload, err := listener.Receive(ctx)
		if err != nil || channel != Channel || payload != part {
			t.Fatalf("heard %q %q, %v; want %q %q", channel, payload, err, Channel, part)
		}
	}
}

func TestUnknownPart(t *testing.T) {
	process := Process(context.Background(), nil, "web")
	process.Run()
	if !errors.Is(process.GetErr(), ErrUnknownPart) {
		t.Fatalf("err = %v, want ErrUnknownPart", process.GetErr())
	}
}
