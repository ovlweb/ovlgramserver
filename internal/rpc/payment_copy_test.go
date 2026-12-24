package rpc

import (
	"github.com/owpengram/owpengram-td/tg"
	"telesrv/internal/domain"
	"testing"
)

func TestPaymentReceiptPerspective(t *testing.T) {
	payer := domain.Peer{Type: domain.PeerTypeUser, ID: 3456}
	bot := domain.Peer{Type: domain.PeerTypeUser, ID: domain.FragmentWalletBotUserID}
	msg := domain.Message{ID: 23, OwnerUserID: payer.ID, From: payer, Peer: bot, Out: true, Media: &domain.MessageMedia{Kind: domain.MessageMediaKindService, ServiceAction: &domain.MessageServiceAction{Kind: domain.MessageServiceActionPayment, Payment: &domain.MessagePaymentAction{Payload: domain.WalletPack, Currency: "XTR", TotalAmount: 20, ChargeID: "sample"}}}}
	if p, ok := tgMessage(msg).(*tg.MessageService).Action.(*tg.MessageActionPaymentSent); !ok || p.TotalAmount != 20 || p.Currency != "XTR" {
		t.Fatal("incorrect outgoing receipt")
	}
	msg.OwnerUserID = bot.ID
	msg.Peer = payer
	msg.Out = false
	if p, ok := tgMessage(msg).(*tg.MessageService).Action.(*tg.MessageActionPaymentSentMe); !ok || string(p.Payload) != domain.WalletPack || p.Charge.ID != "sample" {
		t.Fatal("incorrect bot receipt")
	}
}

func TestListingCurrencyAfterReload(t *testing.T) {
	g := domain.UniqueStarGift{ResellAmount: &domain.StarGiftAmount{Currency: domain.StarGiftCurrencyTON, Amount: 1500000000}}
	got := tgUniqueStarGift(g)
	if !got.ResaleTonOnly || len(got.ResellAmount) != 2 || got.ResellAmount[0].(*tg.StarsAmount).Amount != 3 || got.ResellAmount[1].(*tg.StarsTonAmount).Amount != 1500000000 {
		t.Fatal("missing native GRAM price")
	}
	g.ResellAmount.Currency = domain.StarGiftCurrencyStars
	if tgUniqueStarGift(g).ResaleTonOnly {
		t.Fatal("stale currency")
	}
}
