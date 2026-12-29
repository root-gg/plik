package context

// IsWhitelisted tells if the user can upload, or create an account, from their address.
// The whitelist does not apply to authenticated users.
func (ctx *Context) IsWhitelisted() bool {
	ctx.mu.RLock()
	defer ctx.mu.RUnlock()

	return ctx.user != nil || ctx.config.IsWhitelisted(ctx.sourceIP)
}
