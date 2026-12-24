package bots

import (
	"context"
	"sort"
	"strings"
	"time"
	"unicode/utf8"

	"telesrv/internal/domain"
)

// Only offer familiar single-symbol reactions. Pack titles, IDs and user
// content are never sent to the provider. Resolve once per conversation turn.
const mildReactions = "😀😃😄😁😆😅😂🤣😊🙂🙃😉😍🥰😘😎🤓🤩🥳😏😔😢😭😱😳😬🤔🤗😴🤯😇😋😜🥺😌😐😮😤😡😈👀👋👍👎👏🙌🙏🤝💪👌❤💙💜💚💛💔💕💖🔥✨⭐🎉🎂🎁🚀💯✅❌🌟💡🎯🌈☀🌙🐶🐱"

type mildPalette map[rune]int64

type mildCatalog interface {
	ListStickerSets(context.Context, domain.StickerSetKind) ([]domain.StickerSet, error)
	GetDocuments(context.Context, []int64) ([]domain.Document, error)
}

func (s *Service) mildPalette(ctx context.Context) mildPalette {
	c, ok := s.stickers.(mildCatalog)
	if !ok {
		return nil
	}
	ctx, cancel := context.WithTimeout(ctx, 1500*time.Millisecond)
	defer cancel()
	sets, err := c.ListStickerSets(ctx, domain.StickerSetKindEmoji)
	if err != nil {
		return nil
	}
	return mildPackDocuments(ctx, c, sets)
}

func mildPackDocuments(ctx context.Context, c mildCatalog, sets []domain.StickerSet) mildPalette {
	choices := mildPalette{}
	ids := []int64{}
	for _, set := range sets {
		if set.Deleted || set.Archived || set.Kind != domain.StickerSetKindEmoji || set.CreatorUserID != 0 {
			continue
		}
		for _, p := range set.Packs {
			symbol := strings.TrimSuffix(p.Emoticon, "️")
			r, n := utf8.DecodeRuneInString(symbol)
			if n != len(symbol) || !strings.ContainsRune(mildReactions, r) || choices[r] != 0 || len(p.DocumentIDs) == 0 || p.DocumentIDs[0] <= 0 {
				continue
			}
			choices[r] = p.DocumentIDs[0]
			ids = append(ids, p.DocumentIDs[0])
		}
	}
	if len(ids) == 0 {
		return nil
	}
	docs, err := c.GetDocuments(ctx, ids)
	if err != nil {
		return nil
	}
	valid := map[int64]bool{}
	for _, d := range docs {
		if d.IsCustomEmoji() {
			valid[d.ID] = true
		}
	}
	for r, id := range choices {
		if !valid[id] {
			delete(choices, r)
		}
	}
	return choices
}

func (p mildPalette) hint() string {
	if len(p) == 0 {
		return ""
	}
	var b strings.Builder
	for _, r := range mildReactions {
		if p[r] != 0 {
			b.WriteRune(r)
		}
	}
	return "\nWhen appropriate you may use one or two of these emoji in your reply: " + b.String() + ". Use the symbols directly."
}

func (p mildPalette) render(raw string, streaming bool) domain.AIComposeText {
	text, ents := chatBotFormat(raw, streaming)
	out := domain.AIComposeText{Text: text, Entities: ents}
	if len(p) == 0 {
		return out
	}
	offset, added := 0, 0
	var prev rune
	for i, r := range text {
		start := offset
		offset++
		if r > 0xffff {
			offset++
		}
		id := p[r]
		joined := prev == '\u200d'
		prev = r
		if id == 0 || joined {
			continue
		}
		rest := text[i+utf8.RuneLen(r):]
		end := offset
		if strings.HasPrefix(rest, "️") {
			end++
			rest = strings.TrimPrefix(rest, "️")
		}
		next, _ := utf8.DecodeRuneInString(rest)
		if next == '\u200d' || next == '\ufe0e' || (next >= 0x1f3fb && next <= 0x1f3ff) {
			continue
		}
		blocked := false
		for _, e := range ents {
			if !serviceBotStyleEntity(e.Type) && start < e.Offset+e.Length && end > e.Offset {
				blocked = true
				break
			}
		}
		if blocked {
			continue
		}
		if len(out.Entities) >= domain.MaxMessageEntityCount {
			break
		}
		out.Entities = append(out.Entities, domain.MessageEntity{Type: domain.MessageEntityCustomEmoji, Offset: start, Length: end - start, DocumentID: id})
		added++
		if added == 2 {
			break
		}
	}
	if added > 0 {
		sort.SliceStable(out.Entities, func(i, j int) bool { return out.Entities[i].Offset < out.Entities[j].Offset })
	}
	return out
}
