package postgrey

import (
	"context"
	"net/url"
	"testing"
	"time"
)

func TestGetEnvURIEscapesCredentials(t *testing.T) {
	env := &PostgresEnvironment{username: "app", password: "p@ss/:w", dbname: "notes"}

	uri, err := url.Parse(env.GetEnvURI())
	if err != nil {
		t.Fatalf("parse %q: %v", env.GetEnvURI(), err)
	}
	if got, _ := uri.User.Password(); got != "p@ss/:w" {
		t.Errorf("password = %q, want %q", got, "p@ss/:w")
	}
}

func TestGetEnvURIDefaults(t *testing.T) {
	env := &PostgresEnvironment{dbname: "notes"}

	uri, err := url.Parse(env.GetEnvURI())
	if err != nil {
		t.Fatal(err)
	}
	if uri.Host != HOST+":"+PORT {
		t.Errorf("host = %q, want %q", uri.Host, HOST+":"+PORT)
	}
	if uri.User != nil {
		t.Errorf("user = %v, want none", uri.User)
	}
}

func TestConnect(t *testing.T) {
	env := NewEnvironment()
	env.ReadEnv()
	db := env.Connect()
	defer db.Close()

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := db.PingContext(ctx); err != nil {
		t.Fatalf("ping postgres: %v", err)
	}
}

func TestCheckTestBase(t *testing.T) {
	for _, c := range []struct {
		name   string
		shared bool
		ok     bool
	}{
		{"notes_test_4242", false, true},
		{"notes", false, false},
		{"notes", true, false},
		{"notes_test", false, false},
		{"notes_test", true, true},
		{"tide", false, false},
	} {
		if err := checkTestBase(c.name, c.shared); (err == nil) != c.ok {
			t.Errorf("checkTestBase(%q, shared %v) = %v, want ok %v", c.name, c.shared, err, c.ok)
		}
	}
}
