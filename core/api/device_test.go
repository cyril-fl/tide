package api

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/cyril-fl/tide/core/domain"
)

// The CLI's login from end to end: a code, the account allows it, the CLI polls its token, which acts as the account
// but for its password and the admin's routes, and logs out by revoking itself.
func TestDeviceLogin(t *testing.T) {
	c := newClient(t)
	// send calls the API without the session of c: as the CLI, with token, or as nobody.
	send := func(token, method, path, body string) *httptest.ResponseRecorder {
		r := httptest.NewRequest(method, path, strings.NewReader(body))
		r.Host = "localhost:8080"
		if token != "" {
			r.Header.Set("Authorization", "Bearer "+token)
		}
		w := httptest.NewRecorder()
		c.api.ServeHTTP(w, r)
		return w
	}
	// poll asks the token with code, the last poll set back past the interval, and checks the error code.
	poll := func(code, want string) *httptest.ResponseRecorder {
		t.Helper()
		if _, err := c.db.NewUpdate().Model((*domain.DeviceCode)(nil)).Set("polled_at = polled_at - interval '10 seconds'").Where("polled_at IS NOT NULL").Exec(c.ctx); err != nil {
			t.Fatal(err)
		}
		w := send("", "POST", "/api/device/token", `{"device_code":"`+code+`"}`)
		var failure struct{ Error string }
		json.Unmarshal(w.Body.Bytes(), &failure)
		if want == "" && w.Code != http.StatusOK || want != "" && (w.Code != http.StatusBadRequest || failure.Error != want) {
			t.Fatalf("poll: status = %d, body = %s; want %q", w.Code, w.Body, want)
		}
		return w
	}
	type started struct {
		DeviceCode              string `json:"device_code"`
		UserCode                string `json:"user_code"`
		VerificationURI         string `json:"verification_uri"`
		VerificationURIComplete string `json:"verification_uri_complete"`
		ExpiresIn               int    `json:"expires_in"`
		Interval                int    `json:"interval"`
	}
	start := func() started {
		t.Helper()
		w := send("", "POST", "/api/device/code", `{"name":"CLI – laptop"}`)
		var code started
		if w.Code != http.StatusOK || json.Unmarshal(w.Body.Bytes(), &code) != nil {
			t.Fatalf("code: status = %d: %s", w.Code, w.Body)
		}
		return code
	}

	if w := send("", "POST", "/api/device/code", `{"name":" "}`); w.Code != http.StatusBadRequest {
		t.Errorf("code without a name: status = %d, want 400", w.Code)
	}
	code := start()
	if len(code.DeviceCode) < 40 || len(code.UserCode) != 9 || code.UserCode[4] != '-' || code.VerificationURI != "/device" ||
		code.VerificationURIComplete != "/device?code="+code.UserCode || code.ExpiresIn != 600 || code.Interval != 5 {
		t.Fatalf("code = %+v, want a long device code, XXXX-XXXX, /device, 600 s, 5 s", code)
	}
	// The web app's address, never the request's.
	w := httptest.NewRecorder()
	r := httptest.NewRequest("POST", "/api/device/code", strings.NewReader(`{"name":"x"}`))
	r.Host = "127.0.0.1:8080"
	New(c.db, c.store, "https://notes.example.com", domain.AddUserModes[0]).ServeHTTP(w, r)
	if !strings.Contains(w.Body.String(), `"verification_uri":"https://notes.example.com/device"`) {
		t.Errorf("code with an origin = %s, want its /device", w.Body)
	}

	poll(code.DeviceCode, "authorization_pending")
	if w := send("", "POST", "/api/device/token", `{"device_code":"`+code.DeviceCode+`"}`); !strings.Contains(w.Body.String(), "slow_down") {
		t.Errorf("poll at once: %d %s, want slow_down", w.Code, w.Body)
	}

	// Approve needs the account; the code goes in any case, without its dash.
	if w := send("", "POST", "/api/device/approve", `{"user_code":"`+code.UserCode+`","allow":true}`); w.Code != http.StatusUnauthorized {
		t.Errorf("approve without a session: status = %d, want 401", w.Code)
	}
	c.do("POST", "/api/device/approve", `{"user_code":"`+strings.ToLower(strings.ReplaceAll(code.UserCode, "-", ""))+`","allow":true}`, http.StatusNoContent, nil)
	c.do("POST", "/api/device/approve", `{"user_code":"`+code.UserCode+`","allow":true}`, http.StatusNotFound, nil)

	var token struct {
		Token    string `json:"token"`
		APIToken struct {
			ID   string `json:"id"`
			Name string `json:"name"`
			Kind string `json:"kind"`
		} `json:"api_token"`
	}
	json.Unmarshal(poll(code.DeviceCode, "").Body.Bytes(), &token)
	if !strings.HasPrefix(token.Token, "tide_cli_") || token.APIToken.Kind != "cli" || token.APIToken.Name != "CLI – laptop" {
		t.Fatalf("token = %+v, want a tide_cli_ token named after the CLI", token)
	}
	poll(code.DeviceCode, "expired_token") // single use
	if list := c.raw("/api/me/tokens"); !strings.Contains(list, `"kind":"cli"`) {
		t.Errorf("tokens = %s, want the CLI's kind", list)
	}

	// The account's routes but its password and the admin's.
	for _, route := range []struct {
		method, path, body string
		status             int
	}{
		{"GET", "/api/me/tokens", "", http.StatusOK},
		{"PATCH", "/api/me", `{"locale":"en"}`, http.StatusOK},
		{"POST", "/api/notes", `{"content":"# by the CLI"}`, http.StatusCreated},
		{"PATCH", "/api/me/password", `{"current":"a","new":"bbbbbbbbbbbb"}`, http.StatusForbidden},
		{"GET", "/api/users", "", http.StatusForbidden},
		{"POST", "/api/users/" + unknownID + "/password", "", http.StatusForbidden},
		{"GET", "/api/invites", "", http.StatusForbidden},
	} {
		if w := send(token.Token, route.method, route.path, route.body); w.Code != route.status {
			t.Errorf("%s %s by the CLI: status = %d, want %d: %s", route.method, route.path, w.Code, route.status, w.Body)
		}
	}

	// An API token cannot approve: it would mint a token of the CLI.
	var api struct{ Token string }
	c.do("POST", "/api/me/tokens", `{"name":"script"}`, http.StatusCreated, &api)
	other := start()
	if w := send(api.Token, "POST", "/api/device/approve", `{"user_code":"`+other.UserCode+`","allow":true}`); w.Code != http.StatusForbidden {
		t.Errorf("approve by an API token: status = %d, want 403", w.Code)
	}
	// The CLI's token can, and refuses here.
	if w := send(token.Token, "POST", "/api/device/approve", `{"user_code":"`+other.UserCode+`","allow":false}`); w.Code != http.StatusNoContent {
		t.Errorf("deny by the CLI: status = %d, want 204: %s", w.Code, w.Body)
	}
	poll(other.DeviceCode, "access_denied")

	// Logout revokes the CLI's token itself, an API token stays refused there.
	if w := send(api.Token, "POST", "/api/logout", ""); w.Code != http.StatusForbidden {
		t.Errorf("logout by an API token: status = %d, want 403", w.Code)
	}
	if w := send(token.Token, "POST", "/api/logout", ""); w.Code != http.StatusNoContent {
		t.Errorf("logout by the CLI: status = %d, want 204", w.Code)
	}
	if w := send(token.Token, "GET", "/api/notes", ""); w.Code != http.StatusUnauthorized {
		t.Errorf("after logout: status = %d, want 401", w.Code)
	}
	if w := send(api.Token, "GET", "/api/notes", ""); w.Code != http.StatusOK {
		t.Errorf("API token after the CLI's logout: status = %d, want 200", w.Code)
	}
}

// An expired code answers expired_token, and the wrong codes in a row of an account wait: 8 characters cannot be tried
// one after the other.
func TestDeviceCodeExpiredAndThrottled(t *testing.T) {
	c := newClient(t)
	var code struct {
		DeviceCode string `json:"device_code"`
		UserCode   string `json:"user_code"`
	}
	c.do("POST", "/api/device/code", `{"name":"CLI"}`, http.StatusOK, &code)
	if _, err := c.db.NewUpdate().Model((*domain.DeviceCode)(nil)).Set("expires_at = current_timestamp - interval '1 second'").Where("user_code = ?", strings.ReplaceAll(code.UserCode, "-", "")).Exec(c.ctx); err != nil {
		t.Fatal(err)
	}
	c.do("POST", "/api/device/approve", `{"user_code":"`+code.UserCode+`","allow":true}`, http.StatusNotFound, nil)
	c.do("POST", "/api/device/token", `{"device_code":"`+code.DeviceCode+`"}`, http.StatusBadRequest, nil)
	c.do("POST", "/api/device/token", `{"device_code":"unknown"}`, http.StatusBadRequest, nil)

	// The expired code was the first wrong one: three more pass, the fifth waits.
	for range 3 {
		c.do("POST", "/api/device/approve", `{"user_code":"BBBB-BBBB","allow":true}`, http.StatusNotFound, nil)
	}
	c.do("POST", "/api/device/approve", `{"user_code":"BBBB-BBBB","allow":true}`, http.StatusTooManyRequests, nil)
	// Another account keeps its own count.
	c.other(t).do("POST", "/api/device/approve", `{"user_code":"BBBB-BBBB","allow":true}`, http.StatusNotFound, nil)
}
