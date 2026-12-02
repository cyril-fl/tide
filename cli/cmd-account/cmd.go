// Package cmdaccount logs the CLI in and out and empties the account, through the API.
package cmdaccount

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"os"
	"os/exec"
	"runtime"
	"strings"
	"time"

	"charm.land/huh/v2"
	plumdebug "github.com/cyril-fl/plum/utils/debug"
	"github.com/cyril-fl/tide/v2/cli/services/apiclient"
	"github.com/cyril-fl/tide/v2/config"
	"github.com/cyril-fl/tide/v2/core/services/huhform"
	"github.com/spf13/cobra"
)

// Login logs the CLI in like gh auth login: it asks the server a code, shows it with the web app's page where the
// account allows it, polls until then and keeps the server and the token in the user's config folder. Without <url>
// it logs in again to the server of the session file.
func Login(cobra *cobra.Command, args []string) error {
	ctx := cobra.Context()
	server := apiclient.Read().URL
	if len(args) > 0 {
		server = args[0]
	}
	if server == "" {
		return errNoServer
	}
	client, err := apiclient.New(server)
	if err != nil {
		return err
	}
	host, _ := os.Hostname()
	name := []rune("CLI – " + host)
	code, err := client.PostApiDeviceCodeWithResponse(ctx, apiclient.CreatedevicecodeInput{Name: string(name[:min(len(name), 100)])})
	if err != nil {
		return err
	}
	if code.JSON200 == nil {
		return apiclient.Fail(code.HTTPResponse, code.Body)
	}
	link := code.JSON200.VerificationUriComplete
	if strings.HasPrefix(link, "/") {
		link = strings.TrimRight(server, "/") + link
	}
	fmt.Printf("Your code: %s\nAllow this login on %s\n", code.JSON200.UserCode, link)
	openBrowser(link)

	token, err := poll(ctx, client, code.JSON200.DeviceCode, time.Duration(code.JSON200.Interval)*second)
	if err != nil {
		return err
	}
	if err := (apiclient.Session{URL: server, Token: token}).Save(); err != nil {
		return err
	}
	fmt.Printf("Logged in to %s\n", server)
	return nil
}

var (
	errNoServer = errors.New("no server known: run " + config.Current.Name + " login <url>")
	errDenied   = errors.New("the login was refused on the web app")
	errExpired  = errors.New("the code expired: run " + config.Current.Name + " login again")
)

// second is the unit of the server's interval, shorter in tests.
var second = time.Second

// poll asks the token every interval until the account allows the code (RFC 8628 §3.4), refuses it, it expires or
// ctx ends; slow_down adds 5 seconds to the interval.
func poll(ctx context.Context, client *apiclient.ClientWithResponses, deviceCode string, interval time.Duration) (string, error) {
	for {
		select {
		case <-ctx.Done():
			return "", ctx.Err()
		case <-time.After(interval):
		}
		response, err := client.PostApiDeviceTokenWithResponse(ctx, apiclient.PolldevicecodeInput{DeviceCode: deviceCode})
		if err != nil {
			return "", err
		}
		if response.JSON200 != nil {
			return response.JSON200.Token, nil
		}
		if response.JSON400 == nil {
			return "", apiclient.Fail(response.HTTPResponse, response.Body)
		}
		switch response.JSON400.Error {
		case "authorization_pending":
		case "slow_down":
			interval += 5 * second
		case "access_denied":
			return "", errDenied
		case "expired_token":
			return "", errExpired
		default:
			return "", errors.New(response.JSON400.Error)
		}
	}
}

// openBrowser opens link where a desktop can, and does nothing over SSH or without one: the link is printed anyway.
var openBrowser = func(link string) {
	if os.Getenv("SSH_CONNECTION") != "" {
		return
	}
	name, args := "xdg-open", []string{link}
	switch runtime.GOOS {
	case "darwin":
		name = "open"
	case "windows":
		name, args = "rundll32", []string{"url.dll,FileProtocolHandler", link}
	default:
		if os.Getenv("DISPLAY") == "" && os.Getenv("WAYLAND_DISPLAY") == "" {
			return
		}
	}
	if path, err := exec.LookPath(name); err == nil {
		_ = exec.Command(path, args...).Start()
	}
}

// Logout ends the CLI's session on the server and removes its token from disk, keeping the server for the next
// login; a TIDE_SESSION one on the server only, the file holds another. A token the server no longer knows is
// removed all the same.
func Logout(cobra *cobra.Command, args []string) error {
	session := apiclient.Read()
	client, err := session.Client()
	if err != nil {
		return err
	}
	response, err := client.PostApiLogoutWithResponse(cobra.Context())
	if err != nil && !errors.Is(err, apiclient.ErrExpired) {
		return err
	}
	if err == nil {
		if code := response.StatusCode(); code != http.StatusNoContent && code != http.StatusUnauthorized {
			return apiclient.Fail(response.HTTPResponse, response.Body)
		}
	}
	if strings.TrimSpace(os.Getenv(config.Env("SESSION"))) == "" {
		if err := apiclient.Forget(session.Token); err != nil {
			return err
		}
	}
	fmt.Println("Logged out")
	return nil
}

// Whoami prints the account of the CLI's session and its server, or with --json the account (GET /api/me) with its
// server as "server".
func Whoami(cobra *cobra.Command, args []string) error {
	asJSON, _ := cobra.Flags().GetBool("json")
	session := apiclient.Read()
	client, err := session.Client()
	if err != nil {
		return err
	}
	response, err := client.GetApiMeWithResponse(cobra.Context())
	if err != nil {
		return err
	}
	if response.JSON200 == nil {
		return apiclient.Fail(response.HTTPResponse, response.Body)
	}
	if asJSON {
		plumdebug.Json(struct {
			apiclient.DomainUser
			Server string `json:"server"`
		}{*response.JSON200, session.URL})
		return nil
	}
	fmt.Printf("%s on %s\n", response.JSON200.Name, session.URL)
	return nil
}

// Purge deletes for good every note, folder, tag and image of the account logged in, once its name (GET /api/me) is
// typed, through DELETE /api/me/data.
func Purge(cobra *cobra.Command, args []string) error {
	client, err := apiclient.Read().Client()
	if err != nil {
		return err
	}
	me, err := client.GetApiMeWithResponse(cobra.Context())
	if err != nil {
		return err
	}
	if me.JSON200 == nil {
		return apiclient.Fail(me.HTTPResponse, me.Body)
	}
	name := me.JSON200.Name

	var typed string
	if err := huhform.New(
		huh.NewInput().Title(fmt.Sprintf("Type %s to delete every note, folder, tag and image for good", name)).Value(&typed).
			Validate(sameName(name)),
	).Run(); err != nil {
		return err
	}

	response, err := client.DeleteApiMeDataWithResponse(cobra.Context())
	if err != nil {
		return err
	}
	if response.StatusCode() != http.StatusNoContent {
		return apiclient.Fail(response.HTTPResponse, response.Body)
	}
	fmt.Printf("Successfully emptied account %s\n", name)
	return nil
}

// sameName accepts the account's name only, exactly as the app's danger zone does.
func sameName(name string) func(string) error {
	return func(value string) error {
		if value != name {
			return errors.New("not the account's name")
		}
		return nil
	}
}
