package main

import (
	"context"
	"net/url"
	"strings"
	"telesrv/internal/config"
	"telesrv/internal/maptiles"
	"telesrv/internal/updatecheck"
)

func outboundProbes(cfg config.Config) []serviceProbe {
	var out []serviceProbe
	add := func(p serviceProbe, ok bool) {
		if ok {
			out = append(out, p)
		}
	}
	if cfg.MapTilesEnabled {
		upstream := strings.TrimSpace(cfg.MapTileUpstream)
		if upstream == "" {
			upstream = maptiles.DefaultUpstream
		}
		label := "Map tiles for location messages"
		if upstream == maptiles.DefaultUpstream {
			label += " · OpenStreetMap"
		}
		add(hostsProbe("map-tiles", "Map tiles", label, []string{upstream}))
	}
	if strings.TrimSpace(cfg.MapboxToken) != "" {
		add(hostsProbe("mapbox", "Map previews", "Location previews · Mapbox", []string{"https://api.mapbox.com"}))
	}

	if len(cfg.GeoIPEndpoints) > 0 {
		add(hostsProbe("geoip", "IP geolocation", "Country of each session", cfg.GeoIPEndpoints))
	}
	if strings.TrimSpace(cfg.UpdateServiceURL) != "" {
		add(hostsProbe("update-service", "App update service", "Resolves client app updates", []string{cfg.UpdateServiceURL}))
	}
	if cfg.UpdateCheckEnabled {
		add(hostsProbe("release-check", "Release check", "Looks for new server releases · GitHub", []string{updatecheck.DefaultURL}))
	}
	return out
}

// hostsProbe is a row for one or more URLs (or URL templates such as a
// tile or geolocation endpoint): it shows their hosts only -- a template's
// path or query can hold a key -- and is up when every host accepts a TCP
// connection.
func hostsProbe(id, name, detail string, rawURLs []string) (serviceProbe, bool) {
	var addrs, hosts []string
	seen := map[string]bool{}
	remote := false
	for _, raw := range rawURLs {
		raw = strings.TrimSpace(raw)
		if raw == "" {
			continue
		}
		u, err := url.Parse(raw)
		if err != nil || u.Hostname() == "" || (u.Scheme != "http" && u.Scheme != "https") {
			continue
		}
		addr := hostPortFromURL(u)
		if seen[addr] {
			continue
		}
		seen[addr] = true
		addrs = append(addrs, addr)
		hosts = append(hosts, u.Host)
		remote = remote || !isLocalHost(u.Hostname())
	}
	if len(addrs) == 0 {
		return serviceProbe{}, false
	}
	return serviceProbe{
		ID:     id,
		Name:   name,
		Detail: detail + " · " + strings.Join(hosts, ", "),
		Remote: remote,
		check: func(ctx context.Context, _ probeDeps) probeResult {
			var down []string
			for i, addr := range addrs {
				if !dialCheck(ctx, addr).Up {
					down = append(down, hosts[i])
				}
			}
			if len(down) == 0 {
				return probeResult{Up: true}
			}
			if len(addrs) == 1 {
				return probeResult{Note: "not answering"}
			}
			return probeResult{Note: strings.Join(down, ", ") + " not answering"}
		},
	}, true
}
