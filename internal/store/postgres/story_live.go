package postgres

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"

	"telesrv/internal/domain"
)

func (s *StoryStore) CreateLiveStory(ctx context.Context, req domain.StoryCreateRequest, call domain.GroupCall) (domain.LiveStoryCreateResult, error) {
	var result domain.LiveStoryCreateResult
	err := withTx(ctx, s.db, "create live story", func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtextextended($1, 0))`,
			fmt.Sprintf("live-story:%s:%d", req.Owner.Type, req.Owner.ID)); err != nil {
			return err
		}
		stories := NewStoryStore(tx)
		if existing, found, err := stories.storyByRandomID(ctx, req.Owner, req.RandomID); err != nil {
			return err
		} else if found {
			stream := liveStoryStream(existing)
			if stream == nil {
				return domain.ErrStoryIDInvalid
			}
			saved, found, err := NewGroupCallStore(tx).GetGroupCall(ctx, stream.CallID)
			if err != nil {
				return err
			}
			if !found || !saved.LiveStory() || saved.CreatorUserID != call.CreatorUserID {
				return domain.ErrGroupCallInvalid
			}
			result = domain.LiveStoryCreateResult{StoryCreateResult: domain.StoryCreateResult{Story: existing, Duplicate: true}, Call: saved}
			return nil
		}

		var activeStoryID int
		err := tx.QueryRow(ctx, `
SELECT story_id FROM group_calls
WHERE kind='live_story' AND state='active' AND story_owner_type=$1 AND story_owner_id=$2`,
			string(req.Owner.Type), req.Owner.ID).Scan(&activeStoryID)
		if err == nil {
			return domain.LiveStoryActiveError{StoryID: activeStoryID}
		}
		if !errors.Is(err, pgx.ErrNoRows) {
			return err
		}

		req.Media = &domain.MessageMedia{Kind: domain.MessageMediaKindVideoStream,
			VideoStream: &domain.StoryVideoStream{CallID: call.ID, CallAccessHash: call.AccessHash}}
		story, err := stories.CreateStory(ctx, req)
		if err != nil {
			return err
		}
		if story.Duplicate {
			return domain.ErrStoryIDInvalid
		}
		saved, err := scanGroupCall(tx.QueryRow(ctx, `
INSERT INTO group_calls (call_id, access_hash, channel_id, creator_user_id, kind, state, join_muted,
    created_at, story_owner_type, story_owner_id, story_id, story_messages_enabled, story_message_min_stars)
VALUES ($1,$2,0,$3,'live_story','active',true,$4,$5,$6,$7,$8,$9)
RETURNING `+groupCallColumns, call.ID, call.AccessHash, call.CreatorUserID, req.Date, string(req.Owner.Type), req.Owner.ID, story.Story.ID, call.StoryMessagesEnabled, call.StoryMessageMinStars))
		if err != nil {
			return err
		}
		result = domain.LiveStoryCreateResult{StoryCreateResult: story, Call: saved}
		return nil
	})
	return result, err
}

func liveStoryStream(story domain.Story) *domain.StoryVideoStream {
	if story.Media == nil || story.Media.Kind != domain.MessageMediaKindVideoStream {
		return nil
	}
	return story.Media.VideoStream
}

func endLiveStoryTx(ctx context.Context, tx pgx.Tx, call domain.GroupCall, now int) error {
	// These calls have no server recording. Retire the live item at the same
	// time as the call while preserving the original random ID for retries.
	_, err := tx.Exec(ctx, `
UPDATE stories
SET deleted=true, expire_date=LEAST(expire_date,$4), updated_at=now()
WHERE owner_peer_type=$1 AND owner_peer_id=$2 AND story_id=$3 AND NOT deleted`,
		string(call.StoryOwner.Type), call.StoryOwner.ID, call.StoryID, now)
	return err
}

func (s *StoryStore) GetLiveStoryForCall(ctx context.Context, owner domain.Peer, storyID int) (domain.Story, error) {
	return scanPGStory(s.db.QueryRow(ctx, `
SELECT `+storySelectColumns+`
FROM stories s
WHERE s.owner_peer_type=$1 AND s.owner_peer_id=$2 AND s.story_id=$3`,
		string(owner.Type), owner.ID, storyID), owner.ID)
}

func (s *StoryStore) LiveStoryVisible(ctx context.Context, viewerUserID int64, owner domain.Peer, id, now int) (bool, error) {
	var visible bool
	err := s.db.QueryRow(ctx, `
SELECT EXISTS(
    SELECT 1 FROM stories s
    WHERE s.owner_peer_type=$1 AND s.owner_peer_id=$2 AND s.story_id=$3
      AND s.media->>'kind' IN ('video_stream','document')
      AND ($5::integer = 0 OR (NOT s.deleted AND s.expire_date > $5))
      AND `+storyVisiblePredicate("$4")+`
)`, string(owner.Type), owner.ID, id, viewerUserID, now).Scan(&visible)
	return visible, err
}

func (s *GroupCallStore) ListInactiveLiveStoryHosts(ctx context.Context, cutoff, limit int) ([]int64, error) {
	rows, err := s.db.Query(ctx, `
SELECT c.call_id FROM group_calls c
WHERE c.kind='live_story' AND c.state='active' AND c.created_at < $1
  AND NOT EXISTS (
      SELECT 1 FROM group_call_participants p
      WHERE p.call_id=c.call_id AND p.user_id=c.creator_user_id AND NOT p.left_call
  )
ORDER BY c.created_at LIMIT $2`, cutoff, limit)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowTo[int64])
}

func (s *StoryStore) SaveLiveStoryReplay(ctx context.Context, call domain.GroupCall, doc domain.Document, now int) (domain.Story, error) {
	media, err := encodeMessageMedia(&domain.MessageMedia{Kind: domain.MessageMediaKindDocument, Document: &doc, Video: true})
	if err != nil {
		return domain.Story{}, err
	}
	return scanPGStory(s.db.QueryRow(ctx, `
UPDATE stories
SET deleted=false, edited=true, media=$5::jsonb, expire_date=$4+86400, updated_at=now()
WHERE owner_peer_type=$1 AND owner_peer_id=$2 AND story_id=$3 AND deleted
  AND media->>'kind'='video_stream' AND media->'video_stream'->>'call_id'=$6::text
RETURNING `+storyReturningColumns,
		string(call.StoryOwner.Type), call.StoryOwner.ID, call.StoryID, now, media, fmt.Sprint(call.ID)), call.CreatorUserID)
}
