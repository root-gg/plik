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

// ValidateFeatureFlag validates a feature flag string value
func ValidateFeatureFlag(value string) (err error) {
	return ValidateCustomFeatureFlag(value, []string{FeatureDisabled, FeatureEnabled, FeatureDefault, FeatureForced})
}

// ValidateCustomFeatureFlag validates a feature flag string value against a list of possible values
func ValidateCustomFeatureFlag(value string, possibleValues []string) (err error) {
	if slices.Contains(possibleValues, value) {
		return nil
	}
	return fmt.Errorf("Invalid feature flag value. Expecting : %s", strings.Join(possibleValues, "|"))
}

// IsFeatureAvailable return true is the feature is available
func IsFeatureAvailable(value string) bool {
	return value == FeatureEnabled || value == FeatureDefault || value == FeatureForced
}

// IsFeatureDefault return true is the feature is enabled by default
func IsFeatureDefault(value string) bool {
	return value == FeatureDefault || value == FeatureForced
}

func (config *Configuration) initializeFeatureFlags() error {
	initializations := []func() error{
		config.initializeFeatureAuthentication,
		config.initializeFeatureLocalLogin,
		config.initializeFeatureDeleteAccount,
		config.initializeFeatureOneShot,
		config.initializeFeatureRemovable,
		config.initializeFeatureStream,
		config.initializeFeaturePassword,
		config.initializeFeatureComments,
		config.initializeFeatureSetTTL,
		config.initializeFeatureExtendTTL,
		config.initializeFeatureGithub,
		config.initializeFeatureClients,
		config.initializeFeatureApiTokens,
		config.initializeFeatureText,
		config.initializeFeatureE2EE,
		config.initializeFeatureShortLink,
	}

	for _, initialization := range initializations {
		err := initialization()
		if err != nil {
			return err
		}
	}

	return nil
}

func (config *Configuration) initializeFeatureAuthentication() error {
	if config.FeatureAuthentication == "" {
		// Use legacy feature flags
		if config.NoAnonymousUploads {
			config.FeatureAuthentication = FeatureForced
		} else {
			if config.Authentication {
				config.FeatureAuthentication = FeatureEnabled
			} else {
				config.FeatureAuthentication = FeatureDisabled
			}
		}
	}

	err := ValidateFeatureFlag(config.FeatureAuthentication)
	if err != nil {
		return fmt.Errorf("Invalid value for FeatureAuthentication : %s", err)
	}

	// Set legacy feature flag for backward compatibility
	config.Authentication = IsFeatureAvailable(config.FeatureAuthentication)
	config.NoAnonymousUploads = config.FeatureAuthentication == FeatureForced

	return nil
}

func (config *Configuration) initializeFeatureLocalLogin() error {
	if config.FeatureLocalLogin == "" {
		config.FeatureLocalLogin = FeatureEnabled
	}

	err := ValidateCustomFeatureFlag(config.FeatureLocalLogin, []string{FeatureDisabled, FeatureEnabled})
	if err != nil {
		return fmt.Errorf("Invalid value for FeatureLocalLogin : %s", err)
	}

	return nil
}

func (config *Configuration) initializeFeatureDeleteAccount() error {
	if config.FeatureDeleteAccount == "" {
		config.FeatureDeleteAccount = FeatureEnabled
	}

	err := ValidateCustomFeatureFlag(config.FeatureDeleteAccount, []string{FeatureDisabled, FeatureEnabled})
	if err != nil {
		return fmt.Errorf("Invalid value for FeatureDeleteAccount : %s", err)
	}

	return nil
}

func (config *Configuration) initializeFeatureOneShot() error {
	if config.FeatureOneShot == "" {
		// Use legacy feature flags
		if config.OneShot {
			config.FeatureOneShot = FeatureEnabled
		} else {
			config.FeatureOneShot = FeatureDisabled
		}
	}

	err := ValidateFeatureFlag(config.FeatureOneShot)
	if err != nil {
		return fmt.Errorf("Invalid value for FeatureOneShot : %s", err)
	}

	// Set legacy feature flag for backward compatibility
	config.OneShot = IsFeatureAvailable(config.FeatureOneShot)

	return nil
}

func (config *Configuration) initializeFeatureRemovable() error {
	if config.FeatureRemovable == "" {
		// Use legacy feature flags
		if config.Removable {
			config.FeatureRemovable = FeatureEnabled
		} else {
			config.FeatureRemovable = FeatureDisabled
		}
	}

	err := ValidateFeatureFlag(config.FeatureRemovable)
	if err != nil {
		return fmt.Errorf("Invalid value for FeatureRemovable : %s", err)
	}

	// Set legacy feature flag for backward compatibility
	config.Removable = IsFeatureAvailable(config.FeatureRemovable)

	return nil
}

func (config *Configuration) initializeFeatureStream() error {
	if config.FeatureStream == "" {
		// Use legacy feature flags
		if config.Stream {
			config.FeatureStream = FeatureEnabled
		} else {
			config.FeatureStream = FeatureDisabled
		}
	}

	err := ValidateFeatureFlag(config.FeatureStream)
	if err != nil {
		return fmt.Errorf("Invalid value for FeatureStream : %s", err)
	}

	// Set legacy feature flag for backward compatibility
	config.Stream = IsFeatureAvailable(config.FeatureStream)

	return nil
}

func (config *Configuration) initializeFeaturePassword() error {
	if config.FeaturePassword == "" {
		// Use legacy feature flags
		if config.ProtectedByPassword {
			config.FeaturePassword = FeatureEnabled
		} else {
			config.FeaturePassword = FeatureDisabled
		}
	}

	err := ValidateFeatureFlag(config.FeaturePassword)
	if err != nil {
		return fmt.Errorf("Invalid value for FeaturePassword : %s", err)
	}

	// Set legacy feature flag for backward compatibility
	config.ProtectedByPassword = IsFeatureAvailable(config.FeaturePassword)

	return nil
}

func (config *Configuration) initializeFeatureComments() error {
	if config.FeatureComments == "" {
		config.FeatureComments = FeatureEnabled
	}

	err := ValidateFeatureFlag(config.FeatureComments)
	if err != nil {
		return fmt.Errorf("Invalid value for FeatureComments : %s", err)
	}

	return nil
}

func (config *Configuration) initializeFeatureSetTTL() error {
	if config.FeatureSetTTL == "" {
		config.FeatureSetTTL = FeatureEnabled
	}

	err := ValidateFeatureFlag(config.FeatureSetTTL)
	if err != nil {
		return fmt.Errorf("Invalid value for FeatureSetTTL : %s", err)
	}

	return nil
}

func (config *Configuration) initializeFeatureExtendTTL() error {
	if config.FeatureExtendTTL == "" {
		config.FeatureExtendTTL = FeatureDisabled
	}

	err := ValidateFeatureFlag(config.FeatureExtendTTL)
	if err != nil {
		return fmt.Errorf("Invalid value for FeatureExtendTTL : %s", err)
	}

	return nil
}

func (config *Configuration) initializeFeatureClients() error {
	if config.FeatureClients == "" {
		config.FeatureClients = FeatureEnabled
	}

	err := ValidateCustomFeatureFlag(config.FeatureClients, []string{FeatureDisabled, FeatureEnabled})
	if err != nil {
		return fmt.Errorf("Invalid value for FeatureClients : %s", err)
	}

	return nil
}

func (config *Configuration) initializeFeatureApiTokens() error {
	if config.FeatureApiTokens == "" {
		config.FeatureApiTokens = FeatureEnabled
	}

	err := ValidateCustomFeatureFlag(config.FeatureApiTokens, []string{FeatureDisabled, FeatureEnabled})
	if err != nil {
		return fmt.Errorf("Invalid value for FeatureApiTokens : %s", err)
	}

	// When authentication is forced (no anonymous uploads) and API tokens are disabled,
	// also disable CLI client downloads since they won't be usable without token auth.
	if config.FeatureAuthentication == FeatureForced && config.FeatureApiTokens == FeatureDisabled {
		config.FeatureClients = FeatureDisabled
	}

	return nil
}

func (config *Configuration) initializeFeatureGithub() error {
	if config.FeatureGithub == "" {
		config.FeatureGithub = FeatureEnabled
	}

	err := ValidateCustomFeatureFlag(config.FeatureGithub, []string{FeatureDisabled, FeatureEnabled})
	if err != nil {
		return fmt.Errorf("Invalid value for FeatureGithub : %s", err)
	}

	return nil
}

func (config *Configuration) initializeFeatureText() error {
	if config.FeatureText == "" {
		config.FeatureText = FeatureEnabled
	}

	err := ValidateFeatureFlag(config.FeatureText)
	if err != nil {
		return fmt.Errorf("Invalid value for FeatureText : %s", err)
	}

	return nil
}

func (config *Configuration) initializeFeatureE2EE() error {
	if config.FeatureE2EE == "" {
		config.FeatureE2EE = FeatureEnabled
	}

	err := ValidateFeatureFlag(config.FeatureE2EE)
	if err != nil {
		return fmt.Errorf("Invalid value for FeatureE2EE : %s", err)
	}

	return nil
}

func (config *Configuration) initializeFeatureShortLink() error {
	if config.FeatureShortLink == "" {
		config.FeatureShortLink = FeatureEnabled
	}

	err := ValidateFeatureFlag(config.FeatureShortLink)
	if err != nil {
		return fmt.Errorf("Invalid value for FeatureShortLink : %s", err)
	}

	if config.ShortLinkLength != 8 && config.ShortLinkLength != 12 {
		return fmt.Errorf("Invalid value for ShortLinkLength : %d. Expecting : 8|12", config.ShortLinkLength)
	}

	return nil
}
