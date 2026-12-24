package procctl_test

import (
	"os"
	"path/filepath"
	"telesrv/internal/config"
	"telesrv/internal/domain"
	"telesrv/internal/procctl"
	"testing"
)

func TestLiveCampaignRoundTrip(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, ".env")
	t.Setenv("TELESRV_CONFIG", path)
	t.Setenv("TELESRV_AD_CAMPAIGNS", "[]")
	manager := procctl.Manager{Root: dir, ValidateEnv: config.ValidateEnvFile}
	if err := os.WriteFile(path+".example", []byte("# -- Promotions --\nTELESRV_AD_CAMPAIGNS=[]\n"), 0600); err != nil {
		t.Fatal(err)
	}
	read := config.CampaignReader(domain.Promotion{})
	for _, value := range []string{`[{"placement":"bot","title":"One","text":"First","url":"https://example.test"}]`, `[{"placement":"bot","title":"Two","text":"Other","url":"https://example.test"}]`, `[]`} {
		if err := manager.WriteEnvValues(map[string]string{"TELESRV_AD_CAMPAIGNS": value}); err != nil {
			t.Fatal(err)
		}
		want, _ := domain.ParseAdCampaigns(value)
		got := read()
		if len(want) != len(got) || len(got) > 0 && got[0] != want[0] {
			t.Fatalf("stale campaigns: %v", got)
		}
	}
}
