package main

import (
	"net"
	"net/url"
	"strings"
	"telesrv/internal/config"
	"telesrv/internal/domain"
	"telesrv/internal/links"
)

// Select the client-facing origin once. A wildcard bind is not an advertised IP.
func appOrigin(c config.Config) (string, bool) {
	host, port, err := net.SplitHostPort(c.PublicLinkWebAddr)
	if err != nil || port == "" || port == "0" {
		return "", false
	}
	loop := func(s string) bool {
		return strings.EqualFold(s, "localhost") || net.ParseIP(strings.Trim(s, "[]")).IsLoopback()
	}
	// An explicit HTTPS origin can sit in front of a private loopback listener.
	explicit := strings.TrimRight(c.PublicBaseURL, "/")
	if explicit != links.DefaultPublicBaseURL {
		if u, err := url.Parse(explicit); err == nil && u.Scheme == "https" && u.Hostname() != "" &&
			u.User == nil && !loop(u.Hostname()) && u.RawQuery == "" && u.Fragment == "" {
			return explicit, false
		}
	}
	if loop(c.AdvertiseIP) || loop(host) {
		if !loop(host) {
			host = strings.Trim(c.AdvertiseIP, "[]")
		}
		if host == "localhost" {
			host = "127.0.0.1"
		}
		return "http://" + net.JoinHostPort(host, port), true
	}
	base := strings.TrimRight(c.PublicBaseURL, "/")
	if base == "" || base == links.DefaultPublicBaseURL {
		if c.AdvertiseIP == "" || net.ParseIP(c.AdvertiseIP).IsUnspecified() {
			return "", false
		}
		base = "https://" + strings.TrimSuffix(net.JoinHostPort(c.AdvertiseIP, "443"), ":443")
	}
	u, e := url.Parse(base)
	if e != nil || u.User != nil || u.Hostname() == "" || u.Scheme != "https" || loop(u.Hostname()) || u.RawQuery != "" || u.Fragment != "" {
		return "", false
	}
	return base, false
}
func walletAppURL(c config.Config) string {
	base, local := appOrigin(c)
	if !local && c.PublicLinkWebAddr != "" {
		if l, valid := domain.FragmentWalletURL(c.TestWalletURL); valid && !l {
			return c.TestWalletURL
		}
	}
	if base == "" {
		return ""
	}
	return base + domain.FragmentWalletPath
}
