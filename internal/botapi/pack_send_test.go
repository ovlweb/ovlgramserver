package botapi

import (
	"encoding/json"
	"telesrv/internal/domain"
	"testing"
)

func TestPackEmojiSendRoundTrip(t *testing.T) {
	const id int64 = 5840271214667794609
	sticker := apiFullSticker(domain.Document{ID: id, Attributes: []domain.DocumentAttribute{{Kind: domain.DocAttrCustomEmoji, Alt: "😅"}}}, "testemoji")
	bots := &fakeBotAPIBots{profile: domain.BotProfile{BotUserID: 1001, TokenSecret: "secret"}}
	gateway := &fakeBotAPIGateway{self: domain.User{ID: 1001, Bot: true}, sendMessage: domain.Message{ID: 1, Body: "Hi 😅", Out: true, Peer: domain.Peer{Type: domain.PeerTypeUser, ID: 2001}}}
	h := (&handler{bots: bots, gateway: gateway}).routes()
	body, err := json.Marshal(map[string]any{"chat_id": 2001, "text": "Hi " + sticker["emoji"].(string), "entities": []any{map[string]any{"type": "custom_emoji", "offset": 3, "length": 2, "custom_emoji_id": sticker["custom_emoji_id"]}}})
	if err != nil {
		t.Fatal(err)
	}
	rec := performBotAPIRequest(t, h, bots.profile, "sendMessage", string(body))
	if rec.Code != 200 || len(gateway.sendEntities) != 1 || gateway.sendEntities[0].DocumentID != id || gateway.sendEntities[0].Offset != 3 || gateway.sendEntities[0].Length != 2 {
		t.Fatalf("response %s, entities %+v", rec.Body, gateway.sendEntities)
	}
}
