package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"regexp"
	"runtime"
	"slices"
	"strings"
	"time"

	"github.com/root-gg/plik/plik"
	"github.com/root-gg/plik/server/common"
)

// webURLRe matches the address of a web page. Opening anything else could run a program, e.g. C:\evil.exe
var webURLRe = regexp.MustCompile(`^https?://`)

// login shows the page where the user approves the login, waits for it and returns the new token.
// It prints on stderr, like the questions
func login(serverURL string, client *plik.Client) (token string, err error) {
	start := time.Now()
	hostname, _ := os.Hostname() // Default description of the token

	var session common.CLIAuthInitResponse
	_, err = post(client, serverURL+"/auth/cli/init", common.CLIAuthInitRequest{Hostname: hostname}, &session)
	if err != nil {
		return "", err
	}

	// Without PlikDomain, the link of the server has its internal address (e.g. 127.0.0.1:8080)
	verifyURL := fmt.Sprintf("%s/#/cli-auth?code=%s&hostname=%s", serverURL, session.Code, url.QueryEscape(hostname))
	config, err := client.GetServerConfig()
	if err == nil && config.PlikDomain != "" && webURLRe.MatchString(session.VerifyURL) {
		verifyURL = session.VerifyURL
	}

	fmt.Fprintf(os.Stderr, "\n  Open this URL in your browser to authenticate:\n\n")
	fmt.Fprintf(os.Stderr, "    %s\n\n", verifyURL)
	fmt.Fprintf(os.Stderr, "  Your verification code: %s\n\n", session.Code)
	fmt.Fprintf(os.Stderr, "  Waiting for authentication...")

	// Best-effort: try to open the browser
	openBrowser(verifyURL)

	timeout := time.Duration(session.ExpiresIn) * time.Second
	for time.Since(start) < timeout {
		var poll common.CLIAuthPollResponse
		status, err := post(client, serverURL+"/auth/cli/poll", common.CLIAuthPollRequest{Code: session.Code, Secret: session.Secret}, &poll)
		if status >= 400 && status < 500 {
			return "", err
		}
		// Other errors don't stop the login, e.g. the server is restarting
		if poll.Status == "approved" && poll.Token != "" {
			fmt.Fprintf(os.Stderr, "\n\n  ✓ Authenticated!\n")
			return poll.Token, nil
		}

		time.Sleep(2 * time.Second)
	}

	fmt.Fprintf(os.Stderr, "\n\n")
	return "", fmt.Errorf("authentication timed out after %s — please try again", timeout)
}

// post sends a request to the server and reads its answer. The status is 0 when there is no answer.
func post(client *plik.Client, URL string, request any, answer any) (status int, err error) {
	body, err := json.Marshal(request)
	if err != nil {
		return 0, err
	}

	resp, err := client.HTTPClient.Post(URL, "application/json", bytes.NewReader(body))
	if err != nil {
		return 0, fmt.Errorf("unable to contact server: %s", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		body, _ = io.ReadAll(resp.Body)
		return resp.StatusCode, fmt.Errorf("server error (%d): %s", resp.StatusCode, body)
	}
	if err = json.NewDecoder(resp.Body).Decode(answer); err != nil {
		return resp.StatusCode, fmt.Errorf("unable to parse response: %s", err)
	}
	return resp.StatusCode, nil
}

// saveToken saves the token in the .plikrc of the user, in the active profile if there is one.
// The rest of the file is kept as is.
//
// If the settings come from /etc/plik/plikrc, they are copied to ~/.plikrc with the token:
// the first file is shared by the users of the computer.
func saveToken(cfg *CliConfig, token string) error {
	profileName, err := cfg.SingleProfile()
	if err != nil {
		return fmt.Errorf("--login: %s", err)
	}

	data, err := os.ReadFile(cfg.ConfigPath)
	if err != nil {
		return fmt.Errorf("unable to read config file: %s", err)
	}

	patched, err := patchToken(data, profileName, token)
	if err != nil {
		return err
	}

	return os.WriteFile(configFilePath(), patched, 0600)
}

// tokenLineRe matches a TOML Token assignment, whatever its case:  token = 'value'  # optional comment
var tokenLineRe = regexp.MustCompile(`^(\s*)(?i:Token)\s*=\s*(?:"[^"]*"|'[^']*')(.*)$`)

// sectionHeaderRe matches a TOML table header like [Profiles.work] or [ArchiveOptions].
var sectionHeaderRe = regexp.MustCompile(`^\s*\[`)

// urlLineRe matches a TOML URL assignment like:  URL = "https://..."
var urlLineRe = regexp.MustCompile(`^\s*URL\s*=`)

// patchToken sets the Token in the raw .plikrc bytes: at the top level, or in
// the given profile. Everything else is kept as is.
//
// An existing Token line keeps its place and its comment. Otherwise a new one
// goes after the URL line, or at the start of the section.
func patchToken(data []byte, profileName string, token string) ([]byte, error) {
	lines := strings.Split(string(data), "\n")

	start := 0
	if profileName != "" {
		header := findProfileHeader(lines, profileName)
		if header == -1 {
			return nil, fmt.Errorf("profile %q not found in config", profileName)
		}
		start = header + 1
	}

	// The section ends at the next [Table] header or at the end of the file.
	end := start
	for end < len(lines) && !sectionHeaderRe.MatchString(lines[end]) {
		end++
	}

	section := setToken(lines[start:end], token)
	return []byte(strings.Join(slices.Concat(lines[:start], section, lines[end:]), "\n")), nil
}

// findProfileHeader returns the index of the profile's header line, or -1.
// The name can be quoted: [Profiles.work], [profiles.work], [Profiles."my.corp"] or [Profiles.'my.corp'].
func findProfileHeader(lines []string, profileName string) int {
	name := regexp.QuoteMeta(profileName)
	headerRe := regexp.MustCompile(`^\s*\[\s*(?i:Profiles)\s*\.\s*(?:` + name + `|"` + name + `"|'` + name + `')\s*\]\s*(#.*)?$`)
	return slices.IndexFunc(lines, headerRe.MatchString)
}

// setToken returns the lines of a section with a single, up to date Token line.
//
// Older versions added a second line next to a lowercase token: it is removed.
func setToken(lines []string, token string) []string {
	var result []string
	found := false
	insertAt := 0
	for _, line := range lines {
		if m := tokenLineRe.FindStringSubmatch(line); m != nil {
			if found {
				continue
			}
			found = true
			line = fmt.Sprintf("%sToken = %q%s", m[1], token, m[2])
		}
		result = append(result, line)
		if insertAt == 0 && urlLineRe.MatchString(line) {
			insertAt = len(result)
		}
	}
	if !found {
		result = slices.Insert(result, insertAt, fmt.Sprintf("Token = %q", token))
	}
	return result
}

func openBrowser(url string) {
	var cmd *exec.Cmd
	switch runtime.GOOS {
	case "linux":
		cmd = exec.Command("xdg-open", url)
	case "darwin":
		cmd = exec.Command("open", url)
	case "windows":
		// Not "cmd /c start", it cuts the URL at the &
		cmd = exec.Command("rundll32", "url.dll,FileProtocolHandler", url)
	default:
		return
	}
	// Best-effort — ignore errors
	_ = cmd.Start()
}
