package common

import (
	"fmt"
	"slices"
	"strings"
)

// FeatureDisabled feature is always off
const FeatureDisabled = "disabled"

// FeatureEnabled feature is opt-in
const FeatureEnabled = "enabled"

// FeatureDefault feature is opt-out
const FeatureDefault = "default"

// FeatureForced feature is always on
const FeatureForced = "forced"

// IsFeatureAvailable return true if the feature is available
func IsFeatureAvailable(value string) bool {
	return value == FeatureEnabled || value == FeatureDefault || value == FeatureForced
}

// IsFeatureDefault return true if the feature is enabled by default
func IsFeatureDefault(value string) bool {
	return value == FeatureDefault || value == FeatureForced
}

// initializeFeatureFlags sets the default value of the missing feature flags and refuses invalid values
func (config *Configuration) initializeFeatureFlags() error {
	onOff := []string{FeatureDisabled, FeatureEnabled}
	all := []string{FeatureDisabled, FeatureEnabled, FeatureDefault, FeatureForced}

	// The deprecated flags are the default values of the flags that replace them
	fromDeprecated := func(enabled bool) string {
		if enabled {
			return FeatureEnabled
		}
		return FeatureDisabled
	}
	authentication := fromDeprecated(config.Authentication)
	if config.NoAnonymousUploads {
		authentication = FeatureForced
	}

	for _, flag := range []struct {
		name         string
		value        *string
		defaultValue string
		allowed      []string
	}{
		{"FeatureAuthentication", &config.FeatureAuthentication, authentication, all},
		{"FeatureLocalLogin", &config.FeatureLocalLogin, FeatureEnabled, onOff},
		{"FeatureDeleteAccount", &config.FeatureDeleteAccount, FeatureEnabled, onOff},
		{"FeatureOneShot", &config.FeatureOneShot, fromDeprecated(config.OneShot), all},
		{"FeatureRemovable", &config.FeatureRemovable, fromDeprecated(config.Removable), all},
		{"FeatureStream", &config.FeatureStream, fromDeprecated(config.Stream), all},
		{"FeaturePassword", &config.FeaturePassword, fromDeprecated(config.ProtectedByPassword), all},
		{"FeatureComments", &config.FeatureComments, FeatureEnabled, all},
		{"FeatureSetTTL", &config.FeatureSetTTL, FeatureEnabled, all},
		{"FeatureExtendTTL", &config.FeatureExtendTTL, FeatureDisabled, all},
		{"FeatureGithub", &config.FeatureGithub, FeatureEnabled, onOff},
		{"FeatureClients", &config.FeatureClients, FeatureEnabled, onOff},
		{"FeatureApiTokens", &config.FeatureApiTokens, FeatureEnabled, onOff},
		{"FeatureText", &config.FeatureText, FeatureEnabled, all},
		{"FeatureE2EE", &config.FeatureE2EE, FeatureEnabled, all},
		{"FeatureShortLink", &config.FeatureShortLink, FeatureEnabled, all},
	} {
		if *flag.value == "" {
			*flag.value = flag.defaultValue
		}
		if !slices.Contains(flag.allowed, *flag.value) {
			return fmt.Errorf("Invalid value for %s : %s. Expecting : %s", flag.name, *flag.value, strings.Join(flag.allowed, "|"))
		}
	}

	if config.ShortLinkLength != 8 && config.ShortLinkLength != 12 {
		return fmt.Errorf("Invalid value for ShortLinkLength : %d. Expecting : 8|12", config.ShortLinkLength)
	}

	// Nobody can use the command line client without a token when authentication is forced
	if config.FeatureAuthentication == FeatureForced && config.FeatureApiTokens == FeatureDisabled {
		config.FeatureClients = FeatureDisabled
	}

	// Older clients read the deprecated flags in /config
	config.Authentication = IsFeatureAvailable(config.FeatureAuthentication)
	config.NoAnonymousUploads = config.FeatureAuthentication == FeatureForced
	config.OneShot = IsFeatureAvailable(config.FeatureOneShot)
	config.Removable = IsFeatureAvailable(config.FeatureRemovable)
	config.Stream = IsFeatureAvailable(config.FeatureStream)
	config.ProtectedByPassword = IsFeatureAvailable(config.FeaturePassword)

	return nil
}
