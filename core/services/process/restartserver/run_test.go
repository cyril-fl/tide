package restartserver

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/cyril-fl/tide/v2/core/services/postgrey"
	"github.com/cyril-fl/tide/v2/core/services/testlisten"
)

// The order reaches a listener of the channel, with the part as its payload.
func TestRestartIsNotified(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	env := postgrey.NewEnvironment()
	env.ReadEnv()
	db := env.Connect()
	defer db.Close()

	heard := testlisten.Listen(t, ctx, db, Channel)
	for _, part := range []string{MCP, API} {
		process := Process(ctx, db, part)
		process.Run()
		if process.HasErr() {
			t.Fatalf("restart %s: %v", part, process.GetErr())
		}
		select {
		case notification := <-heard:
			if notification.Channel != Channel || notification.Payload != part {
				t.Fatalf("heard %q %q; want %q %q", notification.Channel, notification.Payload, Channel, part)
			}
		case <-ctx.Done():
			t.Fatalf("restart %s: nothing heard", part)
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
