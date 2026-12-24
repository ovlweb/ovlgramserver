package postgres

import (
	"context"
	"github.com/jackc/pgx/v5"
)

// RepairDiscussionEdits reconciles older edits only while both channels are
// still linked, the source is newer and the root is the original auto-forward.
func (s *ChannelStore) RepairDiscussionEdits(ctx context.Context, tx pgx.Tx) (int, error) {
	rows, err := tx.Query(ctx, `SELECT p.channel_id,p.id FROM channel_messages p JOIN channel_messages d ON (d.channel_id,d.id)=(p.discussion_channel_id,p.discussion_message_id) WHERE p.edit_date>COALESCE(d.edit_date,0) AND NOT p.deleted AND NOT d.deleted AND p.body IS DISTINCT FROM d.body ORDER BY p.channel_id,p.id LIMIT 100 FOR UPDATE OF p,d`)
	if err != nil {
		return 0, err
	}
	type ref struct {
		Channel int64
		ID      int
	}
	refs, err := pgx.CollectRows(rows, pgx.RowToStructByPos[ref])
	if err != nil {
		return 0, err
	}
	n := 0
	for _, r := range refs {
		ch, err := getChannelByID(ctx, tx, r.Channel)
		if err != nil {
			return 0, err
		}
		post, err := s.getChannelMessage(ctx, tx, r.Channel, r.ID)
		if err != nil {
			return 0, err
		}
		updated, err := s.mirrorPostEdit(ctx, tx, ch, post, post.SenderUserID)
		if err != nil {
			return 0, err
		}
		if updated != nil {
			n++
		}
	}
	return n, nil
}
