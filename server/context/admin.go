package context

import "github.com/root-gg/plik/server/common"

// IsAdmin get context user admin status
func (ctx *Context) IsAdmin() bool {
	ctx.mu.RLock()
	defer ctx.mu.RUnlock()

	user := ctx.user

	if ctx.originalUser != nil {
		user = ctx.originalUser
	}

	return user != nil && user.IsAdmin
}

// GetOriginalUser get original user in the context
func (ctx *Context) GetOriginalUser() (user *common.User) {
	ctx.mu.Lock()
	defer ctx.mu.Unlock()

	if ctx.originalUser != nil {
		return ctx.originalUser
	}

	return ctx.user
}

// SaveOriginalUser saves the current user as the authenticated one, before the context switches to another user.
//
// Only the first call counts: an admin impersonating a user then editing /user/{otherID} keeps admin rights.
func (ctx *Context) SaveOriginalUser() {
	ctx.mu.Lock()
	defer ctx.mu.Unlock()

	if ctx.originalUser == nil {
		ctx.originalUser = ctx.user
	}
}

// GetAuthenticatorSafe get authenticator from the context (nil-safe, no panic).
func (ctx *Context) GetAuthenticatorSafe() *common.SessionAuthenticator {
	ctx.mu.RLock()
	defer ctx.mu.RUnlock()

	return ctx.authenticator
}
