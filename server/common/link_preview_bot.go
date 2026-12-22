package common

import (
	"net/http"
	"strings"
)

// linkPreviewBots contains substrings found in the User-Agent headers of
// messaging apps bots fetching URLs to generate link previews.
var linkPreviewBots = []string{
	"Slackbot",
	"TelegramBot",
	"WhatsApp",
	"Signal",
	"facebookexternalhit", // Facebook / Messenger
	"Facebot",             // Facebook / Messenger
	"Discordbot",
	"SkypeUriPreview",
	"Viber",
	"LinkedInBot",
	"Twitterbot", // X / Twitter
	"Wire",
	"Mattermost",
	"Rocket.Chat",
	"Zulip",
	"Teams",            // Microsoft Teams
	"MicrosoftPreview", // Microsoft Teams link preview
}

// IsLinkPreviewBot checks if the request comes from a known messaging app link preview bot
func IsLinkPreviewBot(req *http.Request) bool {
	userAgent := req.Header.Get("User-Agent")
	for _, bot := range linkPreviewBots {
		if strings.Contains(userAgent, bot) {
			return true
		}
	}
	return false
}
