package help

import (
	"context"
	"encoding/json"
	"testing"
)

func TestAnonymousConfigDisablesFactCheckEditing(t *testing.T) {
	cfg, notModified, err := (*Service)(nil).GetAppConfig(context.Background(), 0, 0)
	if err != nil || notModified {
		t.Fatalf("GetAppConfig = notModified %v err %v", notModified, err)
	}
	var decoded map[string]any
	if err := json.Unmarshal(cfg.JSON, &decoded); err != nil {
		t.Fatalf("app config json invalid: %v", err)
	}
	if enabled, ok := decoded["can_edit_factcheck"].(bool); !ok || enabled {
		t.Fatalf("can_edit_factcheck = %v ok=%v, want false (事实核查编辑入口 gate)", decoded["can_edit_factcheck"], ok)
	}
	limit, ok := decoded["factcheck_length_limit"].(float64)
	if !ok || limit <= 0 {
		t.Fatalf("factcheck_length_limit = %v ok=%v, want a positive number", decoded["factcheck_length_limit"], ok)
	}
}
