package bots

import (
	"context"
	"strings"
	"telesrv/internal/clienttext"
	"telesrv/internal/domain"
	"testing"
)

func TestBotLanguages(t *testing.T) {
	ctx := clienttext.With(context.Background(), domain.ClientSessionMetadata{LangCode: "ru-RU"})
	var m menuText
	m.plain("💎 ")
	m.bold("Buy Premium")
	m.plain("\n")
	m.code("Send")
	page := m.reply(menuKeyboard([]domain.MarkupButton{menuCallbackButton("Buy Premium", "unchanged")}))
	out := localizedReply(ctx, domain.PremiumBotUserID, page)
	if out.Text != "💎 Купить Premium\nSend" || out.Entities[1].Offset != 18 || string(out.ReplyMarkup.Inline[0][0].Data) != "unchanged" || out.ReplyMarkup.Inline[0][0].Text != "Купить Premium" || page.ReplyMarkup.Inline[0][0].Text != "Buy Premium" {
		t.Fatalf("%+v", out)
	}
	help := localizedReply(ctx, domain.BotFatherUserID, botReply{Text: botFatherHelpText()})
	if !strings.Contains(help.Text, "/newbot - Создать бота") {
		t.Fatal(help.Text)
	}
	if localizedReply(ctx, 999, botReply{Text: "Send"}).Text != "Send" {
		t.Fatal("translated private bot content")
	}
}
