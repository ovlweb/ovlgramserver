package rpc

import (
	"context"
	"go.uber.org/zap"
	"math"

	"github.com/owpengram/owpengram-td/tg"

	"telesrv/internal/domain"
	"telesrv/internal/testwallet"
)

type localCardStore interface {
	NativeCard(context.Context, int64) (*testwallet.NativeCard, []testwallet.NativeGift, error)
	SaveNativeCard(context.Context, int64, testwallet.NativeCard) error
}

func (r *Router) applyLocalMoneyCard(ctx context.Context, viewer, owner int64, full *tg.UserFull) {
	if viewer <= 0 || full.Blocked {
		return
	}
	card, err := r.moneyCard(ctx, owner)
	if err == nil && card != nil {
		full.SetWalletCard(*card)
		// iOS explicitly refreshes its own full profile when opening Money.
		// Reconcile this session only, even when its local wallet cache was empty
		// at login. Never propagate a viewed peer's wallet to the viewer.
		if viewer == owner && ClientTypeFrom(ctx) == ClientTypeIOS && r.deps.Sessions != nil {
			if _, ok := SessionIDFrom(ctx); !ok {
				return
			}
			state, err := r.localMoneyState(ctx)
			if active, ok := state.(*tg.WalletState); err == nil && ok && active.Address == card.Address {
				r.pushCurrentSessionMessage(ctx, "sync iOS Money on own card refresh", &tg.Updates{Updates: []tg.UpdateClass{&tg.UpdateWalletState{State: active}}, Date: int(r.clock.Now().Unix())})
				r.log.Info("Money self card refresh", zap.Int("stickers", len(card.Stickers)))
			}
		}
	}
}

func (r *Router) moneyCard(ctx context.Context, userID int64) (*tg.WalletCard, error) {
	source, ok := r.deps.TestWallet.(localCardStore)
	if !ok {
		return nil, nil
	}
	wallet, err := r.testMoneyWalletFor(ctx, userID)
	if err != nil || wallet.Address == "" {
		return nil, err
	}
	state, gifts, err := source.NativeCard(ctx, userID)
	if err != nil {
		return nil, internalErr()
	}
	if state == nil {
		state = &testwallet.NativeCard{}
		for _, gift := range gifts {
			if gift.OnCard {
				state.Stickers = []testwallet.NativeSticker{{GiftID: gift.ID, X: 78, Y: 55, W: 24, H: 32}}
				break
			}
		}
	}
	out := &tg.WalletCard{Address: testwallet.NativeAddress(wallet.Address), Balance: wallet.Balance}
	stickers := make([]tg.WalletCardSticker, 0, len(state.Stickers))
	lookup := func(id int64) (tg.WalletNftItem, bool) {
		if id == 0 || r.deps.Gifts == nil {
			return tg.WalletNftItem{}, false
		}
		for _, entry := range gifts {
			if entry.ID != id {
				continue
			}
			gift, found, err := r.deps.Gifts.UniqueByID(ctx, entry.ID)
			if err != nil || !found || gift.Burned || gift.Owner.Type != domain.PeerTypeUser || gift.Owner.ID != userID {
				break
			}
			return moneyGiftItem(gift, wallet.Address), true
		}
		return tg.WalletNftItem{}, false
	}
	for _, sticker := range state.Stickers {
		item, ok := lookup(sticker.GiftID)
		if !ok {
			continue
		}
		area := tg.MediaAreaCoordinates{X: sticker.X, Y: sticker.Y, W: sticker.W, H: sticker.H, Rotation: sticker.Rotation}
		if sticker.Radius > 0 {
			area.SetRadius(sticker.Radius)
		}
		stickers = append(stickers, tg.WalletCardSticker{Coordinates: area, Nft: item})
		if sticker.GiftID == state.Background {
			out.SetBgNftItem(item)
		}
	}
	out.SetStickers(stickers)
	return out, nil
}

func (r *Router) onWalletSetCardStickers(ctx context.Context, req *tg.WalletSetCardStickersRequest) (any, error) {
	source, ok := r.deps.TestWallet.(localCardStore)
	if !ok {
		return nil, notImplementedErr()
	}
	wallet, err := r.localMoneyWallet(ctx)
	if err != nil {
		return nil, err
	}
	if wallet.Address == "" {
		return nil, authKeyUnregisteredErr()
	}
	userID, _, err := r.currentUserID(ctx)
	if err != nil {
		return nil, internalErr()
	}
	// Android and iOS submit up to ten stickers with one background source.
	if len(req.Stickers) > 10 {
		return nil, limitInvalidErr()
	}
	_, gifts, err := source.NativeCard(ctx, userID)
	if err != nil {
		return nil, internalErr()
	}
	valid := make(map[string]int64, len(gifts))
	for _, gift := range gifts {
		valid[testwallet.NativeGiftAddress(gift.ID)] = gift.ID
	}
	state := testwallet.NativeCard{}
	seen := make(map[int64]bool, len(req.Stickers))
	for _, sticker := range req.Stickers {
		id := valid[sticker.NftAddress]
		c := sticker.Coordinates
		if id == 0 || seen[id] || !validMoneyCardArea(c) {
			return nil, inputRequestInvalidErr()
		}
		seen[id] = true
		state.Stickers = append(state.Stickers, testwallet.NativeSticker{GiftID: id, X: c.X, Y: c.Y, W: c.W, H: c.H, Rotation: c.Rotation, Radius: c.Radius})
	}
	if background, ok := req.GetBgNftAddress(); ok && background != "" {
		state.Background = valid[background]
		if !seen[state.Background] {
			return nil, inputRequestInvalidErr()
		}
	}
	if err := source.SaveNativeCard(ctx, userID, state); err != nil {
		return nil, internalErr()
	}
	r.invalidateRPCProjectionForUser(userID)
	return r.moneyCard(ctx, userID)
}

func validMoneyCardArea(c tg.MediaAreaCoordinates) bool {
	for _, v := range []float64{c.X, c.Y, c.W, c.H, c.Rotation, c.Radius} {
		if math.IsNaN(v) || math.IsInf(v, 0) {
			return false
		}
	}
	return c.X >= -100 && c.X <= 200 && c.Y >= -100 && c.Y <= 200 &&
		c.W > 0 && c.W <= 200 && c.H > 0 && c.H <= 200 && math.Abs(c.Rotation) <= 360 && c.Radius >= 0 && c.Radius <= 100
}
