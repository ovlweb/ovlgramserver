package config

import (
	"os"
	"strconv"
	"sync"
	"time"
)

func HostedEnabled(initial bool) func() bool {
	var mu sync.Mutex
	var checked time.Time
	path, ok := os.LookupEnv("TELESRV_CONFIG")
	if !ok {
		path = defaultConfigFile
	}
	return func() bool {
		mu.Lock()
		defer mu.Unlock()
		if time.Since(checked) > time.Second {
			checked = time.Now()
			if env, err := readEnvFile(path); err == nil {
				if raw, ok := env["TELESRV_SERVERLESS_ENABLED"]; ok {
					initial, _ = strconv.ParseBool(raw)
				}
			}
		}
		return initial
	}
}
