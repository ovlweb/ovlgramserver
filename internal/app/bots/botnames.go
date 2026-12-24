package bots

import (
	"context"
	"fmt"
	"strconv"
	"strings"
	"telesrv/internal/domain"
)

func (s *Service) canNameBot(ctx context.Context, owner, id int64) bool {
	if owner <= 0 || id <= 0 || domain.IsSystemUserID(id) || s.usernameRegistry == nil {
		return false
	}
	ok, e := s.OwnsBot(ctx, owner, id)
	return ok && e == nil
}
func (s *Service) BotNames(ctx context.Context, owner, id int64) []string {
	if !s.canNameBot(ctx, owner, id) {
		return nil
	}
	rows, e := s.usernameRegistry.PeerUsernames(ctx, domain.Peer{Type: domain.PeerTypeUser, ID: id})
	if e != nil {
		return nil
	}
	var names []string
	for _, row := range domain.SortUsernames(rows) {
		if row.Active {
			names = append(names, row.Username)
		}
	}
	return names
}
func (s *Service) OrderBotNames(ctx context.Context, owner, id int64, names []string) bool {
	if !s.canNameBot(ctx, owner, id) || len(names) < 2 {
		return false
	}
	svc, ok := s.usernameRegistry.(interface {
		ReorderUsernames(context.Context, domain.Peer, []string) (bool, error)
	})
	if !ok {
		return false
	}
	_, err := svc.ReorderUsernames(ctx, domain.Peer{Type: domain.PeerTypeUser, ID: id}, names)
	if err == nil {
		s.invalidateUserCache(ctx, id)
		s.notifyBotProfile(ctx, id)
	}
	return err == nil
}
func (s *Service) BuyBotName(ctx context.Context, owner, id int64, name string) string {
	if !s.canNameBot(ctx, owner, id) || !s.usernameSalesOpen() {
		return "Bot username sales are unavailable."
	}
	offer, e := s.checkNameFor(ctx, id, strings.TrimPrefix(strings.TrimSpace(name), "@"), true)
	if e != nil || offer.verdict != usernameAvailable || offer.source == usernameSourceOwn {
		return "Choose a different available username."
	}
	if e = s.sendNameInvoice(ctx, owner, offer, id); e != nil {
		return "Could not send the invoice. Open PremiumBot and try again."
	}
	return fmt.Sprintf("Open PremiumBot to confirm @%s for %d Stars.", offer.name, offer.price)
}
func botNameTarget(payload string) (int64, string, bool) {
	if !strings.HasPrefix(payload, "botname_") {
		return 0, "", false
	}
	id, name, _ := strings.Cut(strings.TrimPrefix(payload, "botname_"), "_")
	n, e := strconv.ParseInt(id, 10, 64)
	return n, name, e == nil && n > 0 && domain.ValidCollectibleUsername(name)
}
