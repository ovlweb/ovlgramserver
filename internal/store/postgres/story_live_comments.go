package postgres

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5"

	"telesrv/internal/domain"
)

func (s *GroupCallStore) SendLiveStoryComment(ctx context.Context, comment domain.LiveStoryComment) (domain.LiveStoryCommentResult, error) {
	var result domain.LiveStoryCommentResult
	err := withTx(ctx, s.db, "send live story comment", func(tx pgx.Tx) error {
		call, err := lockGroupCallTx(ctx, tx, comment.CallID)
		if err != nil {
			return err
		}
		if !call.LiveStory() {
			return domain.ErrGroupCallInvalid
		}
		entitiesJSON, err := encodeMessageEntities(comment.Entities)
		if err != nil {
			return err
		}
		existing := comment
		var existingEntities string
		err = tx.QueryRow(ctx, `SELECT id,message_date,message,entities::text,stars FROM live_story_comments
WHERE call_id=$1 AND sender_user_id=$2 AND random_id=$3`, comment.CallID, comment.SenderUserID, comment.RandomID).
			Scan(&existing.ID, &existing.Date, &existing.Text, &existingEntities, &existing.Stars)
		if err == nil {
			existing.Entities, err = decodeMessageEntities(existingEntities)
			result.Comment, result.Duplicate = existing, true
			if err == nil && existing.Stars > 0 {
				var balance domain.StarsBalance
				balance, err = NewStarsStore(tx).GetBalance(ctx, comment.SenderUserID)
				result.SenderBalance = balance.Balance
			}
			return err
		}
		if !errors.Is(err, pgx.ErrNoRows) {
			return err
		}
		if !call.Active() {
			return domain.ErrGroupCallDiscarded
		}
		host := comment.SenderUserID == call.CreatorUserID
		if !host {
			var joined bool
			if err := tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM group_call_participants
WHERE call_id=$1 AND user_id=$2 AND NOT left_call)`, call.ID, comment.SenderUserID).Scan(&joined); err != nil {
				return err
			}
			if !joined {
				return domain.ErrGroupCallNotJoined
			}
		}
		if !call.StoryMessagesEnabled && comment.Stars == 0 {
			return domain.ErrLiveStoryCommentsDisabled
		}
		if host && comment.Stars != 0 {
			return domain.ErrStarsInvalidAmount
		}
		if !host && comment.Text != "" && comment.Stars < call.StoryMessageMinStars {
			return domain.ErrLiveStoryDonationRequired
		}
		if comment.Stars > 0 {
			if err := transferLiveStoryStars(ctx, tx, call, comment, &result); err != nil {
				return err
			}
		}
		if err := tx.QueryRow(ctx, `
INSERT INTO live_story_comments (call_id,sender_user_id,random_id,message_date,message,entities,stars)
VALUES ($1,$2,$3,$4,$5,$6::jsonb,$7) RETURNING id`, call.ID, comment.SenderUserID, comment.RandomID,
			comment.Date, comment.Text, entitiesJSON, comment.Stars).Scan(&comment.ID); err != nil {
			return err
		}
		result.Comment = comment
		return nil
	})
	return result, err
}

func transferLiveStoryStars(ctx context.Context, tx pgx.Tx, call domain.GroupCall, comment domain.LiveStoryComment, result *domain.LiveStoryCommentResult) error {
	const reason = domain.StarsReasonLiveStoryDonation
	const title = "Live Story donation"
	sender := domain.Peer{Type: domain.PeerTypeUser, ID: comment.SenderUserID}
	stars := NewStarsStore(tx)
	if call.StoryOwner.Type == domain.PeerTypeUser {
		// Lock both accounts in the same order so simultaneous cross-donations
		// cannot hold each other's balance row.
		if _, err := tx.Exec(ctx, `INSERT INTO stars_balances(user_id)
SELECT id FROM unnest($1::bigint[]) AS id ORDER BY id ON CONFLICT DO NOTHING`,
			[]int64{sender.ID, call.StoryOwner.ID}); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `SELECT user_id FROM stars_balances
WHERE user_id=ANY($1::bigint[]) ORDER BY user_id FOR UPDATE`, []int64{sender.ID, call.StoryOwner.ID}); err != nil {
			return err
		}
	}
	balance, err := stars.Debit(ctx, sender.ID, comment.Stars, reason, call.StoryOwner, comment.Date, title, "")
	if err != nil {
		return err
	}
	result.SenderBalance = balance.Balance
	if call.StoryOwner.Type == domain.PeerTypeUser {
		balance, err := stars.Credit(ctx, call.StoryOwner.ID, comment.Stars, reason, sender, comment.Date, title, "")
		result.HostBalance = balance.Balance
		return err
	}
	if _, err := tx.Exec(ctx, `
INSERT INTO channel_stars_balances(channel_id,balance) VALUES($1,$2)
ON CONFLICT(channel_id) DO UPDATE SET balance=channel_stars_balances.balance+EXCLUDED.balance, updated_at=now()`,
		call.StoryOwner.ID, comment.Stars); err != nil {
		return err
	}
	_, err = tx.Exec(ctx, `
INSERT INTO channel_stars_transactions(channel_id,actor_user_id,amount,reason,peer_type,peer_id,date)
VALUES($1,$2,$3,$4,'user',$2,$5)`, call.StoryOwner.ID, sender.ID, comment.Stars, string(reason), comment.Date)
	return err
}

func (s *GroupCallStore) SetLiveStoryComments(ctx context.Context, id int64, enabled *bool, minStars *int64) (domain.GroupCall, error) {
	call, err := scanGroupCall(s.db.QueryRow(ctx, `
UPDATE group_calls SET story_messages_enabled=COALESCE($2, story_messages_enabled),
   story_message_min_stars=COALESCE($3, story_message_min_stars)
WHERE call_id=$1 AND kind='live_story' AND state='active'
RETURNING `+groupCallColumns, id, enabled, minStars))
	if errors.Is(err, pgx.ErrNoRows) {
		return domain.GroupCall{}, domain.ErrGroupCallDiscarded
	}
	return call, err
}

func (s *GroupCallStore) LiveStoryDonors(ctx context.Context, id, viewer int64) (int64, []domain.LiveStoryDonor, error) {
	rows, err := s.db.Query(ctx, `
WITH ranked AS (
    SELECT sender_user_id, SUM(stars)::bigint AS stars,
        row_number() OVER(ORDER BY SUM(stars) DESC, sender_user_id) AS rank,
        SUM(SUM(stars)) OVER()::bigint AS total
    FROM live_story_comments WHERE call_id=$1 AND stars>0 GROUP BY sender_user_id
)
SELECT sender_user_id, stars, rank<=10, total FROM ranked
WHERE rank<=10 OR sender_user_id=$2 ORDER BY rank`, id, viewer)
	if err != nil {
		return 0, nil, err
	}
	defer rows.Close()
	var total int64
	var donors []domain.LiveStoryDonor
	for rows.Next() {
		var donor domain.LiveStoryDonor
		if err := rows.Scan(&donor.UserID, &donor.Stars, &donor.Top, &total); err != nil {
			return 0, nil, err
		}
		donors = append(donors, donor)
	}
	return total, donors, rows.Err()
}
