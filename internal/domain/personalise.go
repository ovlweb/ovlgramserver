package domain

import (
	"net/url"
	"strings"
	"unicode/utf8"
)

const PersonalisePath = "/_apps/personalise/"

func PersonaliseURL(raw string) bool {
	if !strings.HasSuffix(raw, PersonalisePath) {
		return false
	}
	_, ok := FragmentWalletURL(strings.TrimSuffix(raw, PersonalisePath) + FragmentWalletPath)
	return ok
}

type PageLink struct {
	Label string
	URL   string
}
type PersonalPage struct {
	Bio    string
	Theme  string
	Design string
	Links  []PageLink
	Ad     PageLink
}

func (p PersonalPage) Valid() bool {
	switch p.Design {
	case "", "orbit", "aurora", "prism":
	default:
		return false
	}
	switch p.Theme {
	case "iris", "mint", "peach", "night":
	default:
		return false
	}
	if len(p.Links) > 6 || utf8.RuneCountInString(p.Bio) > 350 {
		return false
	}
	valid := func(l PageLink) bool {
		u, err := url.Parse(l.URL)
		return err == nil && u.Scheme == "https" && u.Hostname() != "" && u.User == nil && len(l.URL) <= 1024 && !strings.Contains(l.URL, "\\") && strings.TrimSpace(l.Label) != "" && utf8.RuneCountInString(l.Label) <= 64
	}
	for _, l := range p.Links {
		if !valid(l) {
			return false
		}
	}
	return p.Ad == (PageLink{}) || valid(p.Ad)
}
