package context

import (
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/root-gg/plik/server/common"
)

func TestContext_IsAdmin(t *testing.T) {
	ctx := &Context{}
	require.False(t, ctx.IsAdmin())

	ctx.user = &common.User{}
	require.False(t, ctx.IsAdmin())

	ctx.user.IsAdmin = true
	require.True(t, ctx.IsAdmin())

	ctx.originalUser = &common.User{}
	require.False(t, ctx.IsAdmin())

	ctx.originalUser.IsAdmin = true
	require.True(t, ctx.IsAdmin())

	ctx.user.IsAdmin = false
	require.True(t, ctx.IsAdmin())
}

func TestContext_SaveOriginalUserKeepsFirst(t *testing.T) {
	admin := &common.User{IsAdmin: true}
	ctx := &Context{user: admin}
	ctx.SaveOriginalUser()

	ctx.user = &common.User{}
	ctx.SaveOriginalUser()

	require.Same(t, admin, ctx.GetOriginalUser())
	require.True(t, ctx.IsAdmin())
}
