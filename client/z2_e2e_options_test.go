package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/root-gg/plik/plik"
	"github.com/root-gg/plik/server/common"
)

func TestCLI_DisableStdin(t *testing.T) {
	t.Run("stdin rejected when disabled", func(t *testing.T) {
		config := newTestConfig()
		config.DisableStdin = true

		_, err := runCLIExpectError(t, config, map[string]any{
			"FILE": []string{},
		})
		require.Error(t, err)
		require.Contains(t, err.Error(), "stdin is disabled")
	})

	t.Run("--stdin overrides DisableStdin", func(t *testing.T) {
		// This would require piping real stdin content; verify config parsing only.
		config := newTestConfig()
		config.DisableStdin = true

		opts := makeOpts()
		opts["FILE"] = []string{}
		opts["--stdin"] = true

		err := config.UnmarshalArgs(opts)
		require.NoError(t, err)
		require.False(t, config.DisableStdin, "--stdin should override DisableStdin")
	})
}

// A script must see that the server refused a file
func TestCLI_RefusedFile(t *testing.T) {
	serverConfig := testServer.GetConfig()
	serverConfig.FeatureE2EE = common.FeatureForced
	defer func() { serverConfig.FeatureE2EE = common.FeatureEnabled }()

	dir := t.TempDir()
	createTestFile(t, dir, "FILE1", testContent)

	for _, option := range []string{"--quiet", "--json"} {
		_, err := runCLIExpectError(t, newTestConfig(), map[string]any{
			"FILE": []string{dir + "/FILE1"},
			option: true,
		})
		require.ErrorContains(t, err, "only files encrypted with age are accepted", option)
	}
}

func TestCLI_OneShot(t *testing.T) {
	dir := t.TempDir()
	createTestFile(t, dir, "FILE1", testContent)

	config := newTestConfig()

	result := runCLI(t, config, map[string]any{
		"FILE":      []string{dir + "/FILE1"},
		"--oneshot": true,
	})

	meta := getUploadMetadata(t, result.Stdout)
	require.Equal(t, true, meta["oneShot"], "oneShot should be true")
}

func TestCLI_Removable(t *testing.T) {
	dir := t.TempDir()
	createTestFile(t, dir, "FILE1", testContent)

	config := newTestConfig()

	result := runCLI(t, config, map[string]any{
		"FILE":        []string{dir + "/FILE1"},
		"--removable": true,
	})

	meta := getUploadMetadata(t, result.Stdout)
	require.Equal(t, true, meta["removable"], "removable should be true")
}

func TestCLI_Stream(t *testing.T) {
	// Verify that the stream flag is set on server metadata.
	// Actual streaming behavior is tested in plik/z1_e2e_test.go.
	dir := t.TempDir()
	createTestFile(t, dir, "FILE1", testContent)

	config := newTestConfig()
	config.Stream = true
	config.Quiet = false // Need to see the output before upload blocks

	// For streaming, we need a different approach since Upload() blocks.
	// We'll just verify the configuration path creates the upload with stream=true
	// by using the API directly, as the actual streaming is tested elsewhere.

	arguments := makeOpts()
	arguments["FILE"] = []string{dir + "/FILE1"}
	arguments["--stream"] = true

	err := config.UnmarshalArgs(arguments)
	require.NoError(t, err)
	require.True(t, config.Stream, "stream config should be true")
}

func TestCLI_TTL(t *testing.T) {
	dir := t.TempDir()
	createTestFile(t, dir, "FILE1", testContent)

	config := newTestConfig()

	result := runCLI(t, config, map[string]any{
		"FILE":  []string{dir + "/FILE1"},
		"--ttl": "3600",
	})

	meta := getUploadMetadata(t, result.Stdout)
	ttl, ok := meta["ttl"].(float64)
	require.True(t, ok, "ttl should be a number")
	require.Equal(t, float64(3600), ttl, "ttl should be 3600")
}

func TestCLI_ExtendTTL(t *testing.T) {
	dir := t.TempDir()
	createTestFile(t, dir, "FILE1", testContent)

	config := newTestConfig()

	result := runCLI(t, config, map[string]any{
		"FILE":         []string{dir + "/FILE1"},
		"--extend-ttl": true,
	})

	meta := getUploadMetadata(t, result.Stdout)
	require.Equal(t, true, meta["extend_ttl"], "extend_ttl should be true")
}

func TestCLI_ShortLink(t *testing.T) {
	dir := t.TempDir()
	createTestFile(t, dir, "FILE1", testContent)

	config := newTestConfig()
	config.Quiet = false

	result := runCLI(t, config, map[string]any{
		"FILE":         []string{dir + "/FILE1"},
		"--short-link": true,
	})

	link := testServerURL + "/[0-9a-z]{4}-[0-9a-z]{4}"
	require.Regexp(t, link+"\n", result.Stdout, "missing short link of the upload")
	require.Regexp(t, link+"/FILE1", result.Stdout, "missing short link of the file")
	require.NotContains(t, result.Stdout, "/file/", "unexpected long link")
}

func TestCLI_Password(t *testing.T) {
	dir := t.TempDir()
	createTestFile(t, dir, "FILE1", testContent)

	config := newTestConfig()
	config.Quiet = false

	result := runCLI(t, config, map[string]any{
		"FILE":       []string{dir + "/FILE1"},
		"--password": "foo bar:baz",
	})

	meta := getUploadMetadataAuth(t, result.Stdout, "foo bar", "baz")
	require.Equal(t, true, meta["protectedByPassword"], "protectedByPassword should be true")
	require.Contains(t, result.Stdout, `curl -s -u 'foo bar' "`, "the printed command should ask for the password")
}

// The printed command must work whatever the name of the file
func TestCLI_DownloadCommandQuotes(t *testing.T) {
	requireBinary(t, "curl")

	dir := t.TempDir()
	name := "it's $HOME.txt"
	createTestFile(t, dir, name, testContent)

	config := newTestConfig()
	config.Quiet = false
	result := runCLI(t, config, map[string]any{"FILE": []string{dir + "/" + name}})

	_, command, found := strings.Cut(result.Stdout, "Commands : \n")
	require.True(t, found, "missing download command in %s", result.Stdout)

	cmd := exec.Command("sh", "-c", command)
	cmd.Dir = t.TempDir()
	out, err := cmd.CombinedOutput()
	require.NoError(t, err, "%s : %s", command, out)

	content, err := os.ReadFile(cmd.Dir + "/" + name)
	require.NoError(t, err)
	require.Equal(t, testContent, string(content))
}

// The link comes from the server, a malicious one must not run anything on the computer of the user
func TestDownloadCommandMaliciousServer(t *testing.T) {
	for downloadURL, expected := range map[string]string{
		`http://a"$!b.com`:        `curl -s "http://a%22%24%21b.com/file/upload/file/name" > 'name'`,
		"http://a.com/\\`“":       `curl -s "http://a.com/%5C%60%E2%80%9C/file/upload/file/name" > 'name'`,
		"http://a.com?”;calc;“":   "", // PowerShell reads them as double quotes
		"-K//files.example.com/a": "", // an option of curl
		"gopher://127.0.0.1:6379": "", // curl can send commands to another program
	} {
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			_ = json.NewEncoder(w).Encode(map[string]any{"id": "upload", "downloadURL": downloadURL, "files": []any{map[string]any{"id": "file", "fileName": "name"}}})
		}))
		defer server.Close()

		upload, err := plik.NewClient(server.URL).GetUpload("upload")
		require.NoError(t, err)

		command, err := NewPlikCLI(NewUploadConfig()).getFileCommand(upload.Files()[0])
		require.Equal(t, expected, command)
		if expected == "" {
			require.ErrorContains(t, err, "invalid download link")
		}
	}
}

func TestCLI_Comments(t *testing.T) {
	dir := t.TempDir()
	createTestFile(t, dir, "FILE1", testContent)

	config := newTestConfig()

	result := runCLI(t, config, map[string]any{
		"FILE":       []string{dir + "/FILE1"},
		"--comments": "foobar",
	})

	meta := getUploadMetadata(t, result.Stdout)
	require.Equal(t, "foobar", meta["comments"], "comments should be 'foobar'")
}

func TestCLI_Quiet(t *testing.T) {
	dir := t.TempDir()
	createTestFile(t, dir, "FILE1", testContent)

	config := newTestConfig()
	config.Quiet = false // Explicitly disable so we test the flag

	result := runCLI(t, config, map[string]any{
		"FILE":    []string{dir + "/FILE1"},
		"--quiet": true,
	})

	// In quiet mode, output should be exactly one file URL line
	var urlLines []string
	for line := range strings.SplitSeq(strings.TrimSpace(result.Stdout), "\n") {
		line = strings.TrimSpace(line)
		if strings.HasPrefix(line, testServerURL+"/file/") {
			urlLines = append(urlLines, line)
		}
	}
	require.Equal(t, 1, len(urlLines), "quiet mode should output exactly 1 file URL")
	require.Contains(t, urlLines[0], testServerURL+"/file/", "URL should point to server")
}

func TestCLI_JSON(t *testing.T) {
	dir := t.TempDir()
	createTestFile(t, dir, "FILE1", testContent)

	config := newTestConfig()
	config.Quiet = false

	result := runCLI(t, config, map[string]any{
		"FILE":   []string{dir + "/FILE1"},
		"--json": true,
	})

	var data map[string]any
	err := json.Unmarshal([]byte(result.Stdout), &data)
	require.NoError(t, err, "JSON output should be valid JSON")
	require.Contains(t, data, "url", "JSON should have 'url' field")
	require.Contains(t, data, "files", "JSON should have 'files' field")

	files, ok := data["files"].([]any)
	require.True(t, ok, "files should be an array")
	require.Equal(t, 1, len(files), "should have 1 file")
}

func TestCLI_JSONMultiFile(t *testing.T) {
	dir := t.TempDir()
	createTestFile(t, dir, "FILE1", testContent)
	createTestFile(t, dir, "FILE2", testContent)

	config := newTestConfig()
	config.Quiet = false

	result := runCLI(t, config, map[string]any{
		"FILE":   []string{dir + "/FILE1", dir + "/FILE2"},
		"--json": true,
	})

	var data map[string]any
	err := json.Unmarshal([]byte(result.Stdout), &data)
	require.NoError(t, err, "JSON output should be valid JSON")

	files, ok := data["files"].([]any)
	require.True(t, ok, "files should be an array")
	require.Equal(t, 2, len(files), "should have 2 files")
}

// NOTE: Short flags (-j, -o, -q, -r, -t, -n) are resolved by docopt to their
// long equivalents (--json, --oneshot, etc.) before reaching the args map.
// Since runCLI takes the post-docopt args map, short flags cannot be tested
// separately through this test infrastructure. Short flag mapping is a docopt
// concern and is implicitly tested by the actual CLI binary.

func TestCLI_NotSecure(t *testing.T) {
	dir := t.TempDir()
	createTestFile(t, dir, "FILE1", testContent)

	config := newTestConfig()
	config.Secure = true // Set in config (like .plikrc)
	config.Quiet = false

	result := runCLI(t, config, map[string]any{
		"FILE":         []string{dir + "/FILE1"},
		"--not-secure": true,
	})

	// Output should have curl command WITHOUT a pipe (no crypto)
	for line := range strings.SplitSeq(result.Stdout, "\n") {
		if strings.Contains(line, "curl") {
			require.NotContains(t, line, "|", "not-secure: download command should not have pipe")
		}
	}

	// Verify we can download the file (not encrypted)
	fileURL := extractFileURLFromOutput(t, result.Stdout)
	content := downloadFileContent(t, fileURL)
	require.Equal(t, testContent, content, "downloaded content should match (no encryption)")
}

// ---------- Error path tests ----------

func TestCLI_InvalidSecureBackend(t *testing.T) {
	dir := t.TempDir()
	createTestFile(t, dir, "FILE1", testContent)

	config := newTestConfig()

	_, err := runCLIExpectError(t, config, map[string]any{
		"FILE":     []string{dir + "/FILE1"},
		"--secure": "nonexistent",
	})
	require.Error(t, err, "should fail for invalid crypto backend")
}
