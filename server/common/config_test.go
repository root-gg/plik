package common

import (
	"bytes"
	"crypto/tls"
	"net"
	"os"
	"path/filepath"
	"testing"

	"github.com/root-gg/logger"

	"github.com/iancoleman/strcase"

	"github.com/stretchr/testify/require"
)

func TestToScreamingSnakeCase(t *testing.T) {
	require.Equal(t, "DEBUG_REQUESTS", strcase.ToScreamingSnake("DebugRequests"))
	require.Equal(t, "DEFAULT_TTL", strcase.ToScreamingSnake("DefaultTTL"))
	require.Equal(t, "GOOGLE_API_CLIENT_ID", strcase.ToScreamingSnake("GoogleAPIClientID"))
}

// Test loading the default configuration
func TestLoadConfig(t *testing.T) {
	config, err := LoadConfiguration("../plikd.cfg")
	require.NoError(t, err, "unable to load config")
	require.Equal(t, "https://eu.api.ovh.com/1.0", config.OvhAPIEndpoint)
}

func TestLoadConfigNotFound(t *testing.T) {
	_, err := LoadConfiguration("invalid_config_path")
	require.Error(t, err, "unable to load config")
}

func TestInitializeConfigUploadWhitelist(t *testing.T) {
	config := NewConfiguration()
	config.UploadWhitelist = []string{"1.1.1.1", "127.0.0.0/24", "127.0.0.10/24"}

	err := config.Initialize()
	require.NoError(t, err, "unable to initialize invalid config")

	require.Equal(t, len(config.UploadWhitelist), len(config.uploadWhitelist), "invalid parsed upload whitelist length")
	require.Equal(t, config.UploadWhitelist[0]+"/32", config.uploadWhitelist[0].String(), "invalid parsed upload IP")
	require.Equal(t, config.UploadWhitelist[1], config.uploadWhitelist[1].String(), "invalid parsed upload IP")
	require.Equal(t, config.UploadWhitelist[1], config.uploadWhitelist[2].String(), "invalid parsed upload IP")

	config = NewConfiguration()
	config.UploadWhitelist = []string{"foo", "bar", "baz"}

	err = config.Initialize()
	RequireError(t, err, "failed to parse upload whitelist")
}

func TestIsWhitelisted(t *testing.T) {
	config := NewConfiguration()

	require.True(t, config.IsWhitelisted(nil), "no whitelist should be always ok")
	require.True(t, config.IsWhitelisted(net.ParseIP("1.2.3.4").To4()), "no whitelist should be always ok")
	require.True(t, config.IsWhitelisted(net.ParseIP("1234::1").To16()), "no whitelist should be always ok")

	config.UploadWhitelist = []string{"1.1.1.1", "127.0.0.0/24", "1234::/64", "2001:db8::1"}
	err := config.Initialize()
	require.NoError(t, err, "unable to initialize invalid config")

	require.False(t, config.IsWhitelisted(nil), "should not be whitelisted")
	require.False(t, config.IsWhitelisted(net.ParseIP("1.2.3.4").To4()), "should not be whitelisted")
	require.False(t, config.IsWhitelisted(net.ParseIP("666::").To16()), "should not be whitelisted")

	require.True(t, config.IsWhitelisted(net.ParseIP("1.1.1.1").To4()), "no be whitelisted")
	require.True(t, config.IsWhitelisted(net.ParseIP("127.0.0.42").To4()), "no be whitelisted")
	require.True(t, config.IsWhitelisted(net.ParseIP("1234::42").To16()), "no be whitelisted")
	require.True(t, config.IsWhitelisted(net.ParseIP("2001:db8::1").To16()), "should be whitelisted")
	require.False(t, config.IsWhitelisted(net.ParseIP("2001:db8::2").To16()), "should not be whitelisted")
}

func TestInitializeConfigAuthentication(t *testing.T) {
	config := NewConfiguration()
	config.FeatureAuthentication = FeatureEnabled
	config.GoogleAPIClientID = "google_api_client_id"
	config.GoogleAPISecret = "google_api_secret"
	config.OvhAPIKey = "ovh_api_key"
	config.OvhAPISecret = "ovh_api_secret"

	err := config.Initialize()
	require.NoError(t, err, "unable to initialize config")
}

func TestInitializeConfigAuthenticationNoMethod(t *testing.T) {
	// Auth enabled but local login disabled and no OAuth configured → should fail
	config := NewConfiguration()
	config.FeatureAuthentication = FeatureEnabled
	config.FeatureLocalLogin = FeatureDisabled

	err := config.Initialize()
	RequireError(t, err, "no login provider is available")

	// Auth forced but local login disabled and no OAuth configured → should fail
	config = NewConfiguration()
	config.FeatureAuthentication = FeatureForced
	config.FeatureLocalLogin = FeatureDisabled

	err = config.Initialize()
	RequireError(t, err, "no login provider is available")

	// Auth disabled → should be fine regardless
	config = NewConfiguration()
	config.FeatureAuthentication = FeatureDisabled

	err = config.Initialize()
	require.NoError(t, err, "should be able to initialize with auth disabled")
	require.False(t, config.LocalAuthentication)

	// Auth enabled + local login enabled → should be fine
	config = NewConfiguration()
	config.FeatureAuthentication = FeatureEnabled
	config.FeatureLocalLogin = FeatureEnabled

	err = config.Initialize()
	require.NoError(t, err, "should be able to initialize with local login")
}

func TestInitializeConfigDefaultAdmin(t *testing.T) {
	for _, test := range []struct {
		name           string
		authentication string
		localLogin     string
		login          string
		password       string
		err            string
	}{
		{"valid", FeatureEnabled, FeatureEnabled, "admin", "s3cr3tpass", ""},
		{"password generated at startup", FeatureEnabled, FeatureEnabled, "admin", "", ""},
		{"no authentication", FeatureDisabled, FeatureEnabled, "admin", "", "DefaultAdminLogin is set but FeatureAuthentication is disabled"},
		{"no local login", FeatureEnabled, FeatureDisabled, "admin", "", "DefaultAdminLogin is set but FeatureLocalLogin is disabled"},
		{"login too short", FeatureEnabled, FeatureEnabled, "adm", "", "DefaultAdminLogin is too short"},
		{"password too short", FeatureEnabled, FeatureEnabled, "admin", "1234567", "DefaultAdminPassword is too short"},
	} {
		t.Run(test.name, func(t *testing.T) {
			config := NewConfiguration()
			config.FeatureAuthentication = test.authentication
			config.FeatureLocalLogin = test.localLogin
			config.DefaultAdminLogin = test.login
			config.DefaultAdminPassword = test.password

			err := config.Initialize()
			if test.err != "" {
				RequireError(t, err, test.err)
				return
			}
			require.NoError(t, err)
		})
	}
}

func TestInitializeConfigPlikDomain(t *testing.T) {
	config := NewConfiguration()
	config.PlikDomain = "https://plik.root.gg"

	err := config.Initialize()
	require.NoError(t, err, "unable to initialize config")
	require.NotNil(t, config.GetPlikDomain())
	require.Equal(t, "plik.root.gg", config.GetPlikDomain().Host)
}

func TestInitializeConfigInvalidPlikDomain(t *testing.T) {
	config := NewConfiguration()
	config.PlikDomain = ":/invalid"

	err := config.Initialize()
	require.Error(t, err, "able to initialize invalid config")
}

func TestInitializeConfigDownloadDomain(t *testing.T) {
	config := NewConfiguration()
	config.DownloadDomain = "https://dl.plik.root.gg"

	err := config.Initialize()
	require.NoError(t, err, "unable to initialize config")
	require.Equal(t, config.DownloadDomain, config.GetDownloadDomain().String(), "invalid download domain")
}

func TestInitializeConfigPlikDomainEqualsDownloadDomain(t *testing.T) {
	config := NewConfiguration()
	config.PlikDomain = "https://plik.root.gg"
	config.DownloadDomain = "https://plik.root.gg"

	err := config.Initialize()
	RequireError(t, err, "PlikDomain and DownloadDomain must be different domains")
}

func TestInitializeConfigPlikDomainEqualsDownloadDomainAlias(t *testing.T) {
	config := NewConfiguration()
	config.PlikDomain = "https://plik.root.gg"
	config.DownloadDomain = "https://dl.plik.root.gg"
	config.DownloadDomainAlias = []string{"https://plik.root.gg"}

	err := config.Initialize()
	RequireError(t, err, "PlikDomain and DownloadDomain must be different domains")
}

func TestInitializeConfigInvalidDownloadDomain(t *testing.T) {
	config := NewConfiguration()
	config.DownloadDomain = ":/invalid"

	err := config.Initialize()
	require.Error(t, err, "able to initialize invalid config")
}

func TestInitializeInvalidDefaultTTL(t *testing.T) {
	config := NewConfiguration()
	config.DefaultTTL = 10 * 86400
	config.MaxTTL = 1 * 86400

	err := config.Initialize()
	require.Error(t, err, "able to initialize invalid config")
}

func TestInitializeInfiniteMaxTTL(t *testing.T) {
	config := NewConfiguration()
	config.DefaultTTL = 10 * 86400
	config.MaxTTL = -1

	err := config.Initialize()
	require.NoError(t, err, "unable to initialize valid config")
}

func TestLoadConfigurationLimits(t *testing.T) {
	for name, test := range map[string]struct {
		file     string
		env      map[string]string
		expected int64
	}{
		"default":                 {expected: 10e9},
		"text":                    {file: `MaxFileSize = "5GB"`, expected: 5e9},
		"number":                  {file: `MaxFileSize = 42`, expected: 42},
		"unlimited":               {file: `MaxFileSize = "unlimited"`, expected: -1},
		"negative number":         {file: `MaxFileSize = -1`, expected: -1},
		"old name":                {file: `MaxFileSizeStr = "5GB"`, expected: 5e9},
		"old name wins":           {file: "MaxFileSize = 42\nMaxFileSizeStr = \"5GB\"", expected: 5e9},
		"environment":             {file: `MaxFileSizeStr = "5GB"`, env: map[string]string{"MAX_FILE_SIZE": "1GB"}, expected: 1e9},
		"environment, old name":   {file: `MaxFileSize = "5GB"`, env: map[string]string{"MAX_FILE_SIZE_STR": "1GB"}, expected: 1e9},
		"environment, empty":      {file: `MaxFileSize = "5GB"`, env: map[string]string{"MAX_FILE_SIZE": ""}, expected: 5e9},
		"environment, both names": {env: map[string]string{"MAX_FILE_SIZE": "2GB", "MAX_FILE_SIZE_STR": "1GB"}, expected: 1e9},
		"environment, empty old":  {env: map[string]string{"MAX_FILE_SIZE": "2GB", "MAX_FILE_SIZE_STR": ""}, expected: 2e9},
	} {
		t.Run(name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "plikd.cfg")
			require.NoError(t, os.WriteFile(path, []byte(test.file), 0600))
			for key, value := range test.env {
				t.Setenv(envPrefix+key, value)
			}

			config, err := LoadConfiguration(path)
			require.NoError(t, err)
			require.Equal(t, test.expected, config.MaxFileSize)
		})
	}
}

func TestLoadConfigurationAllLimits(t *testing.T) {
	path := filepath.Join(t.TempDir(), "plikd.cfg")
	require.NoError(t, os.WriteFile(path, []byte("MaxUserSize = \"1GB\"\nDefaultTTL = \"1d\"\nMaxTTL = 172800\nStreamTimeout = \"10m\""), 0600))

	config, err := LoadConfiguration(path)
	require.NoError(t, err)
	require.Equal(t, int64(1e9), config.MaxUserSize)
	require.Equal(t, 86400, config.DefaultTTL)
	require.Equal(t, 172800, config.MaxTTL)
	require.Equal(t, 600, config.StreamTimeout)

	t.Setenv(envPrefix+"MAX_USER_SIZE", "2GB")
	t.Setenv(envPrefix+"DEFAULT_TTL", "2d")
	t.Setenv(envPrefix+"MAX_TTL", "3d")
	t.Setenv(envPrefix+"STREAM_TIMEOUT", "0")
	config, err = LoadConfiguration(path)
	require.NoError(t, err)
	require.Equal(t, int64(2e9), config.MaxUserSize)
	require.Equal(t, 2*86400, config.DefaultTTL)
	require.Equal(t, 3*86400, config.MaxTTL)
	require.Equal(t, 0, config.StreamTimeout)
}

func TestDisableAutoClean(t *testing.T) {
	config := NewConfiguration()
	require.True(t, config.IsAutoClean(), "invalid auto clean status")
	config.AutoClean(false)
	require.False(t, config.IsAutoClean(), "invalid auto clean status")
}

func TestGetServerUrl(t *testing.T) {
	config := NewConfiguration()
	require.Equal(t, "http://127.0.0.1:8080", config.GetServerURL().String(), "invalid server url")
	config.SslEnabled = true
	require.Equal(t, "https://127.0.0.1:8080", config.GetServerURL().String(), "invalid server url")
	config.ListenAddress = "1.1.1.1"
	require.Equal(t, "https://1.1.1.1:8080", config.GetServerURL().String(), "invalid server url")
	config.Path = "/root"
	require.Equal(t, "https://1.1.1.1:8080/root", config.GetServerURL().String(), "invalid server url")
}

func TestGetServerUrlWithPlikDomain(t *testing.T) {
	config := NewConfiguration()
	config.PlikDomain = "https://plik.root.gg"
	err := config.Initialize()
	require.NoError(t, err)
	require.Equal(t, "https://plik.root.gg", config.GetServerURL().String())

	config.Path = "/sub"
	require.Equal(t, "https://plik.root.gg/sub", config.GetServerURL().String())
}

func TestConfiguration_EnvironmentOverride(t *testing.T) {
	defer func() {
		_ = os.Unsetenv(envPrefix + "DEBUG")
		_ = os.Unsetenv(envPrefix + "LISTEN_ADDRESS")
		_ = os.Unsetenv(envPrefix + "MAX_FILE_SIZE")
		_ = os.Unsetenv(envPrefix + "UPLOAD_WHITELIST")
		_ = os.Unsetenv(envPrefix + "METADATA_BACKEND_CONFIG")
	}()

	err := os.Setenv(envPrefix+"DEBUG", "true")
	require.NoError(t, err)

	err = os.Setenv(envPrefix+"LISTEN_ADDRESS", "1.2.3.4")
	require.NoError(t, err)

	err = os.Setenv(envPrefix+"MAX_FILE_SIZE", "42")
	require.NoError(t, err)

	err = os.Setenv(envPrefix+"UPLOAD_WHITELIST", "[\"127.0.0.1\"]")
	require.NoError(t, err)

	err = os.Setenv(envPrefix+"METADATA_BACKEND_CONFIG", "{\"path\": \"files\"}")
	require.NoError(t, err)

	config := NewConfiguration()
	err = config.EnvironmentOverride()
	require.NoError(t, err)
	err = config.Initialize()
	require.NoError(t, err)

	require.True(t, config.Debug)
	require.Equal(t, "1.2.3.4", config.ListenAddress)
	require.Equal(t, int64(42), config.MaxFileSize)
	require.EqualValues(t, []string{"127.0.0.1"}, config.UploadWhitelist)
	require.EqualValues(t, map[string]any{"path": "files"}, config.MetadataBackendConfig)
}

func TestConfiguration_EnvironmentUnknown(t *testing.T) {
	t.Setenv(envPrefix+"CONFIG", "plikd.cfg")
	t.Setenv(envPrefix+"FEATURE_E_2_EE", "forced")
	t.Setenv(envPrefix+"FEATURE_E2EE", "forced")

	config := NewConfiguration()
	output := &bytes.Buffer{}
	config.LogOutput = output

	require.NoError(t, config.EnvironmentOverride())
	require.Equal(t, "[WARNING] Unknown environment variable PLIKD_FEATURE_E2EE is ignored\n", output.String())
}

func TestConfiguration_NewLogger(t *testing.T) {
	config := NewConfiguration()
	log := config.NewLogger()
	require.NotNil(t, log, "invalid nil logger")
	require.Equal(t, logger.INFO, log.MinLevel, "invalid logger level")

	config.Debug = true
	log = config.NewLogger()
	require.Equal(t, logger.DEBUG, log.MinLevel, "invalid logger level")
}

func TestNewConfiguration_InitializeDebugCompat(t *testing.T) {
	config := NewConfiguration()
	config.LogLevel = "DEBUG"
	err := config.Initialize()
	require.NoError(t, err, "initialize error")
	require.True(t, config.Debug)
	require.True(t, config.DebugRequests)
}

func TestParseTTL(t *testing.T) {
	TTL, err := ParseTTL("60")
	require.NoError(t, err, "parse ttl error")
	require.Equal(t, 60, TTL)

	TTL, err = ParseTTL("60s")
	require.NoError(t, err, "parse ttl error")
	require.Equal(t, 60, TTL)

	TTL, err = ParseTTL("30d")
	require.NoError(t, err, "parse ttl error")
	require.Equal(t, 86400*30, TTL)

	TTL, err = ParseTTL("720h")
	require.NoError(t, err, "parse ttl error")
	require.Equal(t, 3600*720, TTL)

	TTL, err = ParseTTL("4w")
	require.NoError(t, err, "parse ttl error")
	require.Equal(t, 86400*28, TTL)

	TTL, err = ParseTTL("-1")
	require.NoError(t, err, "parse ttl error")
	require.Equal(t, -1, TTL)

	TTL, err = ParseTTL("-10d")
	require.NoError(t, err, "parse ttl error")
	require.Equal(t, -1, TTL)

	TTL, err = ParseTTL("foo")
	RequireError(t, err, "unable to parse TTL")
}

func TestConfiguration_GetSessionTimeout(t *testing.T) {
	config := NewConfiguration()
	require.Equal(t, 0, config.GetSessionTimeout())

	err := config.Initialize()
	require.NoError(t, err)
	require.Equal(t, 365*24*60*60, config.GetSessionTimeout())

	config = NewConfiguration()
	config.SessionTimeout = "30d"
	err = config.Initialize()
	require.NoError(t, err)
	require.Equal(t, 30*24*60*60, config.GetSessionTimeout())

	config = NewConfiguration()
	config.SessionTimeout = ""
	err = config.Initialize()
	RequireError(t, err, "unable to parse SessionTimeout")

	config = NewConfiguration()
	config.SessionTimeout = "-1"
	err = config.Initialize()
	RequireError(t, err, "invalid negative or zero value for SessionTimeout")

	config = NewConfiguration()
	config.SessionTimeout = "azerty"
	err = config.Initialize()
	RequireError(t, err, "unable to parse SessionTimeout")
}

func TestConfiguration_GetStreamTimeout(t *testing.T) {
	config := NewConfiguration()
	err := config.Initialize()
	require.NoError(t, err)
	require.Equal(t, 5*60, config.GetStreamTimeout()) // default

	config = NewConfiguration()
	config.StreamTimeoutStr = "10m"
	err = config.Initialize()
	require.NoError(t, err)
	require.Equal(t, 10*60, config.GetStreamTimeout())

	config = NewConfiguration()
	config.StreamTimeoutStr = "0"
	err = config.Initialize()
	require.NoError(t, err)
	require.Equal(t, 0, config.GetStreamTimeout()) // disabled

	config = NewConfiguration()
	config.StreamTimeoutStr = "azerty"
	err = config.Initialize()
	RequireError(t, err, "unable to parse StreamTimeout")

	config = NewConfiguration()
	config.StreamTimeoutStr = "-1"
	err = config.Initialize()
	RequireError(t, err, "invalid negative value for StreamTimeout")
}

func TestConfiguration_GetPath(t *testing.T) {
	config := NewConfiguration()
	require.Equal(t, "/", config.GetPath())
	config.Path = "/path"
	require.Equal(t, "/path", config.GetPath())
}

func TestConfiguration_IsValidDownloadDomain(t *testing.T) {
	config := NewConfiguration()
	err := config.Initialize()
	require.NoError(t, err)

	require.Nil(t, config.downloadDomainURL)
	require.True(t, config.IsValidDownloadDomain("plik.root.gg"))
	require.True(t, config.IsValidDownloadDomain("invalid.domain"))

	config = NewConfiguration()
	config.DownloadDomain = "https://plik.root.gg"
	err = config.Initialize()
	require.NoError(t, err)

	require.NotNil(t, config.downloadDomainURL)
	require.True(t, config.IsValidDownloadDomain("plik.root.gg"))
	require.False(t, config.IsValidDownloadDomain("invalid.domain"))

	config = NewConfiguration()
	config.DownloadDomain = "https://plik.root.gg"
	config.DownloadDomainAlias = []string{"https://dl.root.gg"}
	err = config.Initialize()
	require.NoError(t, err)

	require.NotNil(t, config.downloadDomainURL)
	require.NotEmpty(t, config.downloadDomainURLAlias)
	require.True(t, config.IsValidDownloadDomain("plik.root.gg"))
	require.True(t, config.IsValidDownloadDomain("dl.root.gg"))
	require.False(t, config.IsValidDownloadDomain("invalid.domain"))
}

func TestConfiguration_GetCORSOrigin(t *testing.T) {
	// No domains → no CORS
	config := NewConfiguration()
	err := config.Initialize()
	require.NoError(t, err)
	require.Equal(t, "", config.GetCORSOrigin())

	// PlikDomain only → no CORS
	config = NewConfiguration()
	config.PlikDomain = "https://plik.root.gg"
	err = config.Initialize()
	require.NoError(t, err)
	require.Equal(t, "", config.GetCORSOrigin())

	// Both → CORS returns PlikDomain
	config = NewConfiguration()
	config.PlikDomain = "https://plik.root.gg"
	config.DownloadDomain = "https://dl.plik.root.gg"
	err = config.Initialize()
	require.NoError(t, err)
	require.Equal(t, "https://plik.root.gg", config.GetCORSOrigin())
}

func TestGetTlsVersionDefault(t *testing.T) {
	config := NewConfiguration()
	require.Equal(t, uint16(tls.VersionTLS12), config.GetTlsVersion(), "default TLS version should be TLS 1.2")
}

func TestGetTlsVersionAllValues(t *testing.T) {
	config := NewConfiguration()

	config.TlsVersion = "tlsv10"
	require.Equal(t, uint16(tls.VersionTLS10), config.GetTlsVersion())

	config.TlsVersion = "tlsv11"
	require.Equal(t, uint16(tls.VersionTLS11), config.GetTlsVersion())

	config.TlsVersion = "tlsv12"
	require.Equal(t, uint16(tls.VersionTLS12), config.GetTlsVersion())

	config.TlsVersion = "tlsv13"
	require.Equal(t, uint16(tls.VersionTLS13), config.GetTlsVersion())

	// Unknown value should default to TLS 1.2
	config.TlsVersion = "invalid"
	require.Equal(t, uint16(tls.VersionTLS12), config.GetTlsVersion())
}

func TestAssumeHTTPS(t *testing.T) {
	for _, test := range []struct {
		name     string
		set      func(config *Configuration)
		expected bool
	}{
		{"default", func(config *Configuration) {}, false},
		{"AssumeHTTPS", func(config *Configuration) { config.AssumeHTTPS = true }, true},
		{"SslEnabled", func(config *Configuration) { config.SslEnabled = true }, true},
		{"https PlikDomain", func(config *Configuration) { config.PlikDomain = "https://plik.root.gg" }, true},
		{"http PlikDomain", func(config *Configuration) { config.PlikDomain = "http://plik.root.gg" }, false},
		{"deprecated EnhancedWebSecurity", func(config *Configuration) { config.EnhancedWebSecurity = true }, true},
	} {
		t.Run(test.name, func(t *testing.T) {
			config := NewConfiguration()
			test.set(config)
			require.NoError(t, config.Initialize())
			require.Equal(t, test.expected, config.AssumeHTTPS)
		})
	}
}

// ── Domain Path Stripping ──────────────────────────────────────────────────

func TestInitialize_PlikDomainWithPath_StripsPath(t *testing.T) {
	config := NewConfiguration()
	config.PlikDomain = "https://plik.root.gg/badpath"
	err := config.Initialize()
	require.NoError(t, err)
	// Path component should be removed
	require.Equal(t, "https://plik.root.gg", config.PlikDomain)
	require.Empty(t, config.GetPlikDomain().Path)
}

func TestInitialize_DownloadDomainWithPath_StripsPath(t *testing.T) {
	config := NewConfiguration()
	config.DownloadDomain = "https://dl.plik.root.gg/badpath"
	err := config.Initialize()
	require.NoError(t, err)
	require.Equal(t, "https://dl.plik.root.gg", config.DownloadDomain)
	require.Empty(t, config.GetDownloadDomain().Path)
}

func TestInitialize_DownloadDomainAliasWithPath_StripsPath(t *testing.T) {
	config := NewConfiguration()
	config.DownloadDomain = "https://dl.plik.root.gg"
	config.DownloadDomainAlias = []string{"https://dl2.plik.root.gg/also/bad"}
	err := config.Initialize()
	require.NoError(t, err)
	aliases := config.downloadDomainURLAlias
	require.Len(t, aliases, 1)
	require.Empty(t, aliases[0].Path)
}

// ── DownloadURL Computed Field ─────────────────────────────────────────────

func TestInitialize_DownloadURL_NoDownloadDomain(t *testing.T) {
	config := NewConfiguration()
	err := config.Initialize()
	require.NoError(t, err)
	// No domain configured — field is omitted so clients fall back to their connection URL
	require.Empty(t, config.DownloadURL)
}

func TestInitialize_DownloadURL_WithDownloadDomain(t *testing.T) {
	config := NewConfiguration()
	config.DownloadDomain = "https://dl.plik.root.gg"
	err := config.Initialize()
	require.NoError(t, err)
	require.Equal(t, "https://dl.plik.root.gg", config.DownloadURL)
}

func TestInitialize_DownloadURL_WithDownloadDomainAndPath(t *testing.T) {
	config := NewConfiguration()
	config.DownloadDomain = "https://dl.plik.root.gg"
	config.Path = "/sub"
	err := config.Initialize()
	require.NoError(t, err)
	// DownloadURL must include Path; raw DownloadDomain must not
	require.Equal(t, "https://dl.plik.root.gg/sub", config.DownloadURL)
	require.Equal(t, "https://dl.plik.root.gg", config.DownloadDomain)
}

// ── GetFileURL ─────────────────────────────────────────────────────────────

func TestGetFileURL_NoDownloadDomain(t *testing.T) {
	config := NewConfiguration()
	config.PlikDomain = "https://plik.root.gg"
	err := config.Initialize()
	require.NoError(t, err)
	got := config.GetFileURL(&Upload{ID: "upload1"}, &File{ID: "file1", Name: "test.txt"})
	require.Equal(t, "https://plik.root.gg/file/upload1/file1/test.txt", got)
}

func TestGetFileURL_WithDownloadDomainAndPath(t *testing.T) {
	config := NewConfiguration()
	config.DownloadDomain = "https://dl.plik.root.gg"
	config.Path = "/sub"
	err := config.Initialize()
	require.NoError(t, err)
	got := config.GetFileURL(&Upload{ID: "upload1"}, &File{ID: "file1", Name: "test.txt"})
	require.Equal(t, "https://dl.plik.root.gg/sub/file/upload1/file1/test.txt", got)
}

func TestGetFileURL_StreamMode(t *testing.T) {
	config := NewConfiguration()
	config.DownloadDomain = "https://dl.plik.root.gg"
	config.Path = "/sub"
	err := config.Initialize()
	require.NoError(t, err)
	got := config.GetFileURL(&Upload{ID: "upload1", ShortID: new("k7m2-x9qr"), Stream: true}, &File{ID: "file1", Name: "test.txt"})
	require.Equal(t, "https://dl.plik.root.gg/sub/stream/upload1/file1/test.txt", got, "a streamed file should keep its long link")
}

func TestGetFileURL_SpecialCharsInName(t *testing.T) {
	config := NewConfiguration()
	config.PlikDomain = "https://plik.root.gg"
	err := config.Initialize()
	require.NoError(t, err)
	got := config.GetFileURL(&Upload{ID: "upload1"}, &File{ID: "file1", Name: "my file (1).txt"})
	require.Equal(t, "https://plik.root.gg/file/upload1/file1/my%20file%20%281%29.txt", got)
}

func TestInitialize_WebhookURL(t *testing.T) {
	for _, address := range []string{"", "http://127.0.0.1:9000", "https://plik:secret@hooks.example.com/plik?token=secret"} {
		config := NewConfiguration()
		config.WebhookURL = address
		require.NoError(t, config.Initialize(), address)
	}

	// The address can hold a secret, so the error doesn't show it
	for _, address := range []string{"secret.example.com/plik", "secret:9000/plik", "ftp://secret.example.com", "https://", "https://secret.example.com/%zz"} {
		config := NewConfiguration()
		config.WebhookURL = address
		err := config.Initialize()
		require.ErrorContains(t, err, "invalid WebhookURL", address)
		require.NotContains(t, err.Error(), "secret")
	}
}

func TestInitialize_WebhookBlocking(t *testing.T) {
	config := NewConfiguration()
	config.WebhookURL = "http://127.0.0.1:9000"
	config.WebhookBlocking = true
	require.NoError(t, config.Initialize())
	require.Equal(t, FeatureDisabled, config.FeatureStream)
	require.False(t, config.Stream)
}
