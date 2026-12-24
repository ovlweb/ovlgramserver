package rpc

import (
	"context"
	"testing"

	"github.com/owpengram/owpengram-td/bin"
	"github.com/owpengram/owpengram-td/clock"
	"github.com/owpengram/owpengram-td/tg"
	"github.com/owpengram/owpengram-td/tlprofile"
	"go.uber.org/zap/zaptest"

	"telesrv/internal/domain"
)

type resaleRPCService struct {
	GiftsService
	preview domain.StarGiftUpgradePreview
}

func (s *resaleRPCService) ListResale(context.Context, domain.StarGiftResaleFilter) (domain.StarGiftResalePage, error) {
	return domain.StarGiftResalePage{}, nil
}

func (s *resaleRPCService) CollectiblePreview(context.Context, int64) (domain.StarGiftUpgradePreview, bool, error) {
	return s.preview, true, nil
}

// attributes and attributes_hash share flags.1 in payments.resaleStarGifts:
// a client whose attributes_hash is current must get neither (a hash alone
// failed to encode and every Android resale page answered INTERNAL), a stale
// one must get both.
func TestGetResaleStarGiftsAttributesHashSharesFlag(t *testing.T) {
	gifts := &resaleRPCService{preview: domain.StarGiftUpgradePreview{
		GiftID:   77,
		Revision: 7,
		Backdrops: []domain.StarGiftCollectibleAttribute{{
			Kind: domain.StarGiftCollectibleBackdrop, Name: "Night", BackdropID: 3, RarityPermille: 20,
		}},
	}}
	r := New(Config{DC: 2}, Deps{Gifts: gifts}, zaptest.NewLogger(t), clock.System)

	for _, tc := range []struct {
		name      string
		hash      int64
		wantAttrs bool
	}{
		{name: "current hash", hash: 7, wantAttrs: false},
		{name: "stale hash", hash: 0, wantAttrs: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			req := &tg.PaymentsGetResaleStarGiftsRequest{GiftID: 77, Limit: 10}
			req.SetAttributesHash(tc.hash)
			out, err := r.onPaymentsGetResaleStarGifts(context.Background(), req)
			if err != nil {
				t.Fatalf("getResaleStarGifts: %v", err)
			}
			attrs, hasAttrs := out.GetAttributes()
			hash, hasHash := out.GetAttributesHash()
			if hasAttrs != tc.wantAttrs || hasHash != tc.wantAttrs {
				t.Fatalf("attributes set=%v hash set=%v, want both %v", hasAttrs, hasHash, tc.wantAttrs)
			}
			if tc.wantAttrs && (hash != 7 || len(attrs) != 1) {
				t.Fatalf("hash=%d attrs=%d, want 7 and 1", hash, len(attrs))
			}
			for _, profile := range []tlprofile.Profile{tlprofile.Profile232, tlprofile.Profile233, tlprofile.Profile237} {
				var wire bin.Buffer
				if err := tlprofile.EncodeObject(profile, out, &wire); err != nil {
					t.Fatalf("encode at layer %d: %v", profile, err)
				}
			}
		})
	}
}

type nativeListing struct {
	*resaleRPCService
	gift domain.UniqueStarGift
}

func (s *nativeListing) UniqueBySlug(ctx context.Context, slug string) (domain.UniqueStarGift, bool, error) {
	return s.gift, slug == s.gift.Slug, nil
}
func (s *nativeListing) SetListing(ctx context.Context, req domain.StarGiftListingRequest) (domain.UniqueStarGift, error) {
	s.gift.ResellAmount = req.Amount
	return s.gift, nil
}
func TestNativeResellGRAM(t *testing.T) {
	svc := &nativeListing{resaleRPCService: &resaleRPCService{}, gift: domain.UniqueStarGift{ID: 9, GiftID: 77, Slug: "night-1", Owner: domain.Peer{Type: domain.PeerTypeUser, ID: 123}}}
	r := New(Config{DC: 2}, Deps{Gifts: svc}, zaptest.NewLogger(t), clock.System)
	req := &tg.PaymentsUpdateStarGiftPriceRequest{Stargift: &tg.InputSavedStarGiftSlug{Slug: "night-1"}, ResellAmount: &tg.StarsTonAmount{Amount: 1250000000}}
	if _, err := r.onPaymentsUpdateStarGiftPrice(WithUserID(context.Background(), 124), req); err == nil {
		t.Fatal("non-owner changed price")
	}
	ctx := WithUserID(context.Background(), 123)
	if _, err := r.onPaymentsUpdateStarGiftPrice(ctx, req); err != nil {
		t.Fatal(err)
	}
	gift := tgUniqueStarGift(svc.gift)
	if !gift.ResaleTonOnly || len(gift.ResellAmount) != 2 || gift.ResellAmount[0].(*tg.StarsAmount).Amount <= 0 || gift.ResellAmount[1].(*tg.StarsTonAmount).Amount != 1250000000 {
		t.Fatal("incorrect native amounts")
	}
	req.ResellAmount = &tg.StarsAmount{}
	if _, err := r.onPaymentsUpdateStarGiftPrice(ctx, req); err != nil || svc.gift.ResellAmount != nil {
		t.Fatal("remove listing", err)
	}
}
