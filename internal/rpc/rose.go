package rpc

import (
	"context"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/owpengram/owpengram-td/tg"
	"go.uber.org/zap"

	"telesrv/internal/clienttext"
	"telesrv/internal/domain"
)

type RoseWarnings interface {
	Warn(context.Context, int64, int64, int64, int, string) error
	WarningCount(context.Context, int64, int64) (int, error)
	ResetWarnings(context.Context, int64, int64) error
}

const roseHelp = "Rose moderation commands\n\nReply to a member with /warn, /warnings, /resetwarns, /ban, /mute, /unmute or /del. Use /unban with a reply or a numeric user ID. Group admins need the matching Telegram permission.\n\nUse /filter hello Hi there! or reply to a photo or GIF with /filter hello. List with /filters and remove with /stop hello."

func (r *Router) maybeHandleRose(origin int64, res domain.SendChannelMessageResult, session domain.ClientSessionMetadata) {
	if r.deps.Rose == nil || !res.Channel.Megagroup || origin == 0 || origin != res.Message.SenderUserID ||
		res.Message.From.Type != domain.PeerTypeUser || res.Message.From.ID != origin || res.Message.Forward != nil {
		return
	}
	command, tail, _ := strings.Cut(strings.TrimSpace(res.Message.Body), " ")
	command, bot, _ := strings.Cut(strings.ToLower(command), "@")
	if bot != "" && bot != "rosemodbot" {
		return
	}
	switch command {
	case "/filter", "/filters", "/stop", "/help", "/warn", "/warnings", "/resetwarns", "/ban", "/unban", "/mute", "/unmute", "/del":
		go r.handleRose(origin, res.Channel, res.Message, command, strings.TrimSpace(tail), session)
	}
}

func (r *Router) handleRose(origin int64, group domain.Channel, msg domain.ChannelMessage, command, tail string, session domain.ClientSessionMetadata) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	ctx = WithUserID(ctx, origin)
	view, err := r.deps.Channels.ResolveChannel(ctx, origin, group.ID)
	if err != nil || !view.Channel.Megagroup || view.Self.Status != domain.ChannelMemberActive {
		return
	}
	member, err := r.deps.Channels.GetParticipant(ctx, origin, group.ID, domain.RoseBotUserID)
	if err != nil || member.Status != domain.ChannelMemberActive {
		return
	}
	channel := &tg.InputChannel{ChannelID: group.ID, AccessHash: view.Channel.AccessHash}
	send := func(text string) {
		if _, err := r.BotAPISendMessage(ctx, domain.RoseBotUserID, -botAPIChannelChatIDBase-group.ID, clienttext.For(clienttext.With(ctx, session)).Translate(text), nil, nil, domain.BotAPISendOptions{Silent: true, Reply: domain.BotAPIReplyParameters{MessageID: msg.ID}}); err != nil {
			r.log.Debug("Rose reply failed", zap.Error(err))
		}
	}
	if command == "/filter" || command == "/stop" || command == "/filters" {
		if view.Self.Role != domain.ChannelRoleCreator && view.Self.Role != domain.ChannelRoleAdmin {
			send("Only group admins can manage filters.")
			return
		}
		send(r.manageRoseFilter(ctx, group.ID, msg, command, tail))
		return
	}
	if command == "/help" {
		send(roseHelp)
		return
	}
	if command == "/del" {
		if !roseCan(view.Self, true) || !roseCan(member, true) {
			send("Both you and Rose need permission to delete messages.")
			return
		}
		replyID := roseReply(msg)
		if replyID == 0 {
			send("Reply to a message with /del.")
			return
		}
		if _, err := r.onChannelsDeleteMessages(ctx, &tg.ChannelsDeleteMessagesRequest{Channel: channel, ID: []int{replyID}}); err != nil {
			send("Rose could not delete that message.")
		}
		return
	}
	if !roseCan(view.Self, false) || !roseCan(member, false) {
		send("Both you and Rose need permission to restrict members.")
		return
	}
	target := r.roseTarget(ctx, group.ID, origin, msg, tail, command)
	if target == 0 || target == origin || domain.IsSystemUserID(target) {
		send("Reply to a member or use /unban with their numeric ID.")
		return
	}
	if command == "/warn" || command == "/resetwarns" {
		targetMember, err := r.deps.Channels.GetParticipant(ctx, origin, group.ID, target)
		if err != nil || targetMember.Status != domain.ChannelMemberActive || targetMember.Role != domain.ChannelRoleMember {
			send("Choose an active group member.")
			return
		}
	}
	reply, err := r.roseModerate(ctx, channel, origin, target, msg.ID, command, tail)
	if err != nil {
		send("Rose could not complete that action.")
		return
	}
	send(reply)
}

func (r *Router) roseModerate(ctx context.Context, channel *tg.InputChannel, actor, target int64, messageID int, command, reason string) (string, error) {
	switch command {
	case "/warn", "/warnings":
		if command == "/warn" {
			if len(reason) > 240 {
				return "The warning reason must fit in 240 bytes.", nil
			}
			if err := r.deps.Rose.Warn(ctx, channel.ChannelID, target, actor, messageID, reason); err != nil {
				return "", err
			}
		}
		count, err := r.deps.Rose.WarningCount(ctx, channel.ChannelID, target)
		return fmt.Sprintf("User %d has %d warning(s).", target, count), err
	case "/resetwarns":
		return "Warnings cleared.", r.deps.Rose.ResetWarnings(ctx, channel.ChannelID, target)
	case "/mute", "/unmute", "/ban", "/unban":
		rights := tg.ChatBannedRights{}
		if command == "/ban" {
			rights.ViewMessages = true
		}
		if command == "/mute" {
			rights.SendMessages = true
			rights.SendPlain = true
			rights.SendMedia = true
			rights.SendStickers = true
			rights.SendGifs = true
			rights.SendPolls = true
			rights.SendPhotos = true
			rights.SendVideos = true
			rights.SendRoundvideos = true
			rights.SendAudios = true
			rights.SendVoices = true
			rights.SendDocs = true
			rights.SendGames = true
			rights.SendInline = true
			rights.EmbedLinks = true
		}
		_, err := r.onChannelsEditBanned(ctx, &tg.ChannelsEditBannedRequest{
			Channel: channel, Participant: &tg.InputPeerUser{UserID: target}, BannedRights: rights,
		})
		return map[string]string{"/ban": "Member banned.", "/unban": "Ban lifted.", "/mute": "Member muted.", "/unmute": "Mute lifted."}[command], err
	default:
		return roseHelp, nil
	}
}

func roseCan(member domain.ChannelMember, deleteMessages bool) bool {
	if member.Status != domain.ChannelMemberActive {
		return false
	}
	return member.Role == domain.ChannelRoleCreator || member.Role == domain.ChannelRoleAdmin &&
		((deleteMessages && member.AdminRights.DeleteMessages) || (!deleteMessages && member.AdminRights.BanUsers))
}

func roseReply(msg domain.ChannelMessage) int {
	if msg.ReplyTo == nil || msg.ReplyTo.MessageID <= 0 || msg.ReplyTo.External != nil {
		return 0
	}
	peer := msg.ReplyTo.Peer
	if peer.ID != 0 && (peer.Type != domain.PeerTypeChannel || peer.ID != msg.ChannelID) {
		return 0
	}
	return msg.ReplyTo.MessageID
}

func (r *Router) roseTarget(ctx context.Context, group, actor int64, msg domain.ChannelMessage, tail, command string) int64 {
	if id := roseReply(msg); id != 0 {
		result, err := r.deps.Channels.GetMessages(ctx, actor, group, []int{id})
		if err == nil && len(result.Messages) > 0 && result.Messages[0].From.Type == domain.PeerTypeUser {
			return result.Messages[0].From.ID
		}
		return 0
	}
	if command == "/unban" {
		if id, err := strconv.ParseInt(tail, 10, 64); err == nil && id > 0 {
			return id
		}
	}
	return 0
}
