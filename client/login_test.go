package main

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/BurntSushi/toml"
	"github.com/stretchr/testify/require"

	"github.com/root-gg/plik/plik"
)

// loginWithFakeServer runs the login of the client, and returns its token and what it prints.
// The server gives the answers to the polls one by one, e.g. "502", then the login is pending until it expires.
func loginWithFakeServer(t *testing.T, plikDomain string, verifyURL string, expiresIn int, polls ...string) (token string, output string, err error) {
	t.Setenv("PATH", "") // Don't open a browser
	start := time.Now()

	mux := http.NewServeMux()
	mux.HandleFunc("/config", func(resp http.ResponseWriter, _ *http.Request) {
		_, _ = fmt.Fprintf(resp, `{"plikDomain": %q}`, plikDomain)
	})
	mux.HandleFunc("/auth/cli/init", func(resp http.ResponseWriter, _ *http.Request) {
		_, _ = fmt.Fprintf(resp, `{"code": "ABCD", "verifyURL": %q, "expiresIn": %d}`, verifyURL, expiresIn)
	})
	mux.HandleFunc("/auth/cli/poll", func(resp http.ResponseWriter, _ *http.Request) {
		poll := "pending"
		if len(polls) > 0 {
			poll, polls = polls[0], polls[1:]
		}
		switch {
		case poll == "502":
			http.Error(resp, "Bad Gateway", http.StatusBadGateway)
		case poll == "404":
			http.Error(resp, "CLI auth session not found", http.StatusNotFound)
		case time.Since(start) > time.Duration(expiresIn)*time.Second:
			http.Error(resp, "CLI auth session not found", http.StatusNotFound)
		default:
			_, _ = fmt.Fprintf(resp, `{"status": %q, "token": "secret"}`, poll)
		}
	})
	server := httptest.NewServer(mux)
	defer server.Close()

	stderr, err := os.Create(filepath.Join(t.TempDir(), "stderr"))
	require.NoError(t, err)
	defer func(old *os.File) { os.Stderr = old }(os.Stderr)
	os.Stderr = stderr

	token, err = login(server.URL, plik.NewClient(server.URL))
	printed, readErr := os.ReadFile(stderr.Name())
	require.NoError(t, readErr)
	return token, string(printed), err
}

func TestLoginWhileTheServerRestarts(t *testing.T) {
	token, _, err := loginWithFakeServer(t, "", "", 300, "502", "approved")
	require.NoError(t, err)
	require.Equal(t, "secret", token)
}

func TestLoginNotFound(t *testing.T) {
	_, _, err := loginWithFakeServer(t, "", "", 1, "404")
	require.ErrorContains(t, err, "CLI auth session not found")
}

func TestLoginTimeout(t *testing.T) {
	_, _, err := loginWithFakeServer(t, "", "", 1)
	require.ErrorContains(t, err, "timed out")
}

func TestLoginPage(t *testing.T) {
	_, output, err := loginWithFakeServer(t, "https://plik.example.com", "https://plik.example.com/#/cli-auth?code=ABCD", 300, "approved")
	require.NoError(t, err)
	require.Contains(t, output, "https://plik.example.com/#/cli-auth?code=ABCD")

	// The client keeps the address it knows
	for _, test := range []struct{ name, plikDomain, verifyURL string }{
		{"no PlikDomain", "", "http://192.0.2.1:8080/#/cli-auth?code=ABCD"},
		{"PlikDomain without https://", "plik.example.com", "/#/cli-auth?code=ABCD"},
		{"malicious server", "https://plik.example.com", `C:\evil.exe`},
	} {
		_, output, err = loginWithFakeServer(t, test.plikDomain, test.verifyURL, 300, "approved")
		require.NoError(t, err, test.name)
		require.Contains(t, output, "http://127.0.0.1:", test.name)
		require.NotContains(t, output, test.verifyURL+"\n", test.name)
	}
}

// /etc/plik/plikrc is shared by the users of the computer
func TestSaveTokenInTheFileOfTheUser(t *testing.T) {
	shared, own := filepath.Join(t.TempDir(), "plikrc"), filepath.Join(t.TempDir(), ".plikrc")
	settings := "URL = \"u\"\n[Profiles.work]\nArchive = true\n"
	require.NoError(t, os.WriteFile(shared, []byte(settings), 0644))
	t.Setenv("PLIKRC", own)

	require.NoError(t, saveToken(&CliConfig{ConfigPath: shared, ActiveProfiles: []string{"work"}}, "new"))

	content, err := os.ReadFile(shared)
	require.NoError(t, err)
	require.Equal(t, settings, string(content))
	content, err = os.ReadFile(own)
	require.NoError(t, err)
	require.Equal(t, "URL = \"u\"\n[Profiles.work]\nToken = \"new\"\nArchive = true\n", string(content))
}

func TestPatchToken(t *testing.T) {
	tests := []struct{ name, profile, before, after string }{
		{"keeps comments and other profiles", "",
			"# mine\nURL = \"u\" # prod\nToken = \"old\"   # note\n\n[Profiles.b]\nToken = \"b\"\n[Profiles.a]\nOneShot = true\n",
			"# mine\nURL = \"u\" # prod\nToken = \"new\"   # note\n\n[Profiles.b]\nToken = \"b\"\n[Profiles.a]\nOneShot = true\n"},
		{"only the profile", "work",
			"Token = \"top\"\n[Profiles.home]\nToken = \"home\"\n[Profiles.work]\nToken = \"old\"\n[Profiles.zip]\nToken = \"zip\"\n",
			"Token = \"top\"\n[Profiles.home]\nToken = \"home\"\n[Profiles.work]\nToken = \"new\"\n[Profiles.zip]\nToken = \"zip\"\n"},
		{"no token line, after the URL", "", "OneShot = true\nURL = \"u\"\nTTL = 1\n", "OneShot = true\nURL = \"u\"\nToken = \"new\"\nTTL = 1\n"},
		{"no token line, no URL", "zip", "[Profiles.zip]\nArchive = true\n", "[Profiles.zip]\nToken = \"new\"\nArchive = true\n"},
		{"single quotes", "", "Token = 'old'\n", "Token = \"new\"\n"},
		{"lowercase", "work", "[profiles.work]\ntoken = \"old\"\n", "[profiles.work]\nToken = \"new\"\n"},
		{"second line of an older version", "", "Token = \"older\"\ntoken = \"old\"\n", "Token = \"new\"\n"},
		{"quoted profile name", "my.corp", "[Profiles.\"my.corp\"]\nToken = \"old\"\n", "[Profiles.\"my.corp\"]\nToken = \"new\"\n"},
		{"single quoted profile name", "home", "[Profiles.'home'] # note\nToken = \"old\"\n", "[Profiles.'home'] # note\nToken = \"new\"\n"},
		{"header with spaces", "home", "[ Profiles.home ]\nToken = \"old\"\n", "[ Profiles.home ]\nToken = \"new\"\n"},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			after, err := patchToken([]byte(test.before), test.profile, "new")
			require.NoError(t, err)
			require.Equal(t, test.after, string(after))

			_, err = toml.Decode(string(after), &PlikrcFile{})
			require.NoError(t, err)
		})
	}

	_, err := patchToken([]byte("URL = \"u\"\n"), "work", "new")
	require.ErrorContains(t, err, `profile "work" not found`)
}
