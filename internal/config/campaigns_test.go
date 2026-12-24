package config

import (
	"os"
	"path/filepath"
	"telesrv/internal/domain"
	"testing"
)

func TestCampaignPanelReload(t *testing.T) {
	path := filepath.Join(t.TempDir(), ".env")
	t.Setenv("TELESRV_CONFIG", path)
	t.Setenv("TELESRV_AD_CAMPAIGNS", "[]")
	read := CampaignReader(domain.Promotion{})
	for i, tc := range []struct {
		value string
		count int
	}{
		{`[{"placement":"bot","title":"New","text":"Test","url":"https://example.test"}]`, 1},
		{"[", 1}, {"[]", 0},
	} {

		if err := os.WriteFile(path+".tmp", []byte("TELESRV_AD_CAMPAIGNS="+tc.value+"\n"), 0600); err != nil {
			t.Fatal(err)
		}
		if err := os.Rename(path+".tmp", path); err != nil {
			t.Fatal(err)
		}
		if got := read(); len(got) != tc.count {
			t.Fatalf("step %d got %v", i, got)
		}
	}
}
