package common

import (
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestIsFeatureAvailable(t *testing.T) {
	require.False(t, IsFeatureAvailable(FeatureDisabled))
	require.True(t, IsFeatureAvailable(FeatureEnabled))
	require.True(t, IsFeatureAvailable(FeatureDefault))
	require.True(t, IsFeatureAvailable(FeatureForced))
	require.False(t, IsFeatureAvailable(""))
	require.False(t, IsFeatureAvailable("invalid"))
}

func TestIsFeatureDefault(t *testing.T) {
	require.False(t, IsFeatureDefault(FeatureDisabled))
	require.False(t, IsFeatureDefault(FeatureEnabled))
	require.True(t, IsFeatureDefault(FeatureDefault))
	require.True(t, IsFeatureDefault(FeatureForced))
	require.False(t, IsFeatureDefault(""))
	require.False(t, IsFeatureDefault("invalid"))
}

// setFlag sets one field of a new configuration by its name, e.g. "FeatureStream"
func setFlag(name string, value any) (config *Configuration, flag reflect.Value) {
	config = NewConfiguration()
	flag = reflect.ValueOf(config).Elem().FieldByName(name)
	flag.Set(reflect.ValueOf(value))
	return config, flag
}

func TestFeatureFlags(t *testing.T) {
	disabledByDefault := []string{"FeatureAuthentication", "FeatureExtendTTL"}
	onOff := []string{"FeatureLocalLogin", "FeatureDeleteAccount", "FeatureClients", "FeatureApiTokens", "FeatureGithub"}

	for _, field := range reflect.VisibleFields(reflect.TypeFor[Configuration]()) {
		if !strings.HasPrefix(field.Name, "Feature") {
			continue
		}
		t.Run(field.Name, func(t *testing.T) {
			config, flag := setFlag(field.Name, "")
			require.NoError(t, config.initializeFeatureFlags())
			if slices.Contains(disabledByDefault, field.Name) {
				require.Equal(t, FeatureDisabled, flag.String())
			} else {
				require.Equal(t, FeatureEnabled, flag.String())
			}

			for _, value := range []string{FeatureDisabled, FeatureEnabled, FeatureDefault, FeatureForced} {
				config, flag = setFlag(field.Name, value)
				err := config.initializeFeatureFlags()
				if slices.Contains(onOff, field.Name) && IsFeatureDefault(value) {
					RequireError(t, err, "Invalid value for "+field.Name)
				} else {
					require.NoError(t, err)
					require.Equal(t, value, flag.String())
				}
			}

			config, _ = setFlag(field.Name, "invalid")
			RequireError(t, config.initializeFeatureFlags(), "Invalid value for "+field.Name)
		})
	}
}

func TestDeprecatedFeatureFlags(t *testing.T) {
	for deprecated, name := range map[string]string{
		"Authentication":      "FeatureAuthentication",
		"OneShot":             "FeatureOneShot",
		"Removable":           "FeatureRemovable",
		"Stream":              "FeatureStream",
		"ProtectedByPassword": "FeaturePassword",
	} {
		t.Run(deprecated, func(t *testing.T) {
			// Used when the new one is missing
			for enabled, value := range map[bool]string{true: FeatureEnabled, false: FeatureDisabled} {
				config, _ := setFlag(deprecated, enabled)
				require.NoError(t, config.initializeFeatureFlags())
				require.Equal(t, value, reflect.ValueOf(config).Elem().FieldByName(name).String())
			}

			// Follows the new one
			for _, value := range []string{FeatureDisabled, FeatureEnabled, FeatureDefault, FeatureForced} {
				config, _ := setFlag(name, value)
				require.NoError(t, config.initializeFeatureFlags())
				require.Equal(t, IsFeatureAvailable(value), reflect.ValueOf(config).Elem().FieldByName(deprecated).Bool())
				require.Equal(t, config.FeatureAuthentication == FeatureForced, config.NoAnonymousUploads)
			}
		})
	}

	config, _ := setFlag("NoAnonymousUploads", true)
	require.NoError(t, config.initializeFeatureFlags())
	require.Equal(t, FeatureForced, config.FeatureAuthentication)
}

func TestNoClientsWithoutTokens(t *testing.T) {
	config, _ := setFlag("FeatureApiTokens", FeatureDisabled)
	require.NoError(t, config.initializeFeatureFlags())
	require.Equal(t, FeatureEnabled, config.FeatureClients)

	config.FeatureAuthentication = FeatureForced
	require.NoError(t, config.initializeFeatureFlags())
	require.Equal(t, FeatureDisabled, config.FeatureClients)
}

func TestShortLinkLength(t *testing.T) {
	config, _ := setFlag("ShortLinkLength", 10)
	RequireError(t, config.initializeFeatureFlags(), "Invalid value for ShortLinkLength")
}
