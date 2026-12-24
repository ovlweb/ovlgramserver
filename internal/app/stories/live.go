package stories

import (
	"context"

	"telesrv/internal/domain"
)

func (s *Service) LiveStoryVisible(ctx context.Context, viewerUserID int64, owner domain.Peer, id, now int) (bool, error) {
	store, ok := s.stories.(interface {
		LiveStoryVisible(context.Context, int64, domain.Peer, int, int) (bool, error)
	})
	if !ok {
		return false, nil
	}
	return store.LiveStoryVisible(ctx, viewerUserID, owner, id, now)
}

func (s *Service) GetLiveStoryForCall(ctx context.Context, owner domain.Peer, id int) (domain.Story, error) {
	store, ok := s.stories.(interface {
		GetLiveStoryForCall(context.Context, domain.Peer, int) (domain.Story, error)
	})
	if !ok {
		return domain.Story{}, domain.ErrStoryNotFound
	}
	return store.GetLiveStoryForCall(ctx, owner, id)
}

func (s *Service) SaveLiveStoryReplay(ctx context.Context, call domain.GroupCall, doc domain.Document, now int) (domain.Story, error) {
	store, ok := s.stories.(interface {
		SaveLiveStoryReplay(context.Context, domain.GroupCall, domain.Document, int) (domain.Story, error)
	})
	if !ok {
		return domain.Story{}, domain.ErrStoryNotFound
	}
	return store.SaveLiveStoryReplay(ctx, call, doc, now)
}
