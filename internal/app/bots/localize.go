package bots

import (
	"context"
	"strings"
	"telesrv/internal/clienttext"
	"telesrv/internal/domain"
	"unicode/utf16"
)

func localizedReply(ctx context.Context, bot int64, p botReply) botReply {
	t := clienttext.For(ctx)
	if len(t) == 0 || !domain.IsSystemUserID(bot) {
		return p
	}
	if p.ReplyMarkup != nil {
		markup := *p.ReplyMarkup
		markup.Inline = make([][]domain.MarkupButton, len(p.ReplyMarkup.Inline))
		for i, row := range p.ReplyMarkup.Inline {
			markup.Inline[i] = append([]domain.MarkupButton(nil), row...)
			for j, b := range row {
				if !strings.HasPrefix(b.Text, "@") {
					markup.Inline[i][j].Text = t.Translate(b.Text)
				}
			}
		}
		p.ReplyMarkup = &markup
	}
	if len(p.Entities) == 0 {
		// Personalize the opening lines independently from the server brand.
		switch bot {
		case domain.BotFatherUserID:
			if p.Text == botFatherHelpText() {
				_, body, _ := strings.Cut(p.Text, "\n")
				p.Text = "I can help you create and manage bot accounts.\n" + body
			}
		case domain.StickersBotUserID:
			if p.Text == stickersBotHelpText() {
				_, body, _ := strings.Cut(p.Text, "\n")
				p.Text = "I can help you create sticker and custom emoji packs.\n" + body
			}
		case domain.ChatBotUserID:
			if p.Text == chatBotHelpText() {
				_, body, _ := strings.Cut(p.Text, "\n")
				p.Text = "Ask a question.\n" + body
			}
		case domain.VerifyBotUserID:
			if p.Text == verifyBotStartText() {
				p.Text = t["Verification"] + " · @verifybot\n\n" + p.Text
			}
		case domain.RoseBotUserID:
			p.Text = t["Moderation"] + " · Rose\n\n" + p.Text
		case domain.PersonaliseBotUserID:
			if strings.HasPrefix(p.Text, "Account ") {
				p.Text = t["Edit profile"] + " · Personalise\n\n" + p.Text
			}
		}
		p.Text = t.Translate(p.Text)
		return p
	}
	// Menu entities are ordered and non-overlapping. Keep identifiers and code verbatim.
	units := utf16.Encode([]rune(p.Text))
	entities := append([]domain.MessageEntity(nil), p.Entities...)
	var text strings.Builder
	prev, pos := 0, 0
	appendPart := func(a, b int, translate bool) {
		v := string(utf16.Decode(units[a:b]))
		if translate {
			v = t.Translate(v)
		}
		text.WriteString(v)
		_, size := utf16Range(v, 0, len(v))
		pos += size
	}
	for i, e := range p.Entities {
		end := e.Offset + e.Length
		if e.Offset < prev || end > len(units) || end <= e.Offset {
			return p
		}
		appendPart(prev, e.Offset, true)
		entities[i].Offset = pos
		appendPart(e.Offset, end, e.Type == domain.MessageEntityBold || e.Type == domain.MessageEntityItalic)
		entities[i].Length = pos - entities[i].Offset
		prev = end
	}
	appendPart(prev, len(units), true)
	p.Text, p.Entities = text.String(), entities
	return p
}
