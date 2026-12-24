package domain

import (
	"net"
	"net/url"
	"strings"
)

const FragmentWalletPath = "/fragment-wallet/"

// FragmentWalletURL permits HTTP only on the client's own machine and only for
// the built-in test wallet. Ordinary Web Apps continue to require HTTPS.
func FragmentWalletURL(raw string) (local bool, valid bool) {
	if raw == "" || raw != strings.TrimSpace(raw) || len(raw) > MaxBotAppURLLen {
		return false, false
	}
	u, err := url.Parse(raw)
	if err != nil || u.Host == "" || u.User != nil || u.RawQuery != "" || u.ForceQuery ||
		u.Fragment != "" || u.EscapedPath() != FragmentWalletPath {
		return false, false
	}
	if u.Scheme == "https" {
		return false, true
	}
	ip := net.ParseIP(u.Hostname())
	if u.Scheme == "http" && ip != nil && ip.IsLoopback() {
		return true, true
	}
	return false, false
}

// LocalServiceApp only accepts each built-in bot's own loopback path.
func LocalServiceApp(id int64, raw string) bool {
	var path string
	switch id {
	case StickersBotUserID:
		path = "/miniapps/stickers/"
	case BotFatherUserID:
		path = "/miniapps/botfather/"
	case PremiumBotUserID:
		path = "/miniapps/premium/"
	case PersonaliseBotUserID:
		path = PersonalisePath
	case FragmentWalletBotUserID:
		path = FragmentWalletPath
	default:
		return false
	}
	if !strings.HasSuffix(raw, path) {
		return false
	}
	local, valid := FragmentWalletURL(strings.TrimSuffix(raw, path) + FragmentWalletPath)
	return local && valid
}
