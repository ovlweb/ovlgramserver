package postgres

import (
	"bytes"
	"context"
	"errors"

	"github.com/jackc/pgx/v5"

	"telesrv/internal/domain"
)

func (s *StarGiftUpgradeStore) grantRegularStarGift(ctx context.Context, req domain.AdminStarGiftGrant) (domain.AdminStarGiftGrantResult, error) {
	var result domain.AdminStarGiftGrantResult
	if s == nil || s.db == nil || req.SenderID != domain.OfficialSystemUserID ||
		!validLifecyclePeer(req.Recipient) || req.GiftID <= 0 || req.Date <= 0 || req.CommandKey == "" ||
		len(req.CommandKey) > 256 || len([]rune(req.Message)) > 128 ||
		req.ModelAttributeID != 0 || req.PatternAttributeID != 0 || req.BackdropAttributeID != 0 {
		return result, domain.ErrStarGiftInvalid
	}
	fingerprint := adminStarGiftGrantFingerprint(req)
	record := func(ctx context.Context, tx pgx.Tx) error {
		id, err := NewStarGiftStore(tx).Create(ctx, result.Saved)
		if err != nil {
			return err
		}
		result.Saved.ID = id
		_, err = tx.Exec(ctx, `
INSERT INTO star_gift_admin_regular_grants
    (recipient_peer_type,recipient_peer_id,command_key,request_fingerprint,saved_gift_id)
VALUES ($1,$2,$3,$4,$5)`, string(req.Recipient.Type), req.Recipient.ID, req.CommandKey, fingerprint[:], id)
		return err
	}
	if req.Recipient.Type == domain.PeerTypeChannel {
		err := withTx(ctx, s.db, "grant regular star gift to channel", func(tx pgx.Tx) error {
			var found bool
			var err error
			result, found, err = regularGiftGrantReplay(ctx, tx, req, fingerprint)
			if err != nil || found {
				return err
			}
			var available bool
			if err := tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM channels WHERE id=$1 AND NOT deleted AND broadcast)`,
				req.Recipient.ID).Scan(&available); err != nil {
				return err
			}
			if !available {
				return domain.ErrStarGiftRecipientUnavailable
			}
			saved, action, err := regularGiftGrantPayload(ctx, tx, req)
			if err != nil {
				return err
			}
			result.Saved = saved
			if err := record(ctx, tx); err != nil {
				return err
			}
			id := result.Saved.ID
			result.Saved.SavedID, action.SavedID = id, id
			if err := NewChannelStore(tx).appendStarGiftAdminLogTx(ctx, tx, req.Recipient.ID, req.SenderID, id, req.Date,
				domain.ChannelMessageAction{Type: domain.ChannelActionStarGift, StarGift: action}); err != nil {
				return err
			}
			return enqueueChannelStarGiftNotifications(ctx, tx, id, req.Recipient.ID, req.Date, action)
		})
		if isUniqueViolation(err) {
			if replay, found, replayErr := regularGiftGrantReplay(ctx, s.db, req, fingerprint); found || replayErr != nil {
				return replay, replayErr
			}
		}
		return result, err
	}
	if s.messages == nil {
		return result, domain.ErrStarGiftUnavailable
	}
	message := domain.SendPrivateTextRequest{
		SenderUserID: req.SenderID, RecipientUserID: req.Recipient.ID, Date: req.Date,
		RandomID:         lifecycleCommandRandomID("admin-regular-grant", req.Recipient.ID, req.CommandKey),
		RecipientBlocked: req.RecipientBlocked, IdempotencyFingerprint: fingerprint[:],
		Media: &domain.MessageMedia{Kind: domain.MessageMediaKindService, ServiceAction: &domain.MessageServiceAction{
			Kind: domain.MessageServiceActionStarGift, StarGift: &domain.MessageStarGiftAction{Saved: true},
		}},
	}
	hooks := privateSendTxHooks{
		before: func(ctx context.Context, tx pgx.Tx, send *domain.SendPrivateTextRequest) error {
			if err := validateStarGiftPurchaseRecipient(ctx, tx, req.Recipient); err != nil {
				return err
			}
			saved, action, err := regularGiftGrantPayload(ctx, tx, req)
			if err == nil {
				result.Saved = saved
				send.Media.ServiceAction.StarGift = action
			}
			return err
		},
		projectMedia: projectPrivateStarGiftPurchase,
		after: func(ctx context.Context, tx pgx.Tx, sent domain.SendPrivateTextResult) error {
			result.Saved.MsgID = sent.RecipientMessage.ID
			if result.Saved.MsgID <= 0 {
				result.Saved.MsgID = sent.SenderMessage.ID
			}
			return record(ctx, tx)
		},
	}
	sent, err := s.messages.sendPrivateTextWithHooks(ctx, message, hooks)
	if sent.Duplicate || isUniqueViolation(err) {
		if replay, found, replayErr := regularGiftGrantReplay(ctx, s.db, req, fingerprint); found || replayErr != nil {
			replay.Send = sent
			return replay, replayErr
		}
	}
	result.Send = sent
	return result, err
}

func regularGiftGrantReplay(ctx context.Context, db interface {
	QueryRow(context.Context, string, ...any) pgx.Row
}, req domain.AdminStarGiftGrant, fingerprint [32]byte) (domain.AdminStarGiftGrantResult, bool, error) {
	var stored []byte
	var id int64
	err := db.QueryRow(ctx, `
SELECT request_fingerprint,saved_gift_id FROM star_gift_admin_regular_grants
WHERE recipient_peer_type=$1 AND recipient_peer_id=$2 AND command_key=$3`,
		string(req.Recipient.Type), req.Recipient.ID, req.CommandKey).Scan(&stored, &id)
	if errors.Is(err, pgx.ErrNoRows) {
		return domain.AdminStarGiftGrantResult{}, false, nil
	}
	if err != nil {
		return domain.AdminStarGiftGrantResult{}, false, err
	}
	if !bytes.Equal(stored, fingerprint[:]) {
		return domain.AdminStarGiftGrantResult{}, false, domain.ErrStarGiftInvalid
	}
	gift, found, err := savedStarGiftByID(ctx, db, id)
	if err == nil && !found {
		err = domain.ErrStarGiftNotFound
	}
	return domain.AdminStarGiftGrantResult{Saved: gift, Duplicate: true}, true, err
}

func regularGiftGrantPayload(ctx context.Context, tx pgx.Tx, req domain.AdminStarGiftGrant) (domain.SavedStarGift, *domain.MessageStarGiftAction, error) {
	var revisionID int64
	err := tx.QueryRow(ctx, `SELECT active_revision_id FROM star_gift_catalog WHERE gift_id=$1 AND enabled FOR SHARE`,
		req.GiftID).Scan(&revisionID)
	if errors.Is(err, pgx.ErrNoRows) {
		err = domain.ErrStarGiftNotFound
	}
	if err != nil {
		return domain.SavedStarGift{}, nil, err
	}
	gift, found, err := NewStarGiftStore(tx).CatalogRevision(ctx, revisionID)
	if err != nil {
		return domain.SavedStarGift{}, nil, err
	}
	if !found {
		return domain.SavedStarGift{}, nil, domain.ErrStarGiftNotFound
	}
	saved := domain.SavedStarGift{Owner: req.Recipient, FromUserID: req.SenderID, GiftID: gift.ID,
		RevisionID: gift.RevisionID, Date: req.Date, NameHidden: req.HideName, Unsaved: req.RecipientUnsaved,
		Message: req.Message, ConvertStars: gift.ConvertStars}
	action := &domain.MessageStarGiftAction{GiftID: gift.ID, Title: gift.Title, Stars: gift.Stars,
		ConvertStars: saved.ConvertStars, Sticker: &gift.Sticker, Message: req.Message, FromUserID: req.SenderID,
		NameHidden: req.HideName, Saved: true, To: req.Recipient, CanUpgrade: gift.UpgradeStars > 0,
		UpgradePriceStars: gift.UpgradeStars}
	if req.Recipient.Type == domain.PeerTypeChannel {
		action.PeerChannelID = req.Recipient.ID
	} else {
		action.PeerUserID = req.Recipient.ID
	}
	return saved, action, nil
}
