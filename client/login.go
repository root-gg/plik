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
)

type cliAuthInitRequest struct {
	Hostname string `json:"hostname"`
}

type cliAuthInitResponse struct {
	Code      string `json:"code"`
	Secret    string `json:"secret"`
	VerifyURL string `json:"verifyURL"`
	ExpiresIn int    `json:"expiresIn"`
}

type cliAuthPollRequest struct {
	Code   string `json:"code"`
	Secret string `json:"secret"`
}

type cliAuthPollResponse struct {
	Status string `json:"status"`
	Token  string `json:"token,omitempty"`
}

// webURLRe matches the address of a web page. Opening anything else could run a program, e.g. C:\evil.exe
var webURLRe = regexp.MustCompile(`^https?://`)

// login performs the device authorization flow.
// It initiates a session on the server, displays a URL for the user to
// authenticate in their browser, polls for approval, and returns the token.
func login(serverURL string, client *plik.Client) (token string, err error) {
	// Get hostname for token comment
	hostname, _ := os.Hostname()

	// Step 1: Initiate the CLI auth session
	initReq := cliAuthInitRequest{Hostname: hostname}
	initBody, err := json.Marshal(initReq)
	if err != nil {
		return "", fmt.Errorf("unable to serialize init request: %s", err)
	}

	start := time.Now()
	resp, err := client.HTTPClient.Post(serverURL+"/auth/cli/init", "application/json", bytes.NewBuffer(initBody))
	if err != nil {
		return "", fmt.Errorf("unable to contact server: %s", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(resp.Body)
		return "", fmt.Errorf("server error (%d): %s", resp.StatusCode, string(body))
	}

	respBody, err := io.ReadAll(resp.Body)
	if err != nil {
		return "", fmt.Errorf("unable to read response: %s", err)
	}

	var initResp cliAuthInitResponse
	if err := json.Unmarshal(respBody, &initResp); err != nil {
		return "", fmt.Errorf("unable to parse response: %s", err)
	}

	// Step 2: Show the page to approve the login.
	// Without PlikDomain, the link of the server has its internal address (e.g. 127.0.0.1:8080)
	verifyURL := fmt.Sprintf("%s/#/cli-auth?code=%s&hostname=%s", serverURL, initResp.Code, url.QueryEscape(hostname))
	config, err := client.GetServerConfig()
	if err == nil && config.PlikDomain != "" && webURLRe.MatchString(initResp.VerifyURL) {
		verifyURL = initResp.VerifyURL
	}

	fmt.Printf("\n  Open this URL in your browser to authenticate:\n\n")
	fmt.Printf("    %s\n\n", verifyURL)
	fmt.Printf("  Your one-time code: %s\n\n", initResp.Code)
	fmt.Printf("  Waiting for authentication...")

	// Best-effort: try to open the browser
	openBrowser(verifyURL)

	// Step 3: Poll for approval
	timeout := time.Duration(initResp.ExpiresIn) * time.Second
	deadline := start.Add(timeout)
	pollInterval := 2 * time.Second

	for time.Now().Before(deadline) {
		token, err = pollForToken(client, serverURL, initResp.Code, initResp.Secret)
		if err != nil {
			return "", err
		}

		if token != "" {
			fmt.Printf("\n\n  ✓ Authenticated!\n")
			return token, nil
		}

		time.Sleep(pollInterval)
	}

	fmt.Printf("\n\n")
	return "", fmt.Errorf("authentication timed out after %s — please try again", timeout)
}

func pollForToken(client *plik.Client, serverURL, code, secret string) (string, error) {
	pollReq := cliAuthPollRequest{Code: code, Secret: secret}
	pollBody, err := json.Marshal(pollReq)
	if err != nil {
		return "", fmt.Errorf("unable to serialize poll request: %s", err)
	}

	resp, err := client.HTTPClient.Post(serverURL+"/auth/cli/poll", "application/json", bytes.NewBuffer(pollBody))
	if err != nil {
		// Transient network error — keep polling
		return "", nil
	}
	defer resp.Body.Close()

	if resp.StatusCode >= http.StatusInternalServerError {
		// The server may be restarting, e.g. a 502 from its proxy — keep polling
		return "", nil
	}
	if resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(resp.Body)
		return "", fmt.Errorf("poll error (%d): %s", resp.StatusCode, string(body))
	}

	respBody, err := io.ReadAll(resp.Body)
	if err != nil {
		return "", nil
	}

	var pollResp cliAuthPollResponse
	if err := json.Unmarshal(respBody, &pollResp); err != nil {
		return "", nil
	}

	if pollResp.Status == "approved" && pollResp.Token != "" {
		return pollResp.Token, nil
	}

	return "", nil
}

// saveToken saves the token in the .plikrc of the user, in the active profile if there is one.
// The rest of the file is kept as is.
//
// If the settings come from /etc/plik/plikrc, they are copied to ~/.plikrc with the token:
// the first file is shared by the users of the computer.
func saveToken(cfg *CliConfig, token string) error {
	path := cfg.ConfigPath
	if path == "" {
		path = configFilePath()
	}

	profileName, err := cfg.SingleProfile()
	if err != nil {
		return fmt.Errorf("--login: %s", err)
	}

	data, err := os.ReadFile(path)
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
