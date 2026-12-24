package rpc

import (
	"context"
	"slices"
	"strings"
	"telesrv/internal/domain"
	"time"
	"unicode"
)

type roseFilterStore interface {
	Filters(context.Context, int64, []string) ([]domain.RoseFilter, error)
	SaveFilter(context.Context, int64, domain.RoseFilter) error
}

func roseWords(text string) []string {
	return strings.FieldsFunc(strings.ToLower(text), func(c rune) bool {
		return !unicode.IsLetter(c) && !unicode.IsNumber(c) && c != '_' && !unicode.IsMark(c)
	})
}
func roseMediaID(m domain.ChannelMessage) int64 {
	if m.Deleted || m.NoForwards || m.TTLPeriod != 0 || m.Media == nil || m.Media.TTLSeconds != 0 || m.Media.LivePhotoVideo != nil {
		return 0
	}
	if m.Media.Kind == domain.MessageMediaKindPhoto && m.Media.Photo != nil {
		return m.Media.Photo.ID
	}
	if d := m.Media.Document; m.Media.Kind == domain.MessageMediaKindDocument && d != nil && (d.IsGif() || d.MimeType == "image/gif") {
		return d.ID
	}
	return 0
}
func (r *Router) groupSource(ctx context.Context, bot, group int64, id int) domain.ChannelMessage {
	if id <= 0 {
		return domain.ChannelMessage{}
	}
	h, err := r.deps.Channels.GetMessages(ctx, bot, group, []int{id})
	if err == nil && len(h.Messages) == 1 && h.Messages[0].ID == id && !h.Messages[0].Deleted {
		return h.Messages[0]
	}
	return domain.ChannelMessage{}
}
func (r *Router) manageRoseFilter(ctx context.Context, group int64, msg domain.ChannelMessage, cmd, tail string) string {
	store, ok := r.deps.Rose.(roseFilterStore)
	if !ok {
		return "Filters unavailable."
	}
	if cmd == "/filters" {
		rows, err := store.Filters(ctx, group, nil)
		if err != nil {
			return "Could not read filters."
		}
		var names []string
		for _, row := range rows {
			names = append(names, row.Keyword)
		}
		if len(names) == 0 {
			return "No filters yet."
		}
		return "Filters · " + strings.Join(names, ", ")
	}
	word, body, _ := strings.Cut(tail, " ")
	word = strings.ToLower(word)
	words := roseWords(word)
	if len(words) != 1 || word != words[0] || len(word) > 64 {
		return "Use /filter word response or /stop word."
	}
	f := domain.RoseFilter{Keyword: word}
	if cmd == "/filter" {
		f.Response = strings.TrimSpace(body)
		if id := roseReply(msg); id > 0 {
			src := r.groupSource(ctx, domain.RoseBotUserID, group, id)
			if src.ID == 0 || src.NoForwards || src.TTLPeriod != 0 {
				return "Choose an unprotected group message."
			}
			if src.Media != nil {
				f.MediaID = roseMediaID(src)
				if f.MediaID == 0 {
					return "Reply to a regular photo or GIF."
				}
				f.SourceID = id
			}
			if f.Response == "" {
				f.Response = src.Body
			}
		}
		if len([]rune(f.Response)) > 2048 || f.Response == "" && f.SourceID == 0 {
			return "Use /filter word response or reply to a photo or GIF. Limit 2048 characters."
		}
	}
	if err := store.SaveFilter(ctx, group, f); err != nil {
		return "Could not update the filter."
	}
	if cmd == "/stop" {
		return "Removed filter · " + word
	}
	return "Saved filter · " + word
}

func (r *Router) groupBotReplies(actor int64, res domain.SendChannelMessageResult, ids []int64) {
	m := res.Message
	if !res.Channel.Megagroup || actor <= 0 || actor != m.SenderUserID || m.From != (domain.Peer{Type: domain.PeerTypeUser, ID: actor}) || m.Forward != nil || m.Action != nil || domain.IsSystemUserID(actor) || strings.TrimSpace(m.Body) == "" || slices.Contains(ids, actor) {
		return
	}
	rose := slices.Contains(ids, domain.RoseBotUserID) && !strings.HasPrefix(strings.TrimSpace(m.Body), "/")
	ai := slices.Contains(ids, domain.ChatBotUserID)
	addressed := false
	for _, word := range strings.Fields(strings.ToLower(m.Body)) {
		switch strings.Trim(word, ",.!?:;") {
		case "@chatbot", "@mildly", "/ask", "/ask@chatbot":
			addressed = true
		}
	}
	ai = ai && (addressed || roseReply(m) > 0)
	if !rose && !ai {
		return
	}
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
		defer cancel()
		if r.userIsBot(ctx, actor) {
			return
		}
		group := res.Channel.ID
		reply := &domain.MessageReply{Peer: domain.Peer{Type: domain.PeerTypeChannel, ID: group}, MessageID: m.ID}
		if ai && (addressed || r.groupSource(ctx, domain.ChatBotUserID, group, roseReply(m)).SenderUserID == domain.ChatBotUserID) {
			if svc, ok := r.deps.Bots.(interface {
				MildlyGroupReply(context.Context, int64, string) domain.AIComposeText
			}); ok {
				member, err := r.deps.Channels.GetParticipant(ctx, actor, group, domain.ChatBotUserID)
				if err != nil || member.Status != domain.ChannelMemberActive {
					return
				}
				answer := svc.MildlyGroupReply(ctx, actor, m.Body)
				if answer.Text != "" {
					_, _ = r.botAPISendChannelMessage(ctx, domain.ChatBotUserID, group, answer.Text, answer.Entities, nil, nil, nil, true, false, reply)
				}
			}
			return
		}
		store, ok := r.deps.Rose.(roseFilterStore)
		if !rose || !ok {
			return
		}
		words := roseWords(m.Body)
		if len(words) == 0 {
			return
		}
		rows, err := store.Filters(ctx, group, words)
		if err != nil || len(rows) == 0 {
			return
		}
		f := rows[0]
		var media *domain.MessageMedia
		if f.SourceID > 0 {
			src := r.groupSource(ctx, domain.RoseBotUserID, group, f.SourceID)
			if f.MediaID == 0 || roseMediaID(src) != f.MediaID {
				return
			}
			media = src.Media
		}
		_, _ = r.botAPISendChannelMessage(ctx, domain.RoseBotUserID, group, f.Response, nil, media, nil, nil, true, false, reply)
	}()
}
