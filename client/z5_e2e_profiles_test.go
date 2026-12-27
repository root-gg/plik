package main

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"
)

// TestCLI_Profile_Upload verifies that profile settings flow through the full
// upload path. A profile that sets OneShot = true should produce server metadata
// with oneShot: true.
func TestCLI_Profile_Upload(t *testing.T) {
	dir := t.TempDir()
	createTestFile(t, dir, "FILE1", testContent)

	plikrc := filepath.Join(dir, ".plikrc")
	err := os.WriteFile(plikrc, []byte(`
URL = "https://should-be-overridden.example.com"

[Profiles.ogg]
OneShot = true
`), 0600)
	require.NoError(t, err)

	config, err := LoadConfigFromFile(plikrc, "ogg")
	require.NoError(t, err)

	// Override URL to point at the test server
	config.URL = testServerURL
	config.Quiet = true

	result := runCLI(t, config, map[string]any{
		"FILE": []string{dir + "/FILE1"},
	})

	meta := getUploadMetadata(t, result.Stdout)
	require.Equal(t, true, meta["oneShot"], "profile-set OneShot should be reflected in upload metadata")
}

// The web page would ask for a passphrase that doesn't exist
func TestCLI_Profile_Recipient(t *testing.T) {
	dir := t.TempDir()
	createTestFile(t, dir, "FILE1", testContent)

	config := newTestConfig()
	config.Secure = true
	config.SecureMethod = "age"
	config.SecureOptions = map[string]any{"Recipient": "age1ql3z7hjy54pw3hyww5ayyfg7zqgvc7w3j2elw8zmrj2kg5sfn9aqmcac8p"}

	result := runCLI(t, config, map[string]any{
		"FILE": []string{dir + "/FILE1"},
	})

	meta := getUploadMetadata(t, result.Stdout)
	require.Nil(t, meta["e2ee"], "a file encrypted for a recipient has no passphrase")
}

// TestCLI_Profile_Upload_InheritsBase verifies that profile inheritance works
// through the full upload path. A profile that only overrides URL should
// inherit TTL from the base config.
func TestCLI_Profile_Upload_InheritsBase(t *testing.T) {
	dir := t.TempDir()
	createTestFile(t, dir, "FILE1", testContent)

	plikrc := filepath.Join(dir, ".plikrc")
	err := os.WriteFile(plikrc, []byte(`
URL = "https://should-be-overridden.example.com"
TTL = 3600

[Profiles.minimal]
URL = "http://also-overridden.local"
Token = ""
`), 0600)
	require.NoError(t, err)

	config, err := LoadConfigFromFile(plikrc, "minimal")
	require.NoError(t, err)

	config.URL = testServerURL
	config.Quiet = true

	result := runCLI(t, config, map[string]any{
		"FILE": []string{dir + "/FILE1"},
	})

	meta := getUploadMetadata(t, result.Stdout)
	ttl, ok := meta["ttl"].(float64)
	require.True(t, ok, "ttl should be a number")
	require.Equal(t, float64(3600), ttl, "TTL should be inherited from base config")
}

// TestCLI_Profile_Info verifies that info output includes profile information
// when profiles are configured.
func TestCLI_Profile_Info(t *testing.T) {
	dir := t.TempDir()

	plikrc := filepath.Join(dir, ".plikrc")
	err := os.WriteFile(plikrc, []byte(`
URL = "https://should-be-overridden.example.com"

[Profiles.local]
URL = "http://localhost:8080"
Token = ""

[Profiles.work]
URL = "https://plik.work.corp"
Token = ""
`), 0600)
	require.NoError(t, err)

	config, err := LoadConfigFromFile(plikrc, "local")
	require.NoError(t, err)

	config.URL = testServerURL

	output := runInfo(t, config)

	require.Contains(t, output, "Active profile")
	require.Contains(t, output, "local")
	require.Contains(t, output, "Available profiles")
	require.Contains(t, output, "work")
}

// TestCLI_Profile_Info_NoProfile verifies that info output does NOT contain
// profile lines when no profiles are defined.
func TestCLI_Profile_Info_NoProfile(t *testing.T) {
	dir := t.TempDir()

	plikrc := filepath.Join(dir, ".plikrc")
	err := os.WriteFile(plikrc, []byte(`
URL = "https://should-be-overridden.example.com"
`), 0600)
	require.NoError(t, err)

	config, err := LoadConfigFromFile(plikrc, "")
	require.NoError(t, err)

	config.URL = testServerURL

	output := runInfo(t, config)

	require.NotContains(t, output, "Active profile")
	require.NotContains(t, output, "Available profiles")
}

// TestCLI_Profile_DefaultProfile verifies that DefaultProfile is automatically
// selected when no -P flag is given. The default profile sets OneShot = true,
// which should propagate to the upload metadata.
func TestCLI_Profile_DefaultProfile(t *testing.T) {
	dir := t.TempDir()
	createTestFile(t, dir, "FILE1", testContent)

	plikrc := filepath.Join(dir, ".plikrc")
	err := os.WriteFile(plikrc, []byte(`
URL = "https://should-be-overridden.example.com"
DefaultProfile = "oneshot"

[Profiles.oneshot]
OneShot = true
`), 0600)
	require.NoError(t, err)

	// Load without explicit profile — DefaultProfile should kick in
	config, err := LoadConfigFromFile(plikrc, "")
	require.NoError(t, err)
	require.Equal(t, []string{"oneshot"}, config.ActiveProfiles, "DefaultProfile should set ActiveProfiles")
	require.True(t, config.OneShot, "profile OneShot should be merged")

	config.URL = testServerURL
	config.Quiet = true

	result := runCLI(t, config, map[string]any{
		"FILE": []string{dir + "/FILE1"},
	})

	meta := getUploadMetadata(t, result.Stdout)
	require.Equal(t, true, meta["oneShot"], "DefaultProfile-set OneShot should reach server")
}

// TestCLI_Profile_DefaultProfile_OverriddenByCLI verifies that an explicit
// profile name overrides DefaultProfile. DefaultProfile sets OneShot = true,
// but loading with profile "plain" (no OneShot) should produce oneShot: false.
func TestCLI_Profile_DefaultProfile_OverriddenByCLI(t *testing.T) {
	dir := t.TempDir()
	createTestFile(t, dir, "FILE1", testContent)

	plikrc := filepath.Join(dir, ".plikrc")
	err := os.WriteFile(plikrc, []byte(`
URL = "https://should-be-overridden.example.com"
DefaultProfile = "oneshot"

[Profiles.oneshot]
OneShot = true

[Profiles.plain]
URL = "https://also-overridden.example.com"
Token = ""
`), 0600)
	require.NoError(t, err)

	// Load with explicit profile — should override DefaultProfile
	config, err := LoadConfigFromFile(plikrc, "plain")
	require.NoError(t, err)
	require.Equal(t, []string{"plain"}, config.ActiveProfiles, "explicit profile should win over DefaultProfile")
	require.False(t, config.OneShot, "plain profile should not inherit OneShot from oneshot profile")

	config.URL = testServerURL
	config.Quiet = true

	result := runCLI(t, config, map[string]any{
		"FILE": []string{dir + "/FILE1"},
	})

	meta := getUploadMetadata(t, result.Stdout)
	require.Equal(t, false, meta["oneShot"], "explicit -P should override DefaultProfile")
}

// TestCLI_Profile_Composition_Upload verifies that composing two profiles
// produces the correct merged config (last-wins for overlapping fields,
// non-overlapping fields from each profile survive).
func TestCLI_Profile_Composition_Upload(t *testing.T) {
	dir := t.TempDir()
	createTestFile(t, dir, "FILE1", testContent)

	plikrc := filepath.Join(dir, ".plikrc")
	err := os.WriteFile(plikrc, []byte(`
URL = "https://should-be-overridden.example.com"

[Profiles.oneshot]
OneShot = true

[Profiles.removable]
Removable = true
`), 0600)
	require.NoError(t, err)

	// Compose: oneshot first, then removable — both flags should be set
	config, err := LoadConfigFromFile(plikrc, "oneshot,removable")
	require.NoError(t, err)
	require.True(t, config.OneShot, "OneShot from first profile should survive")
	require.True(t, config.Removable, "Removable from second profile should be set")
	require.Equal(t, []string{"oneshot", "removable"}, config.ActiveProfiles)

	config.URL = testServerURL
	config.Quiet = true

	result := runCLI(t, config, map[string]any{
		"FILE": []string{dir + "/FILE1"},
	})

	meta := getUploadMetadata(t, result.Stdout)
	require.Equal(t, true, meta["oneShot"], "composed oneShot should reach server")
	require.Equal(t, true, meta["removable"], "composed removable should reach server")
}

// TestCLI_Profile_Composition_DefaultProfile verifies that DefaultProfile
// supports comma-separated names for composition.
func TestCLI_Profile_Composition_DefaultProfile(t *testing.T) {
	dir := t.TempDir()
	createTestFile(t, dir, "FILE1", testContent)

	plikrc := filepath.Join(dir, ".plikrc")
	err := os.WriteFile(plikrc, []byte(`
URL = "https://should-be-overridden.example.com"
DefaultProfile = "oneshot,removable"

[Profiles.oneshot]
OneShot = true

[Profiles.removable]
Removable = true
`), 0600)
	require.NoError(t, err)

	config, err := LoadConfigFromFile(plikrc, "")
	require.NoError(t, err)
	require.True(t, config.OneShot, "OneShot from composed DefaultProfile")
	require.True(t, config.Removable, "Removable from composed DefaultProfile")
	require.Equal(t, []string{"oneshot", "removable"}, config.ActiveProfiles)

	config.URL = testServerURL
	config.Quiet = true

	result := runCLI(t, config, map[string]any{
		"FILE": []string{dir + "/FILE1"},
	})

	meta := getUploadMetadata(t, result.Stdout)
	require.Equal(t, true, meta["oneShot"], "composed oneShot from DefaultProfile should reach server")
	require.Equal(t, true, meta["removable"], "composed removable from DefaultProfile should reach server")
}
