package bots

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/jackc/pgx/v5"
	"io"
	"net/http"
	"net/url"
	"sort"
	"strings"
	"telesrv/internal/domain"
	"time"
)

type mildProfile struct {
	Last                     int64
	Pending, Prompt, Persona string
	Custom                   map[string]string
	Deep                     bool
	History                  []string
}

var mildPresets = map[string]string{"classic": "Warm and direct.", "coach": "Ask guiding questions and give one concrete next step.", "editor": "Use precise language, offer examples and explain your edits.", "engineer": "Be technical, explicit about assumptions and testable."}

func (p *mildProfile) instruction() string {
	style := mildPresets[p.Persona]
	if style == "" {
		style = p.Custom[p.Persona]
	}
	return "\nPreferred style: " + style + "\nUser preferences: " + p.Prompt
}
func (p *mildProfile) remember(q, a string, now int64) {
	p.History = append(p.History, "User: "+truncateRunes(q, 800), "Assistant: "+truncateRunes(a, 800))
	if len(p.History) > chatBotHistoryLimit {
		p.History = p.History[len(p.History)-chatBotHistoryLimit:]
	}
	p.Last = now
	p.Pending = ""
}
func (s *Service) saveMild(ctx context.Context, id int64, p *mildProfile) error {
	_, err := s.hosted.db.Exec(ctx, "INSERT INTO mildly_profiles VALUES ($1,$2) ON CONFLICT(user_id) DO UPDATE SET settings=EXCLUDED.settings", id, p)
	return err
}
func (s *Service) mildInput(ctx context.Context, id int64, text string) (*mildProfile, string, string) {
	p := &mildProfile{Persona: "classic", Custom: map[string]string{}}
	err := s.hosted.db.QueryRow(ctx, "SELECT settings FROM mildly_profiles WHERE user_id=$1", id).Scan(p)
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return nil, "", "Could not load your settings. Please try again."
	}
	cmd, _ := parseBotCommand(text)
	_, arg, _ := strings.Cut(text, " ")
	arg = strings.TrimSpace(arg)
	answer := "Settings saved. Use /settings to review them."
	switch cmd {
	case "settings", "personality":
		if cmd == "settings" || arg == "" {
			names := []string{}
			for k := range mildPresets {
				names = append(names, k)
			}
			for k := range p.Custom {
				names = append(names, k)
			}
			sort.Strings(names)
			return nil, "", fmt.Sprintf("Mildly · %s\nDeep review: %t\nPrompt: %s\n\n/personality %s\n/create name description\n/prompt text or /prompt clear\n/deep on or /deep off", p.Persona, p.Deep, p.Prompt, strings.Join(names, " · "))
		}
		name := strings.ToLower(arg)
		if mildPresets[name] == "" && p.Custom[name] == "" {
			return nil, "", "Unknown personality. See /settings."
		}
		p.Persona = name
	case "prompt":
		p.Prompt = truncateRunes(arg, 800)
		if arg == "clear" {
			p.Prompt = ""
		}
	case "create":
		name, desc, _ := strings.Cut(arg, " ")
		name = strings.ToLower(name)
		if name == "" || len(name) > 32 || strings.TrimSpace(desc) == "" || mildPresets[name] != "" || len(p.Custom) >= 12 && p.Custom[name] == "" {
			return nil, "", "Use /create name description. Choose a unique short name. You can keep 12 custom personalities."
		}
		if s.aiChat == nil {
			return nil, "", chatBotUnavailableText
		}
		out, e := s.aiChat.GenerateTextStream(ctx, domain.AITextGenerationRequest{UserID: id, Text: domain.AIComposeText{Text: desc}, Instruction: "Write a short reusable assistant personality prompt based on this description. Output only the prompt."}, func(domain.AIComposeText) error { return nil })
		if e != nil || strings.TrimSpace(out.Text) == "" {
			return nil, "", chatBotUnavailableText
		}
		p.Custom[name] = truncateRunes(out.Text, 800)
		p.Persona = name
		answer = "Created and selected " + name + "\n" + p.Custom[name]
	case "deep":
		if arg != "on" && arg != "off" {
			return nil, "", "Use /deep on or /deep off."
		}
		p.Deep = arg == "on"
	case "time":
		return nil, "", s.now().UTC().Format(time.RFC1123)
	case "reset", "continue":
		if cmd == "reset" {
			p.History = nil
			p.Last = 0
			answer = chatBotResetText
		} else if p.Pending == "" {
			return nil, "", "No pending question."
		}
		if p.Pending != "" {
			text = p.Pending
			p.Pending = ""
			p.Last = 0
			answer = ""
		}
	case "", "search":
		if text != "" && p.Last > 0 && s.now().Unix()-p.Last >= 86400 {
			p.Pending = text
			answer = "It’s been a day. Use /continue to include earlier messages or /reset to answer your new question with a fresh context."
		} else {
			return p, text, ""
		}
	default:
		return p, text, ""
	}
	if s.saveMild(ctx, id, p) != nil {
		return nil, "", "Could not save your settings."
	}
	return p, text, answer
}

func mildSearch(ctx context.Context, q string) (string, error) {
	ctx, stop := context.WithTimeout(ctx, 8*time.Second)
	defer stop()
	v := url.Values{"action": {"query"}, "format": {"json"}, "generator": {"search"}, "gsrsearch": {truncateRunes(q, 256)}, "gsrlimit": {"3"}, "prop": {"extracts"}, "exintro": {"1"}, "explaintext": {"1"}, "exlimit": {"3"}, "exchars": {"700"}}
	req, e := http.NewRequestWithContext(ctx, "GET", "https://en.wikipedia.org/w/api.php?"+v.Encode(), nil)
	if e != nil {
		return "", e
	}
	req.Header.Set("User-Agent", "Mildly/1.0 (https://github.com/owpengram/owpengram-server)")
	cli := http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	res, e := cli.Do(req)
	if e != nil {
		return "", e
	}
	defer res.Body.Close()
	var data struct {
		Query struct {
			Pages map[string]struct{ Title, Extract string }
		}
	}
	if res.StatusCode != 200 || json.NewDecoder(io.LimitReader(res.Body, 128<<10)).Decode(&data) != nil || len(data.Query.Pages) == 0 {
		return "", errors.New("no results")
	}
	var result strings.Builder
	for _, page := range data.Query.Pages {
		fmt.Fprintf(&result, "%s https://en.wikipedia.org/wiki/%s\n%s\n", page.Title, url.PathEscape(strings.ReplaceAll(page.Title, " ", "_")), page.Extract)
	}
	return result.String(), nil
}
