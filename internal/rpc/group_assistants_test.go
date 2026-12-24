package rpc

import (
	"slices"
	"telesrv/internal/domain"
	"testing"
)

func TestRoseWholeWordsAndMedia(t *testing.T) {
	if !slices.Equal(roseWords("Hello, ПРИВЕТ! helloworld"), []string{"hello", "привет", "helloworld"}) {
		t.Fatal("word boundaries")
	}
	photo := domain.ChannelMessage{Media: &domain.MessageMedia{Kind: domain.MessageMediaKindPhoto, Photo: &domain.Photo{ID: 23}}}
	if roseMediaID(photo) != 23 {
		t.Fatal("photo reference missing")
	}
	photo.NoForwards = true
	if roseMediaID(photo) != 0 {
		t.Fatal("protected media reused")
	}
	gif := domain.ChannelMessage{Media: &domain.MessageMedia{Kind: domain.MessageMediaKindDocument, Document: &domain.Document{ID: 42, MimeType: "image/gif"}}}
	if roseMediaID(gif) != 42 {
		t.Fatal("gif reference missing")
	}
	gif.Media.TTLSeconds = 1
	if roseMediaID(gif) != 0 {
		t.Fatal("temporary media reused")
	}
}
