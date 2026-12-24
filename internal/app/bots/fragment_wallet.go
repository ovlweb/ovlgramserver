package bots

import (
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"telesrv/internal/clienttext"
	"time"

	"telesrv/internal/domain"
	"telesrv/internal/testwallet"
)

func (s *Service) respondAsFragmentWallet(userID int64, msg domain.Message, sessions ...domain.ClientSessionMetadata) {
	ctx, cancel := context.WithTimeout(clienttext.With(context.Background(), sessions...), 30*time.Second)
	defer cancel()
	args := strings.Fields(msg.Body)
	if len(args) > 0 && s.fragmentWallet != nil {
		command, _, _ := strings.Cut(strings.ToLower(args[0]), "@")
		if command == "/start" {
			w, granted, err := s.fragmentWallet.Activate(ctx, userID)
			if err != nil {
				s.sendServiceBotReply(ctx, domain.FragmentWalletBotUserID, userID, botReply{Text: "Money could not be activated. Please try /start again."})
				return
			}
			text := "Your Money wallet is active."
			if granted {
				text = "Welcome to Money! You received 10 Test GRAM."
				s.gramReceipt(ctx, userID, fmt.Sprintf("credit:welcome-%d", userID), int(s.now().Unix()))
			}
			text += "\nBalance: " + testwallet.FormatAmount(w.Balance) + " Test GRAM\n" + testwallet.FriendlyTestAddress(w.Address) + "\n\nServer only. Use Wallet or /send @username 1 to send. Open Collection to move gifts to Money. Tap Set up local signing below the wallet card to protect transfers. Never share a phrase in chat."
			s.sendServiceBotReply(ctx, domain.FragmentWalletBotUserID, userID, botReply{Text: text})
			if len(args) != 2 || args[1] != "addfunds" {
				return
			}
		}
		switch {
		case command == "/buy", command == "/start" && len(args) == 2 && args[1] == "addfunds":
			s.sendServiceBotReply(ctx, domain.FragmentWalletBotUserID, userID, s.fragmentWalletFundingReply())
			return
		case command == "/deposit":
			s.sendServiceBotReply(ctx, domain.FragmentWalletBotUserID, userID, botReply{Text: s.fragmentWalletDeposit(ctx, userID, args[1:])})
			return
		}
	}
	reply := s.fragmentWalletReply(ctx, userID, msg)
	s.sendServiceBotReply(ctx, domain.FragmentWalletBotUserID, userID, botReply{Text: reply})
}

func (s *Service) fragmentWalletReply(ctx context.Context, userID int64, msg domain.Message) string {
	help := "Tap Wallet to open OWallet. Use /buy to add Test GRAM, or use /balance, /activity, /collection or /send <@username, alias, or address> <amount> in this chat."
	if s.fragmentWallet == nil {
		return "The test wallet is unavailable."
	}
	args := strings.Fields(msg.Body)
	if len(args) == 0 {
		return help
	}
	command, _, _ := strings.Cut(args[0], "@")
	switch strings.ToLower(command) {
	case "/start", "/help":
		return help
	case "/balance", "/wallet":
		wallet, err := s.fragmentWallet.Get(ctx, userID)
		if err != nil {
			return "The test wallet is unavailable."
		}
		balance := fmt.Sprintf("Balance: %s Test TON\nWallet address: %s", testwallet.FormatAmount(wallet.Balance), wallet.FriendlyAddress)
		if wallet.Alias != "" {
			balance += "\nWallet alias: " + wallet.Alias
		}
		return balance
	case "/activity", "/collection":
		wallet, err := s.fragmentWallet.Get(ctx, userID)
		if err != nil {
			return "The test wallet is unavailable."
		}
		var entries []string
		if command == "/activity" {
			for _, transfer := range wallet.Activity[:min(10, len(wallet.Activity))] {
				verb := "Sent"
				if transfer.Incoming {
					verb = "Received"
				}
				entries = append(entries, fmt.Sprintf("%s %s Test TON · %s", verb, testwallet.FormatAmount(transfer.Amount), transfer.Peer))
			}
			if len(entries) == 0 {
				return "No transfers yet."
			}
		} else {
			for _, asset := range wallet.Assets {
				entries = append(entries, asset.Label)
			}
			for _, gift := range wallet.Gifts {
				if gift.InWallet {
					entries = append(entries, gift.Title)
				}
			}
			if len(entries) == 0 {
				return "Your wallet collection is empty."
			}
		}
		return strings.Join(entries[:min(10, len(entries))], "\n")
	case "/send":
		if len(args) != 3 {
			return "Use /send <@username, wallet alias, or address> <amount>."
		}
		amount, err := testwallet.ParseAmount(args[2])
		if err != nil {
			return "Enter a positive Test TON amount with up to nine decimal places."
		}
		if _, err := s.fragmentWallet.Balance(ctx, userID); err != nil {
			return "The test wallet is unavailable."
		}
		// Re-delivery of the same bot inbox message uses the same transfer ID.
		hash := sha256.Sum256([]byte(fmt.Sprintf("wallet-chat:%d:%d", userID, msg.ID)))
		requestID := fmt.Sprintf("%x-%x-%x-%x-%x", hash[0:4], hash[4:6], hash[6:8], hash[8:10], hash[10:16])
		if err := s.fragmentWallet.Transfer(ctx, userID, args[1], amount, requestID); err != nil {
			if errors.Is(err, testwallet.ErrPhrase) || errors.Is(err, testwallet.ErrFunds) || errors.Is(err, testwallet.ErrRecipient) || errors.Is(err, testwallet.ErrTransfer) || errors.Is(err, testwallet.ErrAccount) {
				return err.Error()
			}
			return "The test transfer is temporarily unavailable."
		}
		return fmt.Sprintf("Sent %s Test TON to %s.", testwallet.FormatAmount(amount), args[1])
	default:
		return help
	}
}

func (s *Service) fragmentWalletFundingReply() botReply {
	funding := s.fragmentWallet.Funding()
	if funding.StarsPrice <= 0 && !funding.Crypto {
		return botReply{Text: "Wallet funding is unavailable."}
	}
	reply := botReply{Text: "Add Test GRAM to your OwpenGram wallet."}
	if funding.StarsPrice > 0 {
		reply.ReplyMarkup = &domain.MessageReplyMarkup{
			Type: domain.MessageReplyMarkupInline,
			Inline: [][]domain.MarkupButton{{{
				Type: domain.MarkupButtonCallback,
				Text: fmt.Sprintf("Buy 10 Test GRAM for %d Stars", funding.StarsPrice),
				Data: []byte(fmt.Sprintf("wallet:stars:%d", funding.StarsPrice)),
			}}},
		}
	}
	if funding.Crypto {
		reply.Text += "\nUse /deposit to fund with USDC. 0.10 USDC credits 10 Test GRAM."
	}
	return reply
}

func (s *Service) fragmentWalletDeposit(ctx context.Context, userID int64, args []string) string {
	switch len(args) {
	case 0:
		info, err := s.fragmentWallet.CryptoDeposit(ctx, userID)
		if err != nil {
			return walletFundingMessage(err)
		}
		return fmt.Sprintf("Send at least 0.10 USDC on %s to:\n%s\n\nUSDC contract: %s\n\nThen send /deposit <transaction hash> here to verify the payment. 0.10 USDC credits 10 Test GRAM.",
			info.Network, info.Address, info.Token)
	case 1:
		if err := s.fragmentWallet.RedeemCrypto(ctx, userID, args[0]); err != nil {
			return walletFundingMessage(err)
		}
		return "USDC deposit verified and credited. Use /balance or open Money to view it."
	default:
		return "Use /deposit to get your address or /deposit <transaction hash> to verify a payment."
	}
}

func (s *Service) onFragmentWalletCallback(ctx context.Context, query domain.BotCallbackQuery) (domain.BotCallbackAnswer, bool, error) {
	raw, ok := strings.CutPrefix(string(query.Data), "wallet:stars:")
	if !ok || query.Peer != (domain.Peer{Type: domain.PeerTypeUser, ID: query.UserID}) || query.MessageID <= 0 || s.fragmentWallet == nil {
		return domain.BotCallbackAnswer{}, true, nil
	}
	price, err := strconv.ParseInt(raw, 10, 64)
	if err != nil || price <= 0 {
		return domain.BotCallbackAnswer{}, true, nil
	}
	hash := sha256.Sum256([]byte(fmt.Sprintf("wallet-buy:%d:%d", query.UserID, query.MessageID)))
	id := fmt.Sprintf("%x-%x-%x-%x-%x", hash[0:4], hash[4:6], hash[6:8], hash[8:10], hash[10:16])
	if err := s.WalletInvoice(ctx, query.UserID, price, id); err != nil {
		return domain.BotCallbackAnswer{Message: walletFundingMessage(err), Alert: true}, true, nil
	}
	return domain.BotCallbackAnswer{Message: "Invoice sent. Check the price and confirm with Stars in chat.", Alert: true}, true, nil
}

func walletFundingMessage(err error) string {
	if message := testwallet.FundingError(err); message != "" {
		return message
	}
	return "Wallet funding is temporarily unavailable."
}
