package auth

import (
	"context"
	"telesrv/internal/domain"
	"telesrv/internal/store/memory"
	"testing"
)

type aliasUsers struct {
	*memory.UserStore
	owner domain.User
}

func (u *aliasUsers) LoginAlias(ctx context.Context, n string) (domain.User, bool, error) {
	return u.owner, n == "88812345678", nil
}
func TestAliasLoginAndResend(t *testing.T) {
	ctx := context.Background()
	users := &aliasUsers{UserStore: memory.NewUserStore()}
	u, e := users.Create(ctx, domain.User{Phone: "15550123456", FirstName: "Demo", AccessHash: 341})
	if e != nil {
		t.Fatal(e)
	}
	users.owner = u
	codes := memory.NewCodeStore()
	msgs := memory.NewMessageStore(memory.NewDialogStore())
	s := NewService(users, memory.NewAuthorizationStore(), codes, nil, nil, "12345", WithLoginCodeDelivery(memory.NewLoginCodeDeliveryStore(msgs, memory.NewUpdateEventStore())))
	alias := "+88812345678"
	hash, e := s.SendCode(ctx, alias)
	if e != nil {
		t.Fatal(e)
	}
	hash, e = s.ResendCode(ctx, alias, hash)
	if e != nil {
		t.Fatal(e)
	}
	rec, ok, e := codes.Get(ctx, hash)
	if !ok || e != nil || len(rec.Code) != 6 || rec.IssuedUserID != u.ID {
		t.Fatal("wrong challenge", e)
	}
	logged, _, signup, e := s.SignIn(ctx, domain.Authorization{}, alias, hash, rec.Code)
	if e != nil || signup || logged.ID != u.ID {
		t.Fatal("wrong account", e)
	}
	if match, ok, e := s.currentPhoneOwner(ctx, u.Phone); !ok || e != nil || match.ID != u.ID {
		t.Fatal("original login lost")
	}
}
