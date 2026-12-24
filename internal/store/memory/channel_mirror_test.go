package memory

import (
	"context"
	"telesrv/internal/domain"
	"testing"
)

func TestMirrorEditPreservesDiscussionRoot(t *testing.T) {
	ctx := context.Background()
	s := NewChannelStore()
	ch, err := s.CreateChannel(ctx, domain.CreateChannelRequest{CreatorUserID: 1, Title: "post", Broadcast: true, Date: 10})
	if err != nil {
		t.Fatal(err)
	}
	group, err := s.CreateChannel(ctx, domain.CreateChannelRequest{CreatorUserID: 1, Title: "comments", Megagroup: true, Date: 11})
	if err != nil {
		t.Fatal(err)
	}
	if _, err = s.SetDiscussionGroup(ctx, 1, ch.Channel.ID, group.Channel.ID); err != nil {
		t.Fatal(err)
	}
	sent, err := s.SendChannelMessage(ctx, domain.SendChannelMessageRequest{UserID: 1, ChannelID: ch.Channel.ID, RandomID: 5, Message: "before", Date: 12})
	if err != nil || sent.Discussion == nil {
		t.Fatal(err)
	}
	result, err := s.EditChannelMessage(ctx, domain.EditChannelMessageRequest{UserID: 1, ChannelID: ch.Channel.ID, ID: sent.Message.ID, Message: "after", EditDate: 14})
	if err != nil || result.Discussion == nil {
		t.Fatal(err)
	}
	root := result.Discussion.Message
	if root.Body != "after" || root.ID != sent.Discussion.Message.ID || root.Pts <= sent.Discussion.Message.Pts || root.Forward.ChannelPost != sent.Message.ID {
		t.Fatal("incorrect root")
	}
	if _, err = s.SetDiscussionGroup(ctx, 1, ch.Channel.ID, 0); err != nil {
		t.Fatal(err)
	}
	result, err = s.EditChannelMessage(ctx, domain.EditChannelMessageRequest{UserID: 1, ChannelID: ch.Channel.ID, ID: sent.Message.ID, Message: "unlinked", EditDate: 15})
	if err != nil || result.Discussion != nil {
		t.Fatal("unlinked discussion modified", err)
	}
}
