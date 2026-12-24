package domain

// IsChatMenuOnlyBot excludes built-in Mini Apps from attachment shortcuts,
// including legacy records created before the two menus were separated.
func IsChatMenuOnlyBot(id int64) bool {
	switch id {
	case FragmentWalletBotUserID, PersonaliseBotUserID, StickersBotUserID, BotFatherUserID, PremiumBotUserID:
		return true
	}
	return false
}
