package domain

import "testing"

func TestLocalServiceApp(t *testing.T) {
	for id, path := range map[int64]string{
		BotFatherUserID:         "/miniapps/botfather/",
		PremiumBotUserID:        "/miniapps/premium/",
		FragmentWalletBotUserID: FragmentWalletPath,
		PersonaliseBotUserID:    PersonalisePath,
	} {
		local := "http://127.0.0.1:2401" + path
		if !LocalServiceApp(id, local) || !LocalServiceApp(id, "http://[::1]:2401"+path) {
			t.Errorf("rejected local launch for %d", id)
		}
		for _, raw := range []string{
			"http://192.168.1.2:2401" + path, "http://127.0.0.1.example.org" + path,
			"http://other@127.0.0.1" + path, local + "?redirect=other", local + "#other", local + ".." + path,
		} {
			if LocalServiceApp(id, raw) {
				t.Errorf("unexpected local launch for %d at %s", id, raw)
			}
		}
		if LocalServiceApp(42, local) || LocalServiceApp(id, "http://127.0.0.1:2401/other/") {
			t.Errorf("accepted an unregistered bot or path")
		}
	}
}
