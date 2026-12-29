package handlers

import (
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/root-gg/plik/server/context"
)

func TestGitHubLoginOrganizations(t *testing.T) {
	ctx, provider := newLoginContext(t)
	githubMethod.start(t, ctx, provider)
	require.Equal(t, "read:user user:email", provider.consent.Get("scope"))

	ctx.GetConfig().GitHubValidOrganizations = []string{"root-gg"}
	provider.orgs = append(make([]githubOrg, 30), githubOrg{Login: "Root-GG"})
	requireLoggedIn(t, ctx, githubMethod.run(t, ctx, provider, githubMethod.profile), githubMethod.user.ID)
	require.Equal(t, "read:user user:email read:org", provider.consent.Get("scope"))

	// Existing users are refused too once they leave the organization
	provider.orgs = []githubOrg{{Login: "other"}}
	context.TestForbidden(t, githubMethod.run(t, ctx, provider, githubMethod.profile), "unauthorized organization")
}
