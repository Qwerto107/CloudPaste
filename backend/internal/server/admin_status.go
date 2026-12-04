package server

import (
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"time"
)

func (a *App) registerAdminStatus(mux *apiMux) {
	mux.HandleFunc("GET /api/admin/transfer/status", a.protected(0, true, a.adminTransferStatus))
	mux.HandleFunc("DELETE /api/admin/transfer/rooms/{id}", a.protected(0, true, a.adminDisconnectTransferRoom))
	mux.HandleFunc("GET /api/admin/runtime/status", a.protected(0, true, a.adminRuntimeStatus))
	mux.HandleFunc("POST /api/admin/shares/cleanup", a.protected(0, true, a.adminRunShareCleanup))
	mux.HandleFunc("POST /api/admin/sessions/revoke-others", a.protected(0, true, a.adminRevokeOtherSessions))
}

type adminTransferMemberStatus struct {
	Name           string  `json:"name"`
	IP             string  `json:"ip"`
	Connected      bool    `json:"connected"`
	DisconnectedAt *string `json:"disconnected_at"`
}

type adminTransferRoomStatus struct {
	ID          string                      `json:"id"`
	State       string                      `json:"state"`
	RelayOnly   bool                        `json:"relay_only"`
	CreatedAt   string                      `json:"created_at"`
	ExpiresAt   any                         `json:"expires_at"`
	ActiveFiles int                         `json:"active_files"`
	Members     []adminTransferMemberStatus `json:"members"`
}

func (a *App) adminTransferStatus(w http.ResponseWriter, r *http.Request) error {
	h := a.transfers
	h.mu.Lock()
	rooms := make([]adminTransferRoomStatus, 0, len(h.rooms))
	pairedCount, waitingCount, reconnectingCount := 0, 0, 0
	for _, room := range h.rooms {
		state := "waiting"
		if room.paired {
			reconnecting := false
			for _, m := range room.members {
				if m != nil && !m.connected {
					reconnecting = true
					break
				}
			}
			if reconnecting {
				state = "reconnecting"
				reconnectingCount++
			} else {
				state = "paired"
				pairedCount++
			}
		} else {
			waitingCount++
		}
		activeFiles := 0
		for _, f := range room.files {
			if f != nil && (f.state == "active" || f.state == "offered") {
				activeFiles++
			}
		}
		members := make([]adminTransferMemberStatus, 0, 2)
		for _, m := range room.members {
			if m == nil {
				continue
			}
			var disc *string
			if !m.disconnectedAt.IsZero() {
				s := m.disconnectedAt.UTC().Format(time.RFC3339)
				disc = &s
			}
			members = append(members, adminTransferMemberStatus{
				Name:           m.name,
				IP:             m.ip,
				Connected:      m.connected,
				DisconnectedAt: disc,
			})
		}
		rooms = append(rooms, adminTransferRoomStatus{
			ID:          room.id,
			State:       state,
			RelayOnly:   room.relayOnly,
			CreatedAt:   room.created.UTC().Format(time.RFC3339),
			ExpiresAt:   room.expiresAtJSON(),
			ActiveFiles: activeFiles,
			Members:     members,
		})
	}
	payload := map[string]any{
		"enabled":            h.enabled.Load(),
		"rooms_total":        len(h.rooms),
		"rooms_paired":       pairedCount,
		"rooms_waiting":      waitingCount,
		"rooms_reconnecting": reconnectingCount,
		"max_rooms":          h.maxRooms,
		"connections":        h.connectionCount,
		"max_connections":    h.maxConnectionsLocked(),
		"relays":             h.relays,
		"max_relays":         h.maxRelays,
		"rooms":              rooms,
	}
	h.mu.Unlock()
	slices.SortFunc(rooms, func(x, y adminTransferRoomStatus) int {
		if x.CreatedAt > y.CreatedAt {
			return -1
		}
		if x.CreatedAt < y.CreatedAt {
			return 1
		}
		return 0
	})
	a.write(w, 200, payload, "获取互传状态成功")
	return nil
}

func (a *App) adminDisconnectTransferRoom(w http.ResponseWriter, r *http.Request) error {
	id := r.PathValue("id")
	if id == "" {
		return badRequest("房间编号无效")
	}
	h := a.transfers
	h.mu.Lock()
	room := h.rooms[id]
	if room == nil {
		h.mu.Unlock()
		return notFound()
	}
	h.removeLocked(room)
	h.mu.Unlock()
	setAuditTarget(r, id)
	a.write(w, 200, map[string]any{"id": id}, "已强制断开互传连接")
	return nil
}

func fileSizeBytes(path string) int64 {
	if path == "" {
		return 0
	}
	info, err := os.Stat(path)
	if err != nil || info.IsDir() {
		return 0
	}
	return info.Size()
}

func (a *App) adminRuntimeStatus(w http.ResponseWriter, r *http.Request) error {
	limits := a.runtimeLimits()
	a.uploadMu.Lock()
	uploads, staged := a.uploadCount, a.rawReserved
	a.uploadMu.Unlock()
	a.downloadMu.Lock()
	downloads := a.downloadCount
	a.downloadMu.Unlock()

	textsActive, textsExpired := 0, 0
	if rows, err := a.db.QueryContext(r.Context(), "SELECT data FROM pastes"); err == nil {
		for rows.Next() {
			var raw string
			if rows.Scan(&raw) == nil {
				var p Paste
				if json.Unmarshal([]byte(raw), &p) == nil {
					if expired(p.ExpiresAt) || (p.MaxViews > 0 && p.Views >= p.MaxViews) {
						textsExpired++
					} else {
						textsActive++
					}
				}
			}
		}
		_ = rows.Close()
	}

	filesActive, filesExpired := 0, 0
	var filesTotalBytes int64
	if rows, err := a.db.QueryContext(r.Context(), "SELECT data FROM shares"); err == nil {
		for rows.Next() {
			var raw string
			if rows.Scan(&raw) == nil {
				var s Share
				if json.Unmarshal([]byte(raw), &s) == nil {
					filesTotalBytes += s.Size
					if expired(s.ExpiresAt) || (s.MaxViews > 0 && s.Views >= s.MaxViews) {
						filesExpired++
					} else {
						filesActive++
					}
				}
			}
		}
		_ = rows.Close()
	}

	now := time.Now()
	p := principal(r)
	type sessionItem struct {
		ID        string `json:"id"`
		IsCurrent bool   `json:"is_current"`
		CreatedAt string `json:"created_at"`
		ExpiresAt string `json:"expires_at"`
	}
	sessions := []sessionItem{}
	if rows, err := a.db.QueryContext(r.Context(), "SELECT token_hash, expires_at, created_at FROM sessions WHERE admin_id=? AND expires_at>? ORDER BY created_at DESC", p.ID, now.Unix()); err == nil {
		for rows.Next() {
			var hash string
			var expSec, createdNano int64
			if rows.Scan(&hash, &expSec, &createdNano) == nil {
				shortID := hash
				if len(shortID) > 8 {
					shortID = shortID[:8]
				}
				sessions = append(sessions, sessionItem{
					ID:        shortID,
					IsCurrent: hash == p.CredentialHash,
					CreatedAt: time.Unix(0, createdNano).UTC().Format(time.RFC3339),
					ExpiresAt: time.Unix(expSec, 0).UTC().Format(time.RFC3339),
				})
			}
		}
		_ = rows.Close()
	}

	dbSize := fileSizeBytes(filepath.Join(a.cfg.DataDir, "cloudpaste-go.db")) +
		fileSizeBytes(filepath.Join(a.cfg.DataDir, "cloudpaste-go.db-wal"))
	auditDBSize := fileSizeBytes(filepath.Join(a.cfg.DataDir, "audit-logs.db")) +
		fileSizeBytes(filepath.Join(a.cfg.DataDir, "audit-logs.db-wal"))
	freeBytes, totalBytes, diskOK := diskSpace(a.cfg.DataDir)

	var cleanupStatus map[string]any
	if a.cleaner != nil {
		cleanupStatus = a.cleaner.status()
	} else {
		cleanupStatus = map[string]any{
			"enabled":             false,
			"retention_days":      defaultShareExpiredRetentionDays,
			"last_run_at":         nil,
			"last_pastes_deleted": 0,
			"last_shares_deleted": 0,
		}
	}

	uptime := int64(0)
	var startedAt any
	if !a.startedAt.IsZero() {
		uptime = int64(now.Sub(a.startedAt) / time.Second)
		startedAt = a.startedAt.UTC().Format(time.RFC3339)
	}

	a.write(w, 200, map[string]any{
		"concurrency": map[string]any{
			"uploads":          uploads,
			"max_uploads":      limits.MaxUploads,
			"downloads":        downloads,
			"max_downloads":    limits.MaxDownloads,
			"staged_bytes":     staged,
			"max_staged_bytes": limits.MaxStagedBytes,
		},
		"shares": map[string]any{
			"texts_active":      textsActive,
			"texts_expired":     textsExpired,
			"files_active":      filesActive,
			"files_expired":     filesExpired,
			"files_total_bytes": filesTotalBytes,
		},
		"cleanup": cleanupStatus,
		"system": map[string]any{
			"uptime_seconds":       uptime,
			"started_at":           startedAt,
			"db_size_bytes":        dbSize,
			"audit_db_size_bytes":  auditDBSize,
			"data_dir_free_bytes":  freeBytes,
			"data_dir_total_bytes": totalBytes,
			"disk_available":       diskOK,
		},
		"sessions": map[string]any{
			"total": len(sessions),
			"items": sessions,
		},
	}, "获取运行状态成功")
	return nil
}

func (a *App) adminRunShareCleanup(w http.ResponseWriter, r *http.Request) error {
	if a.cleaner == nil {
		return badRequest("清理服务未初始化")
	}
	now := time.Now().UTC()
	pastesDeleted, sharesDeleted := a.cleaner.runManual(now)
	a.write(w, 200, map[string]any{
		"pastes_deleted": pastesDeleted,
		"shares_deleted": sharesDeleted,
		"ran_at":         now.Format(time.RFC3339),
	}, "过期分享清理完成")
	return nil
}

func (a *App) adminRevokeOtherSessions(w http.ResponseWriter, r *http.Request) error {
	p := principal(r)
	res, err := a.db.ExecContext(r.Context(), "DELETE FROM sessions WHERE admin_id=? AND token_hash<>?", p.ID, p.CredentialHash)
	if err != nil {
		return err
	}
	revoked, _ := res.RowsAffected()
	a.write(w, 200, map[string]any{"revoked": revoked}, "已下线其他设备会话")
	return nil
}
