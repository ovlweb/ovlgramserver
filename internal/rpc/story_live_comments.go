package rpc

import (
	"context"
	"errors"
	"strings"
	"unicode/utf8"

	"github.com/owpengram/owpengram-td/tg"

	"telesrv/internal/domain"
)

type liveStoryCommentsService interface {
	SendLiveStoryComment(context.Context, domain.LiveStoryComment) (domain.LiveStoryCommentResult, error)
	SetLiveStoryComments(context.Context, int64, *bool, *int64) (domain.GroupCall, error)
	LiveStoryDonors(context.Context, int64, int64) (int64, []domain.LiveStoryDonor, error)
}

func (r *Router) onPhoneSendLiveStoryComment(ctx context.Context, req *tg.PhoneSendGroupCallMessageRequest) (any, error) {
	if req == nil || req.RandomID == 0 {
		return nil, randomIDEmptyErr()
	}
	scope, err := r.groupCallScopeFrom(ctx, req.Call)
	if err != nil {
		return nil, err
	}
	service, ok := r.deps.GroupCalls.(liveStoryCommentsService)
	if !scope.call.LiveStory() || !ok {
		return nil, methodInvalidErr()
	}
	stars, _ := req.GetAllowPaidStars()
	if stars < 0 || stars > maxChannelPaidMessageStars {
		return nil, starsAmountInvalidErr()
	}
	if sendAs, ok := req.GetSendAs(); ok {
		if _, err := r.groupCallJoinAsChannelID(scope, sendAs); err != nil {
			return nil, err
		}
	}
	if strings.TrimSpace(req.Message.Text) == "" && stars == 0 {
		return nil, messageEmptyErr()
	}
	if utf8.RuneCountInString(req.Message.Text) > 255 {
		return nil, tgerr400("MESSAGE_TOO_LONG")
	}
	if err := validateStoryCaptionEntities(req.Message.Text, req.Message.Entities); err != nil {
		return nil, err
	}

	now := int(r.clock.Now().Unix())
	saved, err := service.SendLiveStoryComment(ctx, domain.LiveStoryComment{
		CallID: scope.call.ID, SenderUserID: scope.userID, RandomID: req.RandomID, Date: now,
		Text: req.Message.Text, Entities: domainMessageEntitiesForViewer(scope.userID, req.Message.Entities), Stars: stars,
	})
	if err != nil {
		switch {
		case errors.Is(err, domain.ErrStarsInsufficient):
			return nil, tgerr400("BALANCE_TOO_LOW")
		case errors.Is(err, domain.ErrStarsInvalidAmount):
			return nil, starsAmountInvalidErr()
		case errors.Is(err, domain.ErrLiveStoryCommentsDisabled):
			return nil, tgerr400("GROUPCALL_MESSAGES_DISABLED")
		case errors.Is(err, domain.ErrLiveStoryDonationRequired):
			return nil, starsAmountInvalidErr()
		default:
			return nil, groupCallErr(err)
		}
	}
	comment := saved.Comment
	msg := &tg.GroupCallMessage{
		ID: comment.ID, Date: comment.Date, FromID: &tg.PeerUser{UserID: comment.SenderUserID},
		FromAdmin: comment.SenderUserID == scope.call.CreatorUserID,
		Message:   tg.TextWithEntities{Text: comment.Text, Entities: tgMessageEntities(comment.Entities)},
	}
	if comment.Stars > 0 {
		msg.SetPaidMessageStars(comment.Stars)
	}
	update := &tg.UpdateGroupCallMessage{Call: &tg.InputGroupCall{ID: scope.call.ID, AccessHash: scope.call.AccessHash}, Message: *msg}
	// Reconcile the sender's pending bubble before the canonical message arrives.
	// Only the sender knows the random ID, including on a retried send.
	ack := &tg.UpdateMessageID{RandomID: req.RandomID, ID: comment.ID}
	out := r.groupCallUpdateContainer(ctx, scope.userID, domain.Channel{}, ack, []int64{comment.SenderUserID})
	out.Updates = append(out.Updates, update)
	if comment.Stars > 0 {
		out.Updates = append(out.Updates, &tg.UpdateStarsBalance{Balance: &tg.StarsAmount{Amount: saved.SenderBalance}})
	}
	if !saved.Duplicate {
		for _, viewerID := range r.conferenceCallRecipients(ctx, scope.call.ID) {
			if viewerID == scope.userID {
				continue
			}
			if viewerID != scope.call.CreatorUserID {
				allowed, err := r.liveStoryVisibleTo(ctx, viewerID, scope.call.StoryOwner, scope.call.StoryID, now)
				if err != nil || !allowed {
					continue
				}
			}
			updates := r.groupCallUpdateContainer(ctx, viewerID, domain.Channel{}, update, []int64{comment.SenderUserID})
			if comment.Stars > 0 && scope.call.StoryOwner.Type == domain.PeerTypeUser && viewerID == scope.call.StoryOwner.ID {
				updates.Updates = append(updates.Updates, &tg.UpdateStarsBalance{Balance: &tg.StarsAmount{Amount: saved.HostBalance}})
			}
			r.pushUserMessageTransient(ctx, viewerID, "live story comment", updates)
		}
	}
	return out, nil
}

func (r *Router) toggleLiveStoryComments(ctx context.Context, scope *groupCallScope, req *tg.PhoneToggleGroupCallSettingsRequest) (tg.UpdatesClass, error) {
	service, ok := r.deps.GroupCalls.(liveStoryCommentsService)
	if !ok {
		return nil, methodInvalidErr()
	}
	var enabled *bool
	var minimum *int64
	if value, ok := req.GetMessagesEnabled(); ok {
		enabled = &value
	}
	if value, ok := req.GetSendPaidMessagesStars(); ok {
		if value < 0 || value > maxChannelPaidMessageStars {
			return nil, starsAmountInvalidErr()
		}
		minimum = &value
	}
	if enabled == nil && minimum == nil {
		return nil, groupCallNotModifiedErr()
	}
	call, err := service.SetLiveStoryComments(ctx, scope.call.ID, enabled, minimum)
	if err != nil {
		return nil, groupCallErr(err)
	}
	r.pushConferenceGroupCallUpdate(ctx, call)
	return r.groupCallUpdateContainer(ctx, scope.userID, domain.Channel{},
		groupCallUpdateFor(domain.Channel{}, call, scope.userID, true, r.cfg.PublicBaseURL), nil), nil
}

func (r *Router) onPhoneGetLiveStoryStars(ctx context.Context, req *tg.PhoneGetGroupCallStarsRequest) (any, error) {
	scope, err := r.groupCallScopeFrom(ctx, req.Call)
	if err != nil {
		return nil, err
	}
	service, ok := r.deps.GroupCalls.(liveStoryCommentsService)
	if !scope.call.LiveStory() || !ok {
		return nil, methodInvalidErr()
	}
	total, donors, err := service.LiveStoryDonors(ctx, scope.call.ID, scope.userID)
	if err != nil {
		return nil, internalErr()
	}
	out := &tg.PhoneGroupCallStars{TotalStars: total}
	ids := make([]int64, 0, len(donors))
	for _, donor := range donors {
		p := tg.GroupCallDonor{Top: donor.Top, My: donor.UserID == scope.userID, Stars: donor.Stars}
		p.SetPeerID(&tg.PeerUser{UserID: donor.UserID})
		out.TopDonors = append(out.TopDonors, p)
		ids = append(ids, donor.UserID)
	}
	out.Users = r.tgUsersForIDs(ctx, scope.userID, ids)
	return out, nil
}
