package bots

import (
	"context"
	"crypto/sha256"
	"encoding/binary"
	"fmt"
	"telesrv/internal/domain"
	"telesrv/internal/testwallet"
)

func (s *Service) WalletInvoice(ctx context.Context, user, price int64, request string) error {
	if s.fragmentWallet == nil || s.invoicePayments() == nil || price <= 0 || s.fragmentWallet.Funding().StarsPrice != price {
		return testwallet.ErrFundingPrice
	}
	if len(request) != 36 || s.serviceBotRecipientBlocked(ctx, domain.FragmentWalletBotUserID, user) {
		return testwallet.ErrTransfer
	}
	w, e := s.fragmentWallet.Balance(ctx, user)
	if e != nil || !w.Activated {
		return testwallet.ErrAccount
	}
	now := int(s.now().Unix())
	inv := domain.BotInvoice{BotUserID: domain.FragmentWalletBotUserID, ChatID: user, Title: "10 Test GRAM", Description: "Add 10 local GRAM to your server wallet. No blockchain transaction.", Amount: price, Currency: domain.PremiumCurrencyStars, Payload: domain.WalletPack, Date: now}
	media := &domain.MessageMedia{Kind: domain.MessageMediaKindInvoice, ProductInvoice: &domain.Invoice{Title: inv.Title, Description: inv.Description, AmountStars: price, StartParam: inv.Payload}}
	markup := premiumKeyboard([]domain.MarkupButton{{Type: domain.MarkupButtonBuy, Text: fmt.Sprintf("Pay %d ⭐", price), Style: domain.MarkupButtonStyleSuccess}})
	digest := sha256.Sum256([]byte(fmt.Sprintf("pack-%d-%s", user, request)))
	_, e = s.invoicePayments().CreateBotInvoiceMessage(ctx, inv, domain.SendPrivateTextRequest{SenderUserID: inv.BotUserID, RecipientUserID: user, RandomID: int64(binary.BigEndian.Uint64(digest[:8])), Media: media, ReplyMarkup: markup, Date: now})
	return e
}

func (s *Service) gramReceipt(ctx context.Context, id int64, txID string, date int) {
	if s.fragmentWallet == nil {
		return
	}
	digest := sha256.Sum256([]byte(fmt.Sprintf("gram-receipt-%d-%s", id, txID)))
	m := &domain.MessageMedia{Kind: domain.MessageMediaKindService, ServiceAction: &domain.MessageServiceAction{Kind: domain.MessageServiceActionGram, GramAmount: domain.WalletPackAmount, GramAddress: testwallet.CreditIssuer, GramTransaction: txID}}
	_, err := s.messages.SendPrivateText(ctx, domain.SendPrivateTextRequest{SenderUserID: domain.FragmentWalletBotUserID, RecipientUserID: id, RandomID: int64(binary.BigEndian.Uint64(digest[:8])), Media: m, Date: date, RecipientBlocked: s.serviceBotRecipientBlocked(ctx, domain.FragmentWalletBotUserID, id)})
	if err != nil {
		s.sendServiceBotReply(ctx, domain.FragmentWalletBotUserID, id, botReply{Text: "10 Test GRAM credited to your wallet."})
	}
}
