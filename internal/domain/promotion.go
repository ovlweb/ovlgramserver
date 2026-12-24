package domain

import (
	"encoding/json"
	"fmt"
	"net/url"
	"slices"
	"strings"
	"unicode/utf8"
)

type AdCampaign struct {
	Title        string `json:"title"`
	Text         string `json:"text"`
	URL          string `json:"url"`
	Button       string `json:"button,omitempty"`
	Placement    string `json:"placement"`
	Target       int64  `json:"target,omitempty"`
	MediaChannel int64  `json:"mediaChannel,omitempty"`
	MediaPost    int    `json:"mediaPost,omitempty"`
	Recommended  bool   `json:"recommended,omitempty"`
	Paused       bool   `json:"paused,omitempty"`
}

func ParseAdCampaigns(raw string) ([]AdCampaign, error) {
	if strings.TrimSpace(raw) == "" {
		return nil, nil
	}
	var ads []AdCampaign
	if err := json.Unmarshal([]byte(raw), &ads); err != nil || ads == nil || len(ads) > 100 {
		return nil, fmt.Errorf("expected a list of up to 100 campaigns")
	}
	for i, ad := range ads {
		if err := (Promotion{AdChannelID: 1, AdTitle: ad.Title, AdText: ad.Text, AdURL: ad.URL}).Validate(); err != nil {
			return nil, fmt.Errorf("ad %d: %w", i+1, err)
		}
		switch ad.Placement {
		case "channel", "bot", "video":
		default:
			return nil, fmt.Errorf("ad %d: choose channel, bot or video", i+1)
		}
		if ad.Target < 0 || ad.MediaChannel < 0 || ad.MediaPost < 0 || ad.MediaPost > 2147483647 || (ad.MediaChannel == 0) != (ad.MediaPost == 0) || utf8.RuneCountInString(ad.Button) > 32 {
			return nil, fmt.Errorf("ad %d: check target, media channel and post IDs, and button length", i+1)
		}
	}
	return ads, nil
}

type Promotion struct {
	Ads          []AdCampaign
	AdChannelID  int64
	AdTitle      string
	AdText       string
	AdURL        string
	PSAChannelID int64
	PSAText      string
}

func (p Promotion) Validate() error {
	if p.AdChannelID < 0 || p.PSAChannelID < 0 {
		return fmt.Errorf("promotion channel IDs must be positive")
	}
	if p.AdChannelID > 0 {
		u, err := url.Parse(p.AdURL)
		if err != nil || u.Scheme != "https" || u.Hostname() == "" || u.User != nil || len(p.AdURL) > 1024 {
			return fmt.Errorf("sponsored message requires a valid HTTPS link")
		}
		if strings.TrimSpace(p.AdTitle) == "" || strings.TrimSpace(p.AdText) == "" ||
			utf8.RuneCountInString(p.AdTitle) > 64 || utf8.RuneCountInString(p.AdText) > 512 {
			return fmt.Errorf("sponsored message requires a title of up to 64 characters and text of up to 512 characters")
		}
	}
	if p.PSAChannelID > 0 && (strings.TrimSpace(p.PSAText) == "" || utf8.RuneCountInString(p.PSAText) > 255) {
		return fmt.Errorf("announcement requires text of up to 255 characters")
	}
	return nil
}

// Campaigns includes ads saved by older panels until the first campaign edit.
func (p Promotion) Campaigns() []AdCampaign {
	if p.AdChannelID <= 0 {
		return p.Ads
	}
	legacy := AdCampaign{Placement: "channel", Target: p.AdChannelID, Title: p.AdTitle, Text: p.AdText, URL: p.AdURL}
	if slices.Contains(p.Ads, legacy) {
		return p.Ads
	}
	return append(slices.Clone(p.Ads), legacy)
}
