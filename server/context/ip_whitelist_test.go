package context

import (
	"net"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/root-gg/plik/server/common"
)

func TestIsWhitelisted(t *testing.T) {
	config := common.NewConfiguration()
	config.UploadWhitelist = []string{"1.1.1.1"}
	require.NoError(t, config.Initialize(), "unable to initialize config")

	ctx := &Context{}
	ctx.SetConfig(config)
	ctx.SetSourceIP(net.ParseIP("2.2.2.2"))
	require.False(t, ctx.IsWhitelisted(), "the whitelist should apply to anonymous users")

	ctx.SetUser(common.NewUser(common.ProviderLocal, "user"))
	require.True(t, ctx.IsWhitelisted(), "the whitelist should not apply to authenticated users")
}
