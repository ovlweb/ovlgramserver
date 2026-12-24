package main

import (
	"net/http"
	"strconv"
	"telesrv/internal/botvm"
)

func (s *server) hosting(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	db := s.read.pool
	if r.Method == "POST" {
		var req struct {
			Mode     string
			Bundle   string
			Run      bool   `json:"run"`
			CPU      int    `json:"cpu"`
			RAM      int    `json:"ram"`
			Approval *bool  `json:"approval"`
			ID       int64  `json:"id"`
			State    string `json:"state"`
			Quota    int    `json:"quota"`
		}
		if !decodeAction(w, r, &req) {
			return
		}
		var err error
		if req.Mode != "" {
			switch req.Mode {
			case "inherit", "all", "off", "closed", "request":
				_, err = db.Exec(ctx, "UPDATE hosting_policy SET frozen_mode=CASE WHEN $1='closed' AND bundle_mode<>'closed' THEN bundle_mode ELSE frozen_mode END,bundle_mode=$1", req.Mode)
			default:
				writeAPIError(w, 400, "Invalid deployment policy.")
				return
			}
		} else if req.Approval != nil {
			_, err = db.Exec(ctx, "UPDATE hosting_policy SET approval=$1", *req.Approval)
		} else {
			if req.CPU < 1 || req.CPU > 5 || req.RAM < 320 || req.RAM > 768 || req.ID <= 0 || req.Quota < 1 || req.Quota > 1024 || (req.State != "allowed" && req.State != "blocked" && req.State != "pending") {
				writeAPIError(w, 400, "Invalid user, decision or quota.")
				return
			}
			tag, e := db.Exec(ctx, `INSERT INTO hosting_access(user_id,state,quota_mb,run_code,cpu_seconds,ram_mb,bundle_state) SELECT id,$2,$3,$4,$5,$6,coalesce(nullif($7,''),'request') FROM users WHERE id=$1 AND NOT is_bot AND deleted_at IS NULL
 ON CONFLICT(user_id) DO UPDATE SET state=excluded.state,quota_mb=excluded.quota_mb,run_code=excluded.run_code,cpu_seconds=excluded.cpu_seconds,ram_mb=excluded.ram_mb,bundle_state=CASE WHEN $7='' THEN hosting_access.bundle_state ELSE excluded.bundle_state END`, req.ID, req.State, req.Quota, req.Run, req.CPU, req.RAM, req.Bundle)
			if e != nil || tag.RowsAffected() != 1 {
				writeAPIError(w, 400, "Could not save hosting access.")
				return
			}
		}
		if err != nil {
			writeAPIError(w, 500, "Could not save approval mode.")
			return
		}
		writeJSON(w, 200, map[string]bool{"ok": true})
		return
	}
	offset, _ := strconv.Atoi(r.URL.Query().Get("offset"))
	if offset < 0 {
		offset = 0
	}
	var approval bool
	var mode string
	if err := db.QueryRow(ctx, "SELECT approval,bundle_mode FROM hosting_policy").Scan(&approval, &mode); err != nil {
		writeAPIError(w, 500, "Hosting settings unavailable.")
		return
	}
	rows, e := db.Query(ctx, `SELECT u.id,coalesce(nullif(u.username,''),u.first_name,''),CASE WHEN NOT $1 AND a.state IS DISTINCT FROM 'blocked' THEN 'allowed' ELSE a.state END,coalesce(a.quota_mb,4),coalesce(a.run_code,(SELECT bundle_mode='all' FROM hosting_policy)),coalesce(a.bundle_state,'request'),coalesce(a.cpu_seconds,2),coalesce(a.ram_mb,384),coalesce((SELECT sum(used_bytes) FROM hosted_bots WHERE owner_id=u.id AND bundled),0)
 FROM users u LEFT JOIN hosting_access a ON a.user_id=u.id WHERE u.deleted_at IS NULL AND NOT u.is_bot AND (NOT $1 OR a.user_id IS NOT NULL)
 AND ($2='' OR u.id::text=$2 OR u.username ILIKE '%'||$2||'%' OR u.first_name ILIKE '%'||$2||'%')
 ORDER BY (a.state='pending' OR a.bundle_state='pending') DESC NULLS LAST,u.id LIMIT 51 OFFSET $3`, approval, r.URL.Query().Get("q"), offset)
	if e != nil {
		writeAPIError(w, 500, "Cannot list serverless users.")
		return
	}
	defer rows.Close()
	list := []map[string]any{}
	for rows.Next() {
		var id, used int64
		var name, state, bundle string
		var limit, cpu, ram int
		var run bool
		if rows.Scan(&id, &name, &state, &limit, &run, &bundle, &cpu, &ram, &used) != nil {
			writeAPIError(w, 500, "Cannot load hosting row.")
			return
		}
		list = append(list, map[string]any{"id": id, "bundle": bundle, "name": name, "state": state, "quota": limit, "used": used, "run": run, "cpu": cpu, "ram": ram})
	}
	if rows.Err() != nil {
		writeAPIError(w, 500, "Could not load hosting users.")
		return
	}
	writeJSON(w, 200, map[string]any{"mode": mode, "runtime": botvm.Detect("data/botvm"), "approval": approval, "users": list[:min(50, len(list))], "more": len(list) > 50})
}
