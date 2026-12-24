package rpc

import (
	"context"
	"time"

	"github.com/owpengram/owpengram-td/tg"
	"go.uber.org/zap"

	"telesrv/internal/domain"
	"telesrv/internal/sfu"
)

func (r *Router) liveStoryVisibleTo(ctx context.Context, viewer int64, owner domain.Peer, id, now int) (bool, error) {
	stories, ok := r.deps.Stories.(interface {
		LiveStoryVisible(context.Context, int64, domain.Peer, int, int) (bool, error)
	})
	if !ok {
		return false, nil
	}
	return stories.LiveStoryVisible(ctx, viewer, owner, id, now)
}

func (r *Router) finishLiveStory(ctx context.Context, creator int64, call domain.GroupCall, viewers []domain.GroupCallParticipant, now int) *tg.Updates {
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 3*time.Minute)
	defer cancel()
	tombstone := domain.Story{Owner: call.StoryOwner, ID: call.StoryID, Deleted: true}
	finalStory := tombstone
	replay, err := r.saveLiveStoryReplay(ctx, call, now)
	if err != nil {
		r.log.Warn("save live story replay", zap.Int64("call_id", call.ID), zap.Error(err))
	} else if replay.ID != 0 {
		finalStory = replay
	}
	r.invalidateStoryProjectionCacheForPeer(call.StoryOwner)
	r.pushConferenceGroupCallUpdateTo(ctx, call, groupCallParticipantUserIDs(viewers))
	if err := r.recordStoryChange(ctx, creator, finalStory); err != nil {
		r.log.Warn("publish ended live story", zap.Error(err))
	}

	if call.StoryOwner.Type == domain.PeerTypeUser {
		stories, ok := r.deps.Stories.(interface {
			GetLiveStoryForCall(context.Context, domain.Peer, int) (domain.Story, error)
		})
		if ok {
			before, err := stories.GetLiveStoryForCall(ctx, call.StoryOwner, call.StoryID)
			if err == nil {
				before.Deleted = false
				before.ExpireDate = now + 1
				if finalStory.Deleted {
					err = r.fanoutDeletedUserStory(ctx, call.StoryOwner.ID, before, tombstone, now)
				} else {
					err = r.fanoutStoryPrivacyChange(ctx, call.StoryOwner.ID, before, finalStory)
				}
			}
			if err != nil {
				r.log.Warn("fan out ended live story", zap.Error(err))
			}
		}
	} else if err := r.fanoutChannelLiveStory(ctx, creator, finalStory); err != nil {
		r.log.Warn("fan out ended channel live story", zap.Error(err))
	}
	out := r.groupCallUpdateContainer(ctx, creator, domain.Channel{},
		groupCallUpdateFor(domain.Channel{}, call, creator, true, r.cfg.PublicBaseURL), nil)
	out.Updates = append(out.Updates, &tg.UpdateStory{Peer: tgPeer(call.StoryOwner), Story: tgStoryItem(finalStory)})
	return out
}

func (r *Router) saveLiveStoryReplay(ctx context.Context, call domain.GroupCall, now int) (domain.Story, error) {
	recorder, ok := r.deps.SFU.(interface {
		FinishLiveStoryRecording(context.Context, int64) (sfu.LiveStoryReplay, error)
	})
	if !ok {
		if r.deps.SFU != nil {
			_ = r.deps.SFU.CloseRoom(ctx, call.ID)
		}
		return domain.Story{}, nil
	}
	replay, err := recorder.FinishLiveStoryRecording(ctx, call.ID)
	if err != nil || len(replay.MP4) == 0 {
		return domain.Story{}, err
	}
	if r.deps.Files == nil {
		return domain.Story{}, domain.ErrDocumentInvalid
	}
	doc, err := r.deps.Files.CreateDocumentFromBytes(ctx, replay.MP4, domain.DocumentSpec{
		MimeType: "video/mp4", NosoundVideo: !replay.HasAudio,
		Attributes: []domain.DocumentAttribute{{
			Kind: domain.DocAttrVideo, W: replay.Width, H: replay.Height, Duration: replay.Duration,
			SupportsStreaming: true, NoSound: !replay.HasAudio, VideoCodec: "avc1",
		}},
	})
	if err != nil {
		return domain.Story{}, err
	}
	stories, ok := r.deps.Stories.(interface {
		SaveLiveStoryReplay(context.Context, domain.GroupCall, domain.Document, int) (domain.Story, error)
	})
	if !ok {
		return domain.Story{}, domain.ErrStoryNotFound
	}
	return stories.SaveLiveStoryReplay(ctx, call, doc, now)
}
