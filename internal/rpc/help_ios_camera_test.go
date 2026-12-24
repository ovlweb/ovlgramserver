package rpc

import (
	"testing"

	"github.com/owpengram/owpengram-td/clock"
	"github.com/owpengram/owpengram-td/tg"
	"github.com/owpengram/owpengram-td/tlprofile"
	"go.uber.org/zap"

	apphelp "telesrv/internal/app/help"
)

func TestIOS27AttachmentPickerAppConfig(t *testing.T) {
	router := New(Config{}, Deps{Help: apphelp.NewService(nil, nil)}, zap.NewNop(), clock.System)
	for _, tc := range []struct {
		name, os, app string
		client        ClientType
		classicPicker bool
	}{
		{"affected build", "27.0", "13.2 (10000) ", ClientTypeIOS, true},
		{"prefixed iPhone version", "iPhone OS 27.0 (24A435)", "13.2 (10000)", ClientTypeIOS, true},
		{"earlier iOS", "26.5", "13.2 (10000)", ClientTypeIOS, false},
		{"new app build", "27.0", "13.2 (10001)", ClientTypeIOS, false},
		{"Android", "27.0", "13.2 (10000)", ClientTypeAndroid, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ctx := WithClientInfo(t.Context(), ClientInfo{Type: tc.client, SystemVersion: tc.os, AppVersion: tc.app})
			base, _, err := router.deps.Help.GetAppConfig(ctx, 0, 0)
			if err != nil {
				t.Fatal(err)
			}
			hash := base.Hash
			if !tc.classicPicker {
				hash = 0
			}
			result, _ := dispatchExactLayerRPCTest(t, router, ctx, tlprofile.Profile233, &tg.HelpGetAppConfigRequest{Hash: hash})
			cfg, ok := dispatchCanonicalValue(result).(*tg.HelpAppConfig)
			if !ok {
				t.Fatalf("initial app config = %T, want a full response", result)
			}
			var classicPicker, walletAvailable bool
			for _, field := range cfg.Config.(*tg.JSONObject).Value {
				switch field.Key {
				case "ios_killswitch_disable_chat_media_editor_v2":
					classicPicker = true
				case "wallet_available":
					value, ok := field.Value.(*tg.JSONBool)
					walletAvailable = ok && value.Value
				}
			}
			if classicPicker != tc.classicPicker || !walletAvailable || (cfg.Hash != base.Hash) != tc.classicPicker {
				t.Fatalf("config hash=%d, base=%d, classic picker=%t, wallet=%t", cfg.Hash, base.Hash, classicPicker, walletAvailable)
			}
			cached, _ := dispatchExactLayerRPCTest(t, router, ctx, tlprofile.Profile233, &tg.HelpGetAppConfigRequest{Hash: cfg.Hash})
			if _, ok := dispatchCanonicalValue(cached).(*tg.HelpAppConfigNotModified); !ok {
				t.Fatalf("cached app config = %T, want not modified", cached)
			}
		})
	}
}
