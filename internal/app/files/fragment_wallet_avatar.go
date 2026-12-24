package files

import (
	"context"
	_ "embed"
	"time"

	"telesrv/internal/domain"
)

//go:embed seedassets/fragment_wallet_avatar.png
var fragmentWalletAvatar []byte

func (s *Service) EnsureFragmentWalletAvatar(ctx context.Context) (int64, error) {
	const id = domain.FragmentWalletBotUserID
	current, found, err := s.CurrentProfilePhoto(ctx, domain.PeerTypeUser, id)
	if err != nil || found {
		return current.ID, err
	}
	photo, err := s.CreateAvatarFromBytes(ctx, fragmentWalletAvatar, id)
	if err != nil {
		return 0, err
	}
	_, _, err = s.SetCurrentProfilePhoto(ctx, domain.PeerTypeUser, id, photo.ID, int(time.Now().Unix()))
	return photo.ID, err
}
