package main

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/BurntSushi/toml"
	"github.com/stretchr/testify/require"
)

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
