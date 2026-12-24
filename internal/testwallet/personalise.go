package testwallet

import (
	"bytes"
	"context"
	_ "embed"
	"encoding/json"
	"fmt"
	"github.com/jackc/pgx/v5"
	"net/http"
	"strings"
	"telesrv/internal/clienttext"
	"telesrv/internal/domain"
	"time"
)

//go:embed personalise.html
var studio []byte

type pageEntry struct {
	Name  string
	Owner bool
	Page  *domain.PersonalPage
}

const editorAccess = ` FROM collectible_usernames c
 LEFT JOIN personal_editors e ON e.asset_id=c.id AND e.owner_id=c.owner_peer_id AND e.editor_id=$1
 WHERE c.status='owned' AND c.owner_peer_type='user' AND (c.owner_peer_id=$1 OR e.editor_id IS NOT NULL)
 AND EXISTS(SELECT 1 FROM users WHERE id=$1 AND NOT is_bot AND deleted_at IS NULL)`

func (s *Store) pages(ctx context.Context, id int64) ([]pageEntry, error) {
	rows, err := s.pool.Query(ctx, `SELECT c.username_lower,c.owner_peer_id=$1,
 (SELECT page FROM personal_pages p WHERE p.asset_id=c.id AND p.owner_id=c.owner_peer_id)`+editorAccess+` ORDER BY c.username_lower`, id)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowToStructByPos[pageEntry])
}

func (s *Store) PersonaliseCommand(ctx context.Context, id int64, body string) string {
	entries, err := s.pages(ctx, id)
	if err != nil {
		return "Please try again in a moment."
	}
	if len(entries) == 0 {
		return fmt.Sprintf("Account %d has no editable collectible usernames. Check the owner ID in Admin → Collectible usernames, or ask the owner to use /grant @page @editor.", id)
	}
	args := strings.Fields(strings.ToLower(body))
	if len(args) == 3 && (args[0] == "/grant" || args[0] == "/revoke") {
		name := strings.TrimPrefix(args[1], "@")
		editor := strings.TrimPrefix(args[2], "@")
		sql := `WITH owned AS (SELECT id FROM collectible_usernames WHERE username_lower=$1 AND owner_peer_id=$2 AND owner_peer_type='user' AND status='owned' FOR UPDATE)`
		if args[0] == "/grant" {
			sql += ` INSERT INTO personal_editors(asset_id,owner_id,editor_id)
    SELECT owned.id,$2,u.id FROM owned,peer_usernames n JOIN users u ON u.id=n.peer_id
    WHERE n.active AND n.peer_type='user' AND n.username_lower=$3 AND NOT u.is_bot AND u.deleted_at IS NULL AND u.id<>$2 ON CONFLICT DO NOTHING`
		} else {
			sql += ` DELETE FROM personal_editors WHERE asset_id IN (SELECT id FROM owned) AND owner_id=$2 AND ($3='all' OR editor_id IN (SELECT peer_id FROM peer_usernames WHERE username_lower=$3 AND peer_type='user' AND active))`
		}
		tag, err := s.pool.Exec(ctx, sql, name, id, editor)
		if err != nil || tag.RowsAffected() == 0 {
			return "No change. Check ownership and the editor’s active username."
		}
		return "Editor access updated for @" + name + "."
	}
	names := make([]string, 0, len(entries))
	for _, entry := range entries {
		role := "Editor"
		if entry.Owner {
			role = "Owner"
		}
		names = append(names, "@"+entry.Name+" · "+role)
	}
	return fmt.Sprintf("Account %d · %d pages\n%s\n\n", id, len(names), strings.Join(names, "\n")) + "Open Personalise to design your public page. Owners can invite an editor with /grant @page @editor or remove access with /revoke @page @editor. Use /revoke @page all to remove every editor."
}

func (s *Store) PublicPage(ctx context.Context, name string) (int64, *domain.PersonalPage) {
	var p *domain.PersonalPage
	var id int64
	err := s.pool.QueryRow(ctx, `SELECT c.owner_peer_id,p.page FROM collectible_usernames c
 LEFT JOIN personal_pages p ON p.asset_id=c.id AND p.owner_id=c.owner_peer_id
 JOIN users u ON u.id=c.owner_peer_id AND u.deleted_at IS NULL AND NOT u.is_bot
 WHERE c.username_lower=lower($1) AND c.status='owned' AND c.owner_peer_type='user'`, name).Scan(&id, &p)
	if err != nil || (p != nil && !p.Valid()) {
		return 0, nil
	}
	return id, p
}

func (s *Store) changePage(ctx context.Context, id int64, name string, p *domain.PersonalPage) error {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	var asset, owner int64
	err = tx.QueryRow(ctx, `SELECT c.id,c.owner_peer_id`+editorAccess+` AND c.username_lower=$2 FOR UPDATE OF c`, id, name).Scan(&asset, &owner)
	if err != nil {
		return err
	}
	if p == nil {
		_, err = tx.Exec(ctx, "DELETE FROM personal_pages WHERE asset_id=$1", asset)
	} else {
		if !p.Valid() {
			return ErrAccount
		}
		_, err = tx.Exec(ctx, `INSERT INTO personal_pages(asset_id,owner_id,page) VALUES($1,$2,$3)
  ON CONFLICT(asset_id) DO UPDATE SET page=excluded.page,owner_id=excluded.owner_id`, asset, owner, p)
	}
	if err != nil {
		return err
	}
	return tx.Commit(ctx)
}

func (s *Store) PersonaliseHandler(token string, frameURLs ...string) http.Handler {
	ancestors := appFrameOrigins(frameURLs)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("Referrer-Policy", "no-referrer")
		w.Header().Del("X-Frame-Options")
		w.Header().Set("Content-Security-Policy", "default-src 'none'; script-src 'unsafe-inline'; style-src 'unsafe-inline'; connect-src 'self'; base-uri 'none'; form-action 'none'; frame-ancestors "+ancestors)
		if r.Method == "GET" {
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			if r.URL.Query().Has("lang") {
				clienttext.Serve(w, r)
				return
			}
			w.Write(bytes.Replace(studio, []byte("<script>"), append([]byte("<script>"), clienttext.Browser...), 1))
			return
		}
		var req struct {
			Init   string
			Action string
			Name   string
			Page   *domain.PersonalPage
		}
		if json.NewDecoder(http.MaxBytesReader(w, r.Body, 32768)).Decode(&req) != nil {
			http.Error(w, "Invalid request", 400)
			return
		}
		id := verifiedUser(req.Init, token, time.Now())
		if id == 0 {
			http.Error(w, "Open @personalise to start a new session.", 401)
			return
		}
		switch req.Action {
		case "list":
		case "save", "remove":
			if req.Action == "remove" {
				req.Page = nil
			} else if req.Page == nil || !req.Page.Valid() {
				http.Error(w, "Add a title and a valid HTTPS address for each link.", 400)
				return
			}
			if s.changePage(r.Context(), id, req.Name, req.Page) != nil {
				http.Error(w, "Unable to edit this page. Check your access.", 403)
				return
			}
		default:
			http.Error(w, "Unknown action", 400)
			return
		}
		pages, err := s.pages(r.Context(), id)
		if err != nil {
			http.Error(w, "Unable to load pages.", 500)
			return
		}
		if len(pages) == 0 {
			http.Error(w, fmt.Sprintf("No editable usernames for account %d. Switch to the owner account or request editor access, then reopen Personalise.", id), 403)
			return
		}
		respond(w, 200, pages)
	})
}
