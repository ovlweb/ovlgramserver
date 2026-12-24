package rpc

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"

	"time"

	"github.com/owpengram/owpengram-td/tg"

	"telesrv/internal/compat/tdesktop"
	"telesrv/internal/domain"
)

type PromotionDismissals interface {
	SponsoredEnabled(context.Context, int64) (bool, error)
	SetSponsoredEnabled(context.Context, int64, bool) error
	Hidden(context.Context, int64, string) (bool, error)
	Hide(context.Context, int64, string) error
}

func (r *Router) onHelpGetPromoData(ctx context.Context, _ *tg.HelpGetPromoDataRequest) (any, error) {
	now := r.clock.Now()
	empty := tdesktop.PromoData(now)
	p := r.cfg.Promotion
	if p.PSAChannelID == 0 || r.deps.Channels == nil || r.deps.Promotions == nil {
		return empty, nil
	}
	userID, _, err := r.currentUserID(ctx)
	if err != nil {
		return nil, internalErr()
	}
	if userID == 0 {
		return empty, nil
	}
	hidden, err := r.deps.Promotions.Hidden(ctx, userID, promotionKey(p.PSAChannelID, p.PSAText))
	if err != nil {
		return nil, internalErr()
	}
	if hidden {
		return empty, nil
	}
	view, err := r.deps.Channels.ResolveChannel(ctx, userID, p.PSAChannelID)
	if err != nil || !publicPromotionChannel(view.Channel) {
		return empty, nil
	}
	out := &tg.HelpPromoData{Expires: int(now.Add(5 * time.Minute).Unix()), Chats: tgChannels(userID, []domain.Channel{view.Channel})}
	out.SetPeer(&tg.PeerChannel{ChannelID: view.Channel.ID})
	out.SetPsaType("announcement")
	out.SetPsaMessage(p.PSAText)
	return out, nil
}

func (r *Router) onHelpHidePromoData(ctx context.Context, req *tg.HelpHidePromoDataRequest) (any, error) {
	p := r.cfg.Promotion
	if p.PSAChannelID == 0 || r.deps.Promotions == nil {
		return false, nil
	}
	userID, _, err := r.currentUserID(ctx)
	if err != nil {
		return nil, internalErr()
	}
	if userID == 0 {
		return false, nil
	}
	peer, err := r.checkedDomainPeerFromInputPeer(ctx, userID, req.Peer)
	if err != nil {
		return nil, err
	}
	if peer.Type != domain.PeerTypeChannel || peer.ID != p.PSAChannelID {
		return false, nil
	}
	if err := r.deps.Promotions.Hide(ctx, userID, promotionKey(p.PSAChannelID, p.PSAText)); err != nil {
		return nil, internalErr()
	}
	return true, nil
}

func publicPromotionChannel(channel domain.Channel) bool {
	return channel.Broadcast && !channel.Deleted && channel.Username != ""
}

func promotionKey(channelID int64, body string) string {
	return fmt.Sprintf("%x", sha256.Sum256([]byte(fmt.Sprintf("%d\n%s", channelID, body))))
}

func (r *Router) onAccountToggleSponsoredMessages(ctx context.Context, req *tg.AccountToggleSponsoredMessagesRequest) (any, error) {
	id, _, err := r.currentUserID(ctx)
	if err != nil || id == 0 || r.deps.Promotions == nil {
		return nil, internalErr()
	}
	if err := r.deps.Promotions.SetSponsoredEnabled(ctx, id, req.Enabled); err != nil {
		return nil, internalErr()
	}
	r.invalidateRPCProjectionForUser(id)
	return true, nil
}

func (r *Router) campaigns() []domain.AdCampaign {
	if r.cfg.Campaigns != nil {
		return r.cfg.Campaigns()
	}
	return r.cfg.Promotion.Campaigns()
}

func sponsorToken(ad domain.AdCampaign) []byte {
	data, _ := json.Marshal(ad)
	sum := sha256.Sum256(data)
	return sum[:16]
}

func (r *Router) onSponsoredEvent(ctx context.Context, randomID []byte) (bool, error) {
	for _, ad := range r.campaigns() {
		if !ad.Paused && bytes.Equal(randomID, sponsorToken(ad)) {
			id, _, err := r.currentUserID(ctx)
			if err != nil {
				return false, internalErr()
			}
			return id > 0, nil
		}
	}
	return false, nil
}

func (r *Router) onMessagesGetSponsoredMessages(ctx context.Context, req *tg.MessagesGetSponsoredMessagesRequest) (tg.MessagesSponsoredMessagesClass, error) {
	empty := &tg.MessagesSponsoredMessagesEmpty{}
	ads := r.campaigns()
	if len(ads) == 0 || r.deps.Users == nil {
		return empty, nil
	}
	id, _, err := r.currentUserID(ctx)
	if err != nil {
		return nil, internalErr()
	}
	if id == 0 {
		return empty, nil
	}
	user, err := r.deps.Users.Self(ctx, id)
	if err != nil {
		return nil, internalErr()
	}
	if user.PremiumActiveAt(r.clock.Now().Unix()) {
		if r.deps.Promotions == nil {
			return empty, nil
		}
		enabled, err := r.deps.Promotions.SponsoredEnabled(ctx, id)
		if err != nil {
			return nil, internalErr()
		}
		if !enabled {
			return empty, nil
		}
	}
	switch req.Peer.(type) {
	case *tg.InputPeerChannel, *tg.InputPeerUser:
	default:
		return empty, nil
	}
	peer, err := r.checkedDomainPeerFromInputPeer(ctx, id, req.Peer)
	if err != nil {
		return nil, err
	}
	placement := "channel"
	if peer.Type == domain.PeerTypeUser {
		bot, found, err := r.deps.Users.ByID(ctx, id, peer.ID)
		if err != nil || !found || !bot.Bot || req.MsgID != 0 {
			return empty, nil
		}
		placement = "bot"
	} else {
		if r.deps.Channels == nil {
			return empty, nil
		}
		view, err := r.deps.Channels.ResolveChannel(ctx, id, peer.ID)
		if err != nil || !publicPromotionChannel(view.Channel) || view.Channel.RestrictedSponsored {
			return empty, nil
		}
		if req.MsgID > 0 {
			placement = "video"
		}
	}
	out := &tg.MessagesSponsoredMessages{}
	for _, ad := range ads {
		if ad.Paused || ad.Placement != placement || (ad.Target != 0 && ad.Target != peer.ID) {
			continue
		}
		msg := tg.SponsoredMessage{RandomID: sponsorToken(ad), Title: ad.Title, Message: ad.Text, URL: ad.URL, ButtonText: ad.Button, SponsorInfo: ad.Title, Recommended: ad.Recommended}
		if msg.ButtonText == "" {
			msg.ButtonText = "Open"
		}
		if ad.MediaPost > 0 && r.deps.Channels != nil {
			view, err := r.deps.Channels.ResolveChannel(ctx, id, ad.MediaChannel)
			if err == nil && publicPromotionChannel(view.Channel) && !view.Channel.NoForwards {
				history, err := r.deps.Channels.GetMessages(ctx, id, ad.MediaChannel, []int{ad.MediaPost})
				if err == nil && len(history.Messages) == 1 {
					post := history.Messages[0]
					if !post.NoForwards && post.Media != nil && (post.Media.Photo != nil || post.Media.Video) {
						msg.SetMedia(tgMessageMedia(post.Media))
					}
				}
			}
		}
		if placement == "video" {
			msg.SetMinDisplayDuration(3)
			msg.SetMaxDisplayDuration(10)
		}
		out.Messages = append(out.Messages, msg)
	}
	count := len(out.Messages)
	if count == 0 {
		return empty, nil
	}
	if count > 1 {
		start := int((r.clock.Now().Unix()/60 + id) % int64(count))
		out.Messages = append(out.Messages[start:], out.Messages[:start]...)
		if placement == "channel" {
			out.SetPostsBetween(8)
		}
	}
	if placement == "video" {
		out.SetStartDelay(5)
		out.SetBetweenDelay(60)
	}
	return out, nil
}
