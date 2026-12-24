package bots

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"regexp"
	"strings"
	"sync"
	"telesrv/internal/clienttext"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"telesrv/internal/botvm"
	"telesrv/internal/domain"
)

// Hosted programs have no network, filesystem, eval, loops, or access to bot tokens.
type hostedProgram struct {
	Executable   bool `json:"executable,omitempty"`
	Commands     map[string]string
	Monetization *struct {
		Stars int64
		GRAM  int64
	} `json:"Monetization,omitempty"`
}
type hostedRuntime struct {
	root    string
	base    string
	db      *pgxpool.Pool
	enabled func() bool
	active  sync.Map
	write   sync.Mutex
}

var commandPattern = regexp.MustCompile(`^/[a-z0-9_]{1,32}$`)

func parseProgram(raw string) (hostedProgram, error) {
	var p hostedProgram
	d := json.NewDecoder(strings.NewReader(raw))
	d.DisallowUnknownFields()
	if len(raw) > 3500 || d.Decode(&p) != nil || d.Decode(new(any)) != io.EOF || p.Executable || len(p.Commands) > 32 || p.Commands["/start"] == "" {
		return p, errors.New("Provide valid JSON with Commands, including /start. Maximum 32 commands and 3500 bytes.")
	}
	for cmd, text := range p.Commands {
		if !commandPattern.MatchString(cmd) || cmd == "/stars" || cmd == "/gram" || strings.TrimSpace(text) == "" || len(text) > 1500 {
			return p, errors.New("Use lowercase /commands with replies of 1–1500 bytes. /stars and /gram are reserved.")
		}
	}
	if m := p.Monetization; m != nil && (m.Stars < 0 || m.Stars > 100000 || m.GRAM < 0 || m.GRAM > 100000 || m.Stars+m.GRAM == 0) {
		return p, errors.New("Monetization requires Stars or GRAM from 1 to 100000.")
	}
	return p, nil
}
func (s *Service) LoadHosted(ctx context.Context, db *pgxpool.Pool, enabled func() bool) error {
	h := &hostedRuntime{root: "data/botvm", db: db, enabled: enabled}
	if enabled() {
		botvm.Detect(h.root)
	}
	rows, e := db.Query(ctx, "SELECT bot_id FROM hosted_bots")
	if e != nil {
		return e
	}
	defer rows.Close()
	for rows.Next() {
		var id int64
		if e = rows.Scan(&id); e != nil {
			return e
		}
		h.active.Store(id, true)
	}
	if e = rows.Err(); e != nil {
		return e
	}
	s.hosted = h
	return nil
}
func (s *Service) isHosted(id int64) bool {
	if s.hosted == nil || domain.IsSystemUserID(id) {
		return false
	}
	_, ok := s.hosted.active.Load(id)
	return ok && s.hosted.enabled()
}
func (s *Service) program(ctx context.Context, id int64) (hostedProgram, bool) {
	if !s.isHosted(id) {
		return hostedProgram{}, false
	}
	var p hostedProgram
	e := s.hosted.db.QueryRow(ctx, `SELECT h.program FROM hosted_bots h JOIN bots b ON b.bot_user_id=h.bot_id AND b.owner_user_id=h.owner_id
 JOIN users u ON u.id=h.bot_id AND u.is_bot AND u.deleted_at IS NULL LEFT JOIN hosting_access a ON a.user_id=h.owner_id CROSS JOIN hosting_policy p
 WHERE h.bot_id=$1 AND (NOT h.bundled OR ((CASE WHEN p.bundle_mode='closed' THEN p.frozen_mode ELSE p.bundle_mode END)<>'off' AND a.bundle_state IS DISTINCT FROM 'blocked' AND ((CASE WHEN p.bundle_mode='closed' THEN p.frozen_mode ELSE p.bundle_mode END)<>'request' OR a.bundle_state='allowed'))) AND coalesce(a.state,'')<>'blocked' AND (NOT p.approval OR a.state='allowed')`, id).Scan(&p)
	return p, e == nil
}

const hostedHelp = `Serverless · private chat commands
/serverless @yourbot {"Commands":{"/start":"Welcome!","/help":"Try /stars or /gram"},"Monetization":{"Stars":5,"GRAM":1}}
/serverless @yourbot status
/serverless @yourbot off

Send the JSON on the same message as the command. Omit Monetization to disable payments. Never send a bot token or private key.`

func (s *Service) hostedCommand(ctx context.Context, owner int64, text string) string {
	h := s.hosted
	if h == nil || !h.enabled() {
		return "Serverless unavailable. Payments and Stars unavailable."
	}
	words := strings.Fields(text)
	if len(words) == 2 && words[1] == "request" {
		return s.RequestHosted(ctx, owner)
	}
	if state, _ := s.hostAccess(ctx, owner); state != "allowed" {
		return "Serverless access: " + state + ". Use /serverless request to apply."
	}
	if len(words) < 2 {
		return hostedHelp
	}
	u, found, e := s.users.ByUsername(ctx, strings.TrimPrefix(words[1], "@"))
	if e != nil || !found || !u.Bot || domain.IsSystemUserID(u.ID) {
		return "Choose one of your own bots."
	}
	body := strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(strings.TrimPrefix(text, words[0])), words[1]))
	return s.ConfigureHosted(ctx, owner, u.ID, body)
}
func (s *Service) HostedStatus(ctx context.Context, owner, id int64) domain.HostedBotStatus {
	var status domain.HostedBotStatus
	if s.hosted == nil || !s.hosted.enabled() || domain.IsSystemUserID(id) || id == owner {
		return status
	}
	profile, ok, err := s.bots.GetBot(ctx, id)
	if err != nil || !ok || profile.OwnerUserID != owner {
		return status
	}
	status.Access, status.Quota = s.hostAccess(ctx, owner)
	status.BundleAccess = s.bundleAccess(ctx, owner)
	status.Available = status.Access == "allowed"
	if !status.Available {
		return status
	}
	_ = s.hosted.db.QueryRow(ctx, "SELECT has_app,bundled FROM hosted_bots WHERE bot_id=$1 AND owner_id=$2", id, owner).Scan(&status.Mini, &status.Bundled)
	caps := botvm.Detect(s.hosted.root)
	status.Runtime, status.Python, status.Node = caps.Backend, caps.Python, caps.Node
	_, status.Run = s.codeLimits(ctx, owner)
	p, ok := s.program(ctx, id)
	if !ok {
		status.Mini = false
		return status
	}
	buf, _ := json.Marshal(p)
	status.Code = string(buf)
	if p.Executable {
		status.Executable = true
		p.Executable = false
		buf, _ = json.Marshal(p)
		status.Code = string(buf)
	}
	if m := p.Monetization; m != nil {
		if s.invoicePayments() != nil {
			status.Stars = m.Stars
		}
		if s.fragmentWallet != nil {
			status.GRAM = m.GRAM
		}
	}
	return status
}
func (s *Service) ConfigureHosted(ctx context.Context, owner, id int64, body string) string {
	h := s.hosted
	if h == nil || !h.enabled() || domain.IsSystemUserID(id) {
		return "Serverless unavailable."
	}
	h.write.Lock()
	defer h.write.Unlock()
	profile, ok, e := s.bots.GetBot(ctx, id)
	if e != nil || !ok || profile.OwnerUserID != owner || owner == id {
		return "Only the bot owner can deploy code."
	}
	var p hostedProgram
	switch body {
	case "off":
		if _, e = h.db.Exec(ctx, "DELETE FROM hosted_bots WHERE bot_id=$1 AND owner_id=$2", id, owner); e != nil {
			return "Could not stop this deployment."
		}
		h.active.Delete(id)
		s.clearHostedMenu(ctx, id)
		return "Serverless stopped. Payments and Stars unavailable."
	case "", "status":
		if p, ok = s.program(ctx, id); !ok {
			return "No deployment. Payments unavailable.\n" + hostedHelp
		}
	default:
		p, e = parseProgram(body)
		if e != nil {
			return e.Error()
		}
		if _, err := s.UploadHosted(ctx, owner, id, []byte(body), false); err != nil {
			return err.Error()
		}

	}
	result := fmt.Sprintf("Serverless enabled · %d commands.\n", len(p.Commands))
	if p.Monetization == nil {
		return result + "Monetization unavailable. Payments and Stars disabled."
	}
	return result + fmt.Sprintf("Payments enabled. Stars: %s. GRAM: %s.", priceStatus(p.Monetization.Stars, s.invoicePayments() != nil), priceStatus(p.Monetization.GRAM, s.fragmentWallet != nil))
}
func priceStatus(n int64, available bool) string {
	if n == 0 || !available {
		return "unavailable"
	}
	return fmt.Sprintf("enabled (%d)", n)
}
func (s *Service) hostedReply(id, user int64, text string, session ...domain.ClientSessionMetadata) {
	ctx, cancel := context.WithTimeout(clienttext.With(context.Background(), session...), 8*time.Second)
	defer cancel()
	p, ok := s.program(ctx, id)
	if !ok || s.serviceBotRecipientBlocked(ctx, id, user) {
		return
	}
	sender, ok, e := s.users.ByID(ctx, user)
	if e != nil || !ok || sender.Bot {
		return
	}
	words := strings.Fields(text)
	if len(words) == 0 {
		return
	}
	cmd, _, _ := strings.Cut(strings.ToLower(words[0]), "@")
	m := p.Monetization
	answer := p.Commands[cmd]
	if p.Executable && cmd != "/stars" && cmd != "/gram" {
		answer = s.runHostedCode(ctx, id, user, text)
	}
	if cmd == "/stars" || cmd == "/gram" {
		answer = "Payment unavailable."
		if m != nil && cmd == "/stars" && m.Stars > 0 && s.invoicePayments() != nil {
			if s.sendHostedInvoice(ctx, id, user, m.Stars) == nil {
				return
			}
		}
		if m != nil && cmd == "/gram" && m.GRAM > 0 && s.fragmentWallet != nil {
			w, e := s.fragmentWallet.GetBot(ctx, id)
			if e == nil {
				answer = fmt.Sprintf("Support this bot with %d local GRAM. Open @fragmentwalletbot → Send and review this address before confirming:\n%s", m.GRAM, w.Address)
			}
		}
	}
	if answer != "" {
		s.sendServiceBotReply(ctx, id, user, botReply{Text: answer})
	}
}
func (s *Service) sendHostedInvoice(ctx context.Context, id, user, price int64) error {
	now := int(s.now().Unix())
	inv := domain.BotInvoice{BotUserID: id, ChatID: user, Title: "Support this bot", Description: "One-time Stars contribution", Amount: price, Currency: domain.PremiumCurrencyStars, Payload: "hosted_stars_v1", Date: now}
	media := &domain.MessageMedia{Kind: domain.MessageMediaKindInvoice, ProductInvoice: &domain.Invoice{Title: inv.Title, Description: inv.Description, AmountStars: price, StartParam: inv.Payload}}
	markup := premiumKeyboard([]domain.MarkupButton{{Type: domain.MarkupButtonBuy, Text: fmt.Sprintf("Pay %d ⭐", price)}})
	_, e := s.invoicePayments().CreateBotInvoiceMessage(ctx, inv, domain.SendPrivateTextRequest{SenderUserID: id, RecipientUserID: user, RandomID: s.botReplyRandomID(), Media: media, ReplyMarkup: markup, Date: now})
	return e
}
