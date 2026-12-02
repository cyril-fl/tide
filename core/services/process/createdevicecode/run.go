package createdevicecode

import (
	"context"
	"crypto/rand"
	"math/big"
	"strings"
	"time"
	"unicode/utf8"

	plumprimitive "github.com/cyril-fl/plum/primitive"
	"github.com/cyril-fl/tide/v2/core/domain"
	"github.com/cyril-fl/tide/v2/core/services/password"
	"github.com/cyril-fl/tide/v2/core/services/process/createapitoken"
	"github.com/uptrace/bun"
)

// Lifetime is how long the user has to allow the CLI on the web app.
const Lifetime = 10 * time.Minute

// Interval is how long the CLI waits between two polls.
const Interval = 5 * time.Second

// alphabet has no vowel, so a code spells no word, and no look-alikes (0/O, 1/I): RFC 8628 §6.1.
const alphabet = "BCDFGHJKLMNPQRSTVWXZ"

// Length is the number of characters of a user code: 20^8, about 2.6e10 codes.
const Length = 8

type Input struct {
	// Name names the token the login gives, in the account's settings: "CLI – <hostname>".
	Name string `json:"name"`
}

// Result is what the CLI shows (the user code and where to type it) and keeps (the device code, to poll with).
type Result struct {
	DeviceCode string `json:"device_code"`
	// UserCode is shown as XXXX-XXXX; the web app may send it in any case, with or without the dash.
	UserCode string `json:"user_code"`
	// VerificationURI is the web app's page where the user types the code; relative ("/device") when the server
	// has no --origin: the CLI joins it to its server's address.
	VerificationURI string `json:"verification_uri"`
	// VerificationURIComplete has the code in it already.
	VerificationURIComplete string `json:"verification_uri_complete"`
	// ExpiresIn is in seconds.
	ExpiresIn int `json:"expires_in"`
	// Interval is the seconds to wait between two polls.
	Interval int `json:"interval"`
}

type run struct {
	plumprimitive.Process
	cache

	ctx    context.Context
	db     bun.IDB // *bun.DB or bun.Tx: tests run inside a rolled-back transaction
	input  Input
	origin string
}

type cache struct {
	result Result
}

// Process starts a login of the CLI (OAuth device flow): a code the user allows on the web app at origin, unknown to
// any account until then.
func Process(ctx context.Context, db bun.IDB, input Input, origin string) *run {
	return &run{
		ctx:    ctx,
		db:     db,
		input:  input,
		origin: origin,
	}
}

func (p *run) Run() {
	p.ensureInput()
	p.saveCode()
}

// Getters & Setters

func (p *run) GetResult() Result {
	return p.cache.result
}

// Methods

func (p *run) ensureInput() {
	p.input.Name = strings.TrimSpace(p.input.Name)
	if p.input.Name == "" {
		p.SetErr(createapitoken.ErrNoName)
		return
	}
	if utf8.RuneCountInString(p.input.Name) > createapitoken.MaxName {
		p.SetErr(createapitoken.ErrLongName)
	}
}

func (p *run) saveCode() {
	if p.HasErr() {
		return
	}

	userCode := newUserCode()
	result := &p.cache.result
	result.DeviceCode = password.Token()
	result.UserCode = userCode[:Length/2] + "-" + userCode[Length/2:]
	result.VerificationURI = p.origin + "/device"
	result.VerificationURIComplete = result.VerificationURI + "?code=" + result.UserCode
	result.ExpiresIn = int(Lifetime.Seconds())
	result.Interval = int(Interval.Seconds())

	row := &domain.DeviceCode{
		CodeHash:  password.TokenHash(result.DeviceCode),
		UserCode:  userCode,
		Name:      p.input.Name,
		ExpiresAt: time.Now().Add(Lifetime),
	}
	_, err := p.db.NewInsert().Model(row).Exec(p.ctx)
	p.SetErr(err)
}

// Helpers

// newUserCode gives Length random characters of alphabet, without the dash.
func newUserCode() string {
	code := make([]byte, Length)
	for i := range code {
		n, _ := rand.Int(rand.Reader, big.NewInt(int64(len(alphabet))))
		code[i] = alphabet[n.Int64()]
	}
	return string(code)
}
