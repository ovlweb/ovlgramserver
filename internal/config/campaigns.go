package config

import (
	"os"
	"strings"
	"sync"

	"telesrv/internal/domain"
)

// CampaignReader follows atomic panel saves without restarting active calls.
// Keep the last validated snapshot if a manual edit is incomplete.
func CampaignReader(initial domain.Promotion) func() []domain.AdCampaign {
	var mu sync.Mutex

	var last os.FileInfo
	ads := initial.Campaigns()
	path, ok := os.LookupEnv("TELESRV_CONFIG")
	if !ok {
		path = defaultConfigFile
	}
	return func() []domain.AdCampaign {
		mu.Lock()
		defer mu.Unlock()
		info, err := os.Stat(strings.TrimSpace(path))
		if err != nil || (last != nil && os.SameFile(last, info) && last.ModTime() == info.ModTime() && last.Size() == info.Size()) {
			return ads
		}
		env, err := readEnvFile(strings.TrimSpace(path))
		if err != nil {
			return ads
		}
		// A panel save is authoritative even when the supervisor inherited the original value.
		raw, present := env["TELESRV_AD_CAMPAIGNS"]
		if !present {
			return ads
		}
		next, err := domain.ParseAdCampaigns(raw)
		if err != nil {
			return ads
		}
		if env["TELESRV_AD_CHANNEL_ID"] != "" {
			legacy := initial
			legacy.Ads = next
			next = legacy.Campaigns()
		}
		ads, last = next, info
		return ads
	}
}
