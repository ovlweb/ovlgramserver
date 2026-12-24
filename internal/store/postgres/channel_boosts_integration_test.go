package postgres

import (
	"context"
	"math"
	"testing"
	"time"

	"telesrv/internal/domain"
)

func TestPremiumBoostSlotsPostgres(t *testing.T) {
	pool := testPool(t)
	ctx := context.Background()
	users := NewUserStore(pool)
	user, err := users.Create(ctx, domain.User{
		Phone: "+1889" + randomSuffix(t) + "01", AccessHash: 452, FirstName: "Boost owner",
	})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _, _ = pool.Exec(ctx, "DELETE FROM users WHERE id = $1", user.ID) })
	channels := NewChannelStore(pool)
	now := int(time.Now().Unix())
	created, err := channels.CreateChannel(ctx, domain.CreateChannelRequest{
		CreatorUserID: user.ID, Title: "Boost test", Megagroup: true, Date: now,
	})
	if err != nil {
		t.Fatal(err)
	}
	channelID := created.Channel.ID
	t.Cleanup(func() { _, _ = pool.Exec(ctx, "DELETE FROM channels WHERE id = $1", channelID) })

	// Premium accounts can expire after the latest date representable by TL and PostgreSQL.
	premiumUntil := int(time.Now().AddDate(50, 0, 0).Unix())
	if _, err := channels.ApplyPremiumBoost(ctx, user.ID, channelID, []int{1}, now, premiumUntil); err != nil {
		t.Fatal(err)
	}
	result, err := channels.ApplyPremiumBoost(ctx, user.ID, channelID, []int{1, 2, 3, 4, 5}, now, premiumUntil)
	if err != nil {
		t.Fatal(err)
	}
	if len(result.Slots) != 5 {
		t.Fatalf("got %d slots, want five", len(result.Slots))
	}
	for i, slot := range result.Slots {
		if slot.Slot != i+1 || slot.Peer.ID != channelID || slot.Expires != math.MaxInt32 {
			t.Fatalf("unexpected slot %d: %+v", i+1, slot)
		}
	}
	status, err := channels.GetPremiumBoostStatus(ctx, user.ID, channelID, now)
	if err != nil || status.Boosts != 5 || status.Level != 100 {
		t.Fatalf("boost status = %+v, err = %v", status, err)
	}
}
