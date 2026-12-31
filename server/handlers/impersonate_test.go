package handlers

import (
	"bytes"
	"net/http"
	"testing"

	"github.com/gorilla/mux"
	"github.com/stretchr/testify/require"

	"github.com/root-gg/plik/server/common"
	"github.com/root-gg/plik/server/context"
	"github.com/root-gg/plik/server/middleware"
)

// newImpersonatingContext returns a context authenticated as an admin, and two regular users saved in the DB.
func newImpersonatingContext(t *testing.T) (ctx *context.Context, userA *common.User, userB *common.User) {
	ctx = newTestingContext(common.NewConfiguration())

	admin := common.NewUser(common.ProviderLocal, "admin")
	admin.IsAdmin = true
	userA = common.NewUser(common.ProviderLocal, "a")
	userB = common.NewUser(common.ProviderLocal, "b")
	for _, user := range []*common.User{admin, userA, userB} {
		require.NoError(t, ctx.GetMetadataBackend().CreateUser(user))
	}

	ctx.SetUser(admin)
	return ctx, userA, userB
}

// handlerFor adapts a handler to the http.Handler the middlewares take.
func handlerFor(ctx *context.Context, handler func(*context.Context, http.ResponseWriter, *http.Request)) http.Handler {
	return http.HandlerFunc(func(resp http.ResponseWriter, req *http.Request) { handler(ctx, resp, req) })
}

// The webapp sends PATCH /me on theme or language change: it must not save the impersonated user as admin.
func TestImpersonate_PatchMeDoesNotGrantAdmin(t *testing.T) {
	ctx, userA, _ := newImpersonatingContext(t)

	req, err := http.NewRequest("PATCH", "/me", bytes.NewBufferString(`{"theme":"dark"}`))
	require.NoError(t, err)
	req.Header.Set("X-Plik-Impersonate", userA.ID)

	rr := ctx.NewRecorder(req)
	middleware.Impersonate(ctx, handlerFor(ctx, PatchMe)).ServeHTTP(rr, req)
	context.TestOK(t, rr)

	saved, err := ctx.GetMetadataBackend().GetUser(userA.ID)
	require.NoError(t, err)
	require.Equal(t, "dark", saved.Theme)
	require.False(t, saved.IsAdmin, "impersonated user saved as admin")
}

// An admin impersonating user A edits user B's quota from the admin page (POST /user/B).
func TestImpersonate_AdminEditsOtherUser(t *testing.T) {
	ctx, userA, userB := newImpersonatingContext(t)

	req, err := http.NewRequest("POST", "/user/"+userB.ID, bytes.NewBufferString(`{"id":"`+userB.ID+`","provider":"local","login":"b","maxTTL":20}`))
	require.NoError(t, err)
	req = mux.SetURLVars(req, map[string]string{"userID": userB.ID})
	req.Header.Set("X-Plik-Impersonate", userA.ID)

	rr := ctx.NewRecorder(req)
	middleware.Impersonate(ctx, middleware.SelfOrAdmin(ctx, handlerFor(ctx, UpdateUser))).ServeHTTP(rr, req)
	context.TestOK(t, rr)

	saved, err := ctx.GetMetadataBackend().GetUser(userB.ID)
	require.NoError(t, err)
	require.Equal(t, 20, saved.MaxTTL)
}
