package rpc

import (
	"context"
	"github.com/owpengram/owpengram-td/tg"
	"telesrv/internal/domain"
	"testing"
)

type botPresentationUsers struct {
	UsersService
	calls int
}

func (s *botPresentationUsers) ByIDs(_ context.Context, viewer int64, ids []int64) ([]domain.User, error) {
	s.calls++
	if viewer != 42 || len(ids) != 1 || ids[0] != 7 {
		panic("wrong viewer or duplicate lookup")
	}
	return []domain.User{{ID: 7, Bot: true, Username: "testbot", PhotoID: 10, PhotoDCID: 1}}, nil
}
func TestBotPresentationRefresh(t *testing.T) {
	svc := &botPresentationUsers{}
	r := &Router{deps: Deps{Users: svc}}
	u := &tg.User{ID: 7, Bot: true}
	minUser := &tg.User{ID: 8, Bot: true, Min: true}
	deleted := &tg.User{ID: 9, Bot: true, Deleted: true}
	r.completeBotUsers(context.Background(), 42, []tg.UserClass{u, u, minUser, deleted})
	if svc.calls != 1 || u.Photo == nil || u.Username != "testbot" || minUser.Photo != nil || deleted.Photo != nil {
		t.Fatal("incomplete projection")
	}
	peer := domain.Peer{ID: 7, Type: domain.PeerTypeUser}
	list := []domain.Username{{Username: "testbot", Editable: true, Active: true}}
	u.Username = ""
	applyUsernamesFromRegistry([]tg.UserClass{u}, nil, map[domain.Peer][]domain.Username{peer: list})
	if u.Username != "testbot" || len(u.Usernames) > 0 {
		t.Fatal("missing scalar")
	}
	list = append(list, domain.Username{Username: "secondbot", Active: true, CollectibleID: 9})
	applyUsernamesFromRegistry([]tg.UserClass{u}, nil, map[domain.Peer][]domain.Username{peer: list})
	if u.Username != "" || len(u.Usernames) != 2 || u.Photo == nil {
		t.Fatal("invalid collectible projection")
	}
}
