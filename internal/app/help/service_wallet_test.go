package help

import (
	"context"
	"encoding/json"
	"reflect"
	"testing"
)

func TestAppConfigWalletClientFeatures(t *testing.T) {
	ctx := context.Background()
	store := func(context.Context) ([]string, error) { return []string{"test-gift"}, nil }
	defaults := NewService(nil, nil, WithWalletCardCollections(store))
	initial, _, err := defaults.GetAppConfig(ctx, 123, 0)
	if err != nil {
		t.Fatal(err)
	}
	var config struct {
		Wallet      bool     `json:"wallet_available"`
		News        string   `json:"news_feed"`
		Collections []string `json:"wallet_card_bg_gifts"`
	}
	if err := json.Unmarshal(initial.JSON, &config); err != nil || !config.Wallet ||
		config.News != "disabled" || !reflect.DeepEqual(config.Collections, []string{"test-gift"}) {
		t.Fatalf("default features = %+v, err=%v", config, err)
	}
	overridden := NewService(nil, nil, WithWalletCardCollections(store), WithClientFeatures(true, false))
	updated, notModified, err := overridden.GetAppConfig(ctx, 123, initial.Hash)
	if err != nil || notModified {
		t.Fatalf("changed config = hash %d notModified=%v err=%v", updated.Hash, notModified, err)
	}
	config.Collections = nil
	if err := json.Unmarshal(updated.JSON, &config); err != nil || config.Wallet ||
		config.News != "enabled" || len(config.Collections) != 0 {
		t.Fatalf("overridden features = %+v, err=%v", config, err)
	}
}

func TestAppConfigRefreshesWalletGiftCollections(t *testing.T) {
	ctx := context.Background()
	collections := []string{"durovscap", "test-gift"}
	service := NewService(nil, nil, WithWalletCardCollections(func(context.Context) ([]string, error) {
		return collections, nil
	}))
	cfg, notModified, err := service.GetAppConfig(ctx, 123, defaultAppConfigHash)
	if err != nil || notModified {
		t.Fatalf("old app config hash: notModified=%v err=%v", notModified, err)
	}
	var decoded struct {
		Collections []string `json:"wallet_card_bg_gifts"`
	}
	if err := json.Unmarshal(cfg.JSON, &decoded); err != nil || !reflect.DeepEqual(decoded.Collections, collections) {
		t.Fatalf("gift collections = %v, err=%v", decoded.Collections, err)
	}
	_, notModified, err = service.GetAppConfig(ctx, 123, cfg.Hash)
	if err != nil || !notModified {
		t.Fatalf("current app config hash: notModified=%v err=%v", notModified, err)
	}
	collections = append(collections, "newly-published")
	updated, notModified, err := service.GetAppConfig(ctx, 123, cfg.Hash)
	if err != nil || notModified || updated.Hash == cfg.Hash {
		t.Fatalf("updated gift collections: hash=%d notModified=%v err=%v", updated.Hash, notModified, err)
	}
}
