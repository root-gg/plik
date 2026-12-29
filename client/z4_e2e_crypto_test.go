package main

import (
	"bytes"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"filippo.io/age"
	"github.com/stretchr/testify/require"
)

// ---------- OpenSSL tests ----------

func TestCLI_OpenSSL_AutoPassphrase(t *testing.T) {
	requireBinary(t, "openssl")

	dir := t.TempDir()
	createTestFile(t, dir, "FILE1", testContent)

	config := newTestConfig()
	config.Quiet = false

	result := runCLI(t, config, map[string]any{
		"FILE":     []string{dir + "/FILE1"},
		"--secure": "openssl",
	})

	// Stderr should contain the auto-generated passphrase
	require.Contains(t, result.Stderr, "Passphrase : ",
		"stderr should display the auto-generated passphrase")

	// Stdout should contain the download command with the passphrase
	require.Contains(t, result.Stdout, "openssl")
	require.Contains(t, result.Stdout, "pass:",
		"download command should contain passphrase")

	// Extract passphrase from stderr and verify it matches the download command
	for line := range strings.SplitSeq(result.Stderr, "\n") {
		if after, ok := strings.CutPrefix(strings.TrimSpace(line), "Passphrase : "); ok {
			require.Contains(t, result.Stdout, after,
				"download command passphrase should match displayed passphrase")
			break
		}
	}
}

func TestCLI_OpenSSL_CustomPassphrase(t *testing.T) {
	requireBinary(t, "openssl")

	dir := t.TempDir()
	createTestFile(t, dir, "FILE1", testContent)

	for _, option := range []any{"foobar", nil} { // Without the option, .plikrc has the passphrase
		config := newTestConfig()
		config.Quiet = false
		if option == nil {
			config.SecureOptions["Passphrase"] = "foobar"
		}
		result := runCLI(t, config, map[string]any{
			"FILE":         []string{dir + "/FILE1"},
			"--secure":     "openssl",
			"--passphrase": option,
		})

		// Custom passphrase should NOT trigger "Passphrase : " display
		require.NotContains(t, result.Stderr, "Passphrase : ",
			"custom passphrase should not be displayed to stderr")

		// But the download command should contain it
		require.Contains(t, result.Stdout, "pass:foobar",
			"download command should contain custom passphrase")

		// Full decrypt round-trip
		encBytes := downloadFileBytes(t, extractFileURLFromOutput(t, result.Stdout))
		require.Equal(t, testContent, string(opensslDecrypt(t, encBytes, "foobar")))
	}
}

func TestCLI_PromptedPassphrase(t *testing.T) {
	decryptByMethod := map[string]func(t *testing.T, encrypted []byte, passphrase string) []byte{
		"age":     agePassphraseDecrypt,
		"openssl": opensslDecrypt,
	}
	for method, decrypt := range decryptByMethod {
		t.Run(method, func(t *testing.T) {
			if method == "openssl" {
				requireBinary(t, "openssl")
			}

			dir := t.TempDir()
			createTestFile(t, dir, "FILE1", testContent)

			// Type "foobar"
			r, w, err := os.Pipe()
			require.NoError(t, err)
			oldStdin := os.Stdin
			os.Stdin = r
			t.Cleanup(func() { os.Stdin = oldStdin })
			_, err = w.Write([]byte("foobar\n"))
			require.NoError(t, err)
			require.NoError(t, w.Close())

			config := newTestConfig()
			config.Quiet = false

			result := runCLI(t, config, map[string]any{
				"FILE":         []string{dir + "/FILE1"},
				"--secure":     method,
				"--passphrase": "-",
			})
			encrypted := downloadFileBytes(t, extractFileURLFromOutput(t, result.Stdout))
			require.Equal(t, testContent, string(decrypt(t, encrypted, "foobar")))
		})
	}
}

// Stdin is the content to upload, its first line must not become the passphrase
func TestCLI_PromptedPassphraseStdin(t *testing.T) {
	config := newTestConfig()
	config.DisableStdin = false
	config.SecureOptions["Passphrase"] = "-" // From .plikrc

	_, err := runCLIExpectError(t, config, map[string]any{
		"FILE": []string{},
		"-s":   true,
	})
	require.ErrorContains(t, err, "can't ask for a passphrase without a terminal")
}

func TestCLI_OpenSSL_CustomCipher(t *testing.T) {
	requireBinary(t, "openssl")

	dir := t.TempDir()
	createTestFile(t, dir, "FILE1", testContent)

	config := newTestConfig()
	config.Quiet = false

	result := runCLI(t, config, map[string]any{
		"FILE":         []string{dir + "/FILE1"},
		"--secure":     "openssl",
		"--cipher":     "aes-128-cbc",
		"--passphrase": "test",
	})

	require.Contains(t, result.Stdout, "aes-128-cbc",
		"download command should reference the custom cipher")
}

func TestCLI_OpenSSL_CustomOptions(t *testing.T) {
	requireBinary(t, "openssl")

	dir := t.TempDir()
	createTestFile(t, dir, "FILE1", testContent)

	config := newTestConfig()
	config.Quiet = false

	result := runCLI(t, config, map[string]any{
		"FILE":             []string{dir + "/FILE1"},
		"--secure":         "openssl",
		"--secure-options": "-a",
	})

	// Download the encrypted file and verify it's base64 encoded (ASCII text)
	fileURL := extractFileURLFromOutput(t, result.Stdout)
	encrypted := downloadFileContent(t, fileURL)

	// Base64 encoded content should be printable ASCII
	for _, c := range encrypted {
		if c > 127 {
			// Binary content found — the -a flag should have made it base64
			t.Fatalf("expected base64 (ASCII) content with -a option, got binary at char %d", c)
		}
	}
}

// ---------- Age tests ----------

func TestCLI_Age_AutoPassphrase(t *testing.T) {
	requireBinary(t, "age")

	dir := t.TempDir()
	createTestFile(t, dir, "FILE1", testContent)

	config := newTestConfig()
	config.Quiet = false

	result := runCLI(t, config, map[string]any{
		"FILE":     []string{dir + "/FILE1"},
		"--secure": "age",
	})

	// Stderr should contain the auto-generated passphrase
	require.Contains(t, result.Stderr, "Passphrase : ",
		"stderr should display the auto-generated passphrase")

	// Stdout should contain the age decrypt command
	require.Contains(t, result.Stdout, "age --decrypt",
		"output should contain age decrypt command")

	// Verify the uploaded file has age encryption header
	fileURL := extractFileURLFromOutput(t, result.Stdout)
	encBytes := downloadFileBytes(t, fileURL)
	require.True(t, strings.HasPrefix(string(encBytes), "age-encryption.org"),
		"encrypted file should start with age-encryption.org header")

	// Full round-trip: extract passphrase from stderr and decrypt
	var passphrase string
	for line := range strings.SplitSeq(result.Stderr, "\n") {
		if after, ok := strings.CutPrefix(strings.TrimSpace(line), "Passphrase : "); ok {
			passphrase = strings.TrimSpace(after)
			break
		}
	}
	require.NotEmpty(t, passphrase, "should have extracted passphrase from stderr")

	decrypted := agePassphraseDecrypt(t, encBytes, passphrase)
	require.Equal(t, testContent, string(decrypted),
		"decrypted content should match original")
}

func TestCLI_Age_CustomPassphrase(t *testing.T) {
	requireBinary(t, "age")

	dir := t.TempDir()
	createTestFile(t, dir, "FILE1", testContent)

	config := newTestConfig()
	config.Quiet = false

	result := runCLI(t, config, map[string]any{
		"FILE":         []string{dir + "/FILE1"},
		"--secure":     "age",
		"--passphrase": "foobar",
	})

	// Custom passphrase should NOT trigger "Passphrase : " display
	require.NotContains(t, result.Stderr, "Passphrase : ",
		"custom passphrase should not be displayed to stderr")

	require.Contains(t, result.Stdout, "age --decrypt",
		"output should contain age decrypt command")

	// Full decrypt round-trip
	fileURL := extractFileURLFromOutput(t, result.Stdout)
	encBytes := downloadFileBytes(t, fileURL)
	require.True(t, strings.HasPrefix(string(encBytes), "age-encryption.org"),
		"encrypted file should start with age-encryption.org header")

	decrypted := agePassphraseDecrypt(t, encBytes, "foobar")
	require.Equal(t, testContent, string(decrypted))
}

func TestCLI_Age_Recipient(t *testing.T) {
	requireBinary(t, "age")
	requireBinary(t, "age-keygen")

	dir := t.TempDir()
	createTestFile(t, dir, "FILE1", testContent)

	// Generate age keypair
	identityPath := filepath.Join(dir, "age_identity.txt")
	cmd := exec.Command("age-keygen", "-o", identityPath)
	out, err := cmd.CombinedOutput()
	require.NoError(t, err, "age-keygen failed: %s", string(out))

	// Extract public key from identity file
	identityData, err := os.ReadFile(identityPath)
	require.NoError(t, err)

	var recipient string
	for line := range strings.SplitSeq(string(identityData), "\n") {
		if after, ok := strings.CutPrefix(line, "# public key: "); ok {
			recipient = after
			break
		}
	}
	require.NotEmpty(t, recipient, "should have extracted age public key")

	config := newTestConfig()
	config.Quiet = false

	result := runCLI(t, config, map[string]any{
		"FILE":        []string{dir + "/FILE1"},
		"--secure":    "age",
		"--recipient": recipient,
	})

	// Recipient mode should NOT display any passphrase
	require.NotContains(t, result.Stderr, "Passphrase : ",
		"recipient mode should not display a passphrase")

	// Download and decrypt with identity file
	fileURL := extractFileURLFromOutput(t, result.Stdout)
	encrypted := downloadFileContent(t, fileURL)

	encFile := filepath.Join(dir, "encrypted")
	require.NoError(t, os.WriteFile(encFile, []byte(encrypted), 0644))

	decryptCmd := exec.Command("age", "--decrypt", "-i", identityPath, encFile)
	decrypted, err := decryptCmd.Output()
	require.NoError(t, err, "age decrypt failed")
	require.Equal(t, testContent, string(decrypted))
}

// agePassphraseDecrypt decrypts age scrypt-encrypted data using the Go library.
// The age CLI prompts on tty and can't be scripted, so we use the library directly.
func agePassphraseDecrypt(t *testing.T, encBytes []byte, passphrase string) []byte {
	t.Helper()

	identity, err := age.NewScryptIdentity(passphrase)
	require.NoError(t, err)

	reader, err := age.Decrypt(bytes.NewReader(encBytes), identity)
	require.NoError(t, err, "age decrypt failed")

	decrypted, err := io.ReadAll(reader)
	require.NoError(t, err)
	return decrypted
}

// opensslDecrypt decrypts data using the openssl CLI with the default
// cipher (aes-256-cbc) and options (-md sha512 -pbkdf2 -iter 120000)
// matching the openssl backend's defaults.
func opensslDecrypt(t *testing.T, encBytes []byte, passphrase string) []byte {
	t.Helper()

	decryptCmd := exec.Command("openssl", "aes-256-cbc", "-d",
		"-pass", "pass:"+passphrase,
		"-md", "sha512", "-pbkdf2", "-iter", "120000")
	decryptCmd.Stdin = bytes.NewReader(encBytes)
	var stdout, stderr bytes.Buffer
	decryptCmd.Stdout = &stdout
	decryptCmd.Stderr = &stderr
	err := decryptCmd.Run()
	require.NoError(t, err, "openssl decrypt failed: %s", stderr.String())
	return stdout.Bytes()
}
