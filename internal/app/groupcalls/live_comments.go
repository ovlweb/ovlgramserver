package groupcalls

import (
	"context"

	"telesrv/internal/domain"
)

type liveStoryCommentStore interface {
	SendLiveStoryComment(context.Context, domain.LiveStoryComment) (domain.LiveStoryCommentResult, error)
	SetLiveStoryComments(context.Context, int64, *bool, *int64) (domain.GroupCall, error)
	LiveStoryDonors(context.Context, int64, int64) (int64, []domain.LiveStoryDonor, error)
}

func (s *Service) SendLiveStoryComment(ctx context.Context, comment domain.LiveStoryComment) (domain.LiveStoryCommentResult, error) {
	if store, ok := s.store.(liveStoryCommentStore); ok {
		return store.SendLiveStoryComment(ctx, comment)
	}
	return domain.LiveStoryCommentResult{}, domain.ErrGroupCallInvalid
}

func (s *Service) SetLiveStoryComments(ctx context.Context, id int64, enabled *bool, minStars *int64) (domain.GroupCall, error) {
	if store, ok := s.store.(liveStoryCommentStore); ok {
		return store.SetLiveStoryComments(ctx, id, enabled, minStars)
	}
	return domain.GroupCall{}, domain.ErrGroupCallInvalid
}

func (s *Service) LiveStoryDonors(ctx context.Context, id, viewer int64) (int64, []domain.LiveStoryDonor, error) {
	if store, ok := s.store.(liveStoryCommentStore); ok {
		return store.LiveStoryDonors(ctx, id, viewer)
	}
	return 0, nil, domain.ErrGroupCallInvalid
}
