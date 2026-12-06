package postgrey

import (
	"context"
	"database/sql"
	"fmt"
	"github.com/cyril-fl/tide/v2/config"
	"net/url"
	"os"
	"regexp"
	"strings"
	"sync"
	"testing"

	plumtransform "github.com/cyril-fl/plum/utils/transform"
	"github.com/uptrace/bun"
	"github.com/uptrace/bun/dialect/pgdialect"
	"github.com/uptrace/bun/driver/pgdriver"
)

type PostgresEnvironment struct {
	username string
	password string
	port     string
	host     string
	dbname   string
}

/*
NOTE HOST and PORT, are use as default values, but they could be
overwritten per build environment with LDFLAGS if omit in .env file
*/
const (
	HOST = "localhost"
	PORT = "5432"
)

func NewEnvironment() *PostgresEnvironment {
	return &PostgresEnvironment{}
}

func (env *PostgresEnvironment) ReadEnv() {
	env.username = strings.TrimSpace(os.Getenv("POSTGRES_USER"))
	env.password = strings.TrimSpace(os.Getenv("POSTGRES_PASSWORD"))
	env.port = strings.TrimSpace(os.Getenv("PORT"))
	env.host = strings.TrimSpace(os.Getenv("POSTGRES_HOST"))
	env.dbname = strings.TrimSpace(os.Getenv("POSTGRES_DB"))
}

// GetEnvURI escapes credentials via net/url; sslmode=disable since the local docker Postgres has no TLS.
func (env *PostgresEnvironment) GetEnvURI() string {
	uri := url.URL{
		Scheme:   "postgres",
		User:     env.getCredentials(),
		Host:     env.getHostAt(),
		Path:     env.GetEnvDBName(),
		RawQuery: "sslmode=disable",
	}
	return uri.String()
}

func (env *PostgresEnvironment) GetEnvDBName() string {
	if env.dbname == "" {
		env.dbname = config.Current.Name
	}

	return env.dbname
}

func (env *PostgresEnvironment) Connect() *bun.DB {
	sqldb := sql.OpenDB(pgdriver.NewConnector(pgdriver.WithDSN(env.GetEnvURI())))
	if testing.Testing() {
		if err := checkTestBase(env.GetEnvDBName(), os.Getenv("TIDE_TEST_SHARED") != ""); err != nil {
			panic(err.Error())
		}
		lockTests.Do(func() { lockTests.conn = lockBase(sqldb) })
	}
	return bun.NewDB(sqldb, pgdialect.New())
}

// A run of make test names its base <POSTGRES_DB>_test_<pid>.
var runBase = regexp.MustCompile(`_test_[0-9]+$`)

// checkTestBase refuses any base but a run's own: a plain go test with the .env reaches the dev base, and agents
// forget make test. shared allows the <base>_test base of CI and the note-app container.
func checkTestBase(name string, shared bool) error {
	if runBase.MatchString(name) || shared && strings.HasSuffix(name, "_test") {
		return nil
	}
	return fmt.Errorf("postgrey: the tests refuse base %q: run make test ARGS=./<package>/..., which gives the run "+
		"a base and a Silo bucket of its own (TIDE_TEST_SHARED=1 with POSTGRES_DB=<base>_test: CI, the note-app container)", name)
}

// The test binaries of every go test running on the machine (agents, worktrees) share the _test base and the Silo
// bucket: one package at a time, or the schema, the purges and the sweeps of one break the others' tests.
var lockTests struct {
	sync.Once
	conn *sql.Conn
}

// lockBase waits for the lock of the base, held by a connection kept until the process exits, which releases it.
func lockBase(sqldb *sql.DB) *sql.Conn {
	ctx := context.Background()
	conn, err := sqldb.Conn(ctx)
	if err == nil {
		_, err = conn.ExecContext(ctx, "SELECT pg_advisory_lock(hashtext('tide-tests'))")
	}
	if err != nil {
		panic("postgrey: lock the test base: " + err.Error())
	}
	return conn
}

func (env *PostgresEnvironment) getCredentials() *url.Userinfo {
	if env.username == "" || env.password == "" {
		return nil
	}
	return url.UserPassword(env.username, env.password)
}

func (env *PostgresEnvironment) getHostAt() string {
	if env.host == "" {
		env.host = HOST
	}
	if env.port == "" {
		env.port = PORT
	}

	return plumtransform.CleanJoin(":", env.host, env.port)
}
