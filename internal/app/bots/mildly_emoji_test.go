package bots

import (
	"context"
	"strings"
	"telesrv/internal/domain"
	"testing"
)

type mildTestCatalog struct{ stickerSetCreator }

func (mildTestCatalog) ListStickerSets(context.Context, domain.StickerSetKind) ([]domain.StickerSet, error) {
	set := domain.StickerSet{Kind: domain.StickerSetKindEmoji, Packs: []domain.StickerPack{{Emoticon: "🔥", DocumentIDs: []int64{42}}, {Emoticon: "😎", DocumentIDs: []int64{43}}}}
	private := domain.StickerSet{Kind: domain.StickerSetKindEmoji, CreatorUserID: 99, Packs: []domain.StickerPack{{Emoticon: "🔥", DocumentIDs: []int64{13}}}}
	return []domain.StickerSet{private, set}, nil
}
func (mildTestCatalog) GetDocuments(context.Context, []int64) ([]domain.Document, error) {
	return []domain.Document{{ID: 42, Attributes: []domain.DocumentAttribute{{Kind: domain.DocAttrCustomEmoji}}}, {ID: 43}}, nil
}
func TestMildlyPackEmojiInDraftPrivateAndGroup(t *testing.T) {
	ai := &fakeChatAI{final: "**OK** 🔥"}
	svc, users, _, messages := newChatBotTestService(t, ai)
	svc.stickers = mildTestCatalog{}
	hooks := &chatBotHookRecorder{}
	svc.SetTextDraftPusher(hooks)
	owner := newOwner(t, users, "+4019")
	svc.respondAsChatBot(owner.ID, domain.Message{From: domain.Peer{Type: domain.PeerTypeUser, ID: owner.ID}, Peer: domain.Peer{Type: domain.PeerTypeUser, ID: domain.ChatBotUserID}, Body: "test"})
	reply := latestChatBotReply(t, messages, owner.ID)
	group := svc.MildlyGroupReply(context.Background(), owner.ID, "test")
	if len(hooks.drafts) == 0 || !strings.Contains(ai.req.Instruction, "🔥") || strings.Contains(ai.req.Instruction, "😎") {
		t.Fatal("missing draft or invalid pack selection")
	}
	for _, es := range [][]domain.MessageEntity{reply.Entities, hooks.drafts[len(hooks.drafts)-1].entities, group.Entities} {
		if len(es) != 2 || es[0].Type != domain.MessageEntityBold || es[1].DocumentID != 42 || es[1].Offset != 3 || es[1].Length != 2 {
			t.Fatalf("wrong entities: %+v", es)
		}
	}
}
func TestMildlyEmojiBoundaries(t *testing.T) {
	p := mildPalette{'❤': 1, '🔥': 2, '👍': 3}
	out := p.render("🚀 ❤️ 👍🏿 ❤️‍🔥 "+"`🔥`"+" 🔥 🔥", false)
	var found []int
	for _, e := range out.Entities {
		if e.Type == domain.MessageEntityCustomEmoji {
			found = append(found, e.Offset)
			if e.Length != 2 {
				t.Fatal(e)
			}
		}
	}
	if len(found) != 2 || found[0] != 3 || found[1] != 20 {
		t.Fatalf("%q: %+v", out.Text, out.Entities)
	}
}
