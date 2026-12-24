package postgres

import (
	"context"
	"errors"
	"github.com/jackc/pgx/v5"
	"telesrv/internal/domain"
)

// Keep the original forward and discussion thread intact. Only the linked root
// is updated, never an ordinary forwarded copy or a reply in the group.
func (s *ChannelStore) mirrorPostEdit(ctx context.Context, tx pgx.Tx, ch domain.Channel, post domain.ChannelMessage, actor int64) (*domain.EditChannelMessageResult, error) {
	ref := post.Discussion
	if !ch.Broadcast || ref == nil || ref.ChannelID != ch.LinkedChatID || ref.ChannelID == ch.ID {
		return nil, nil
	}
	group, err := getChannelByID(ctx, tx, ref.ChannelID)
	if errors.Is(err, domain.ErrChannelInvalid) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	if !group.Megagroup || group.LinkedChatID != ch.ID {
		return nil, nil
	}
	root, err := s.getChannelMessage(ctx, tx, group.ID, ref.MessageID)
	if errors.Is(err, domain.ErrMessageIDInvalid) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	if root.Deleted || root.Forward == nil || root.Forward.ChannelPost != post.ID || root.Forward.From != (domain.Peer{Type: domain.PeerTypeChannel, ID: ch.ID}) {
		return nil, nil
	}
	pts, err := s.reserveChannelPts(ctx, tx, group.ID)
	if err != nil {
		return nil, err
	}
	edited, err := scanChannelMessage(tx.QueryRow(ctx, `UPDATE channel_messages SET
 (body,entities,media,reply_markup,rich_message,edit_date)=(SELECT body,entities,media,reply_markup,rich_message,edit_date FROM channel_messages WHERE channel_id=$1 AND id=$2),
 pts=$5,updated_at=now() WHERE channel_id=$3 AND id=$4 AND NOT deleted RETURNING `+channelMessageColumns, ch.ID, post.ID, group.ID, root.ID, pts))
	if err != nil {
		return nil, err
	}
	if err = replaceChannelMediaIndexTx(ctx, tx, group.ID, edited.ID, edited.Date, edited.Media, edited.Entities); err != nil {
		return nil, err
	}
	event := domain.ChannelUpdateEvent{ChannelID: group.ID, Type: domain.ChannelUpdateEditMessage, Pts: pts, PtsCount: 1, Date: post.EditDate, SenderUserID: actor, Message: edited}
	if err = insertChannelEventTx(ctx, tx, event); err != nil {
		return nil, err
	}
	if _, err = tx.Exec(ctx, "UPDATE channels SET pts=$2,updated_at=now() WHERE id=$1", group.ID, pts); err != nil {
		return nil, err
	}
	group.Pts = pts
	rows, err := tx.Query(ctx, "SELECT user_id FROM channel_members WHERE channel_id=$1 AND status='active' ORDER BY user_id LIMIT $2", group.ID, domain.MaxChannelRealtimeFanout)
	if err != nil {
		return nil, err
	}
	ids, err := pgx.CollectRows(rows, pgx.RowTo[int64])
	if err != nil {
		return nil, err
	}
	return &domain.EditChannelMessageResult{Channel: group, Message: edited, Event: event, Recipients: ids}, nil
}
