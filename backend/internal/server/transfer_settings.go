package server

import (
	"strconv"
	"time"

	"cloudpaste/backend/internal/transfer"
)

const defaultTransferSTUN = transfer.DefaultSTUN

func normalizeTransferSTUN(value string) (string, bool) {
	return transfer.NormalizeSTUN(value)
}

func validTransferSTUN(value string) bool {
	return transfer.ValidSTUN(value)
}

// 只暴露业务保护值；背压缓冲、票据强度和消息边界仍由协议固定保证。
func (a *App) transferSettingRange(key string) (int64, int64) {
	switch key {
	case "transfer_rate_mb":
		return 0, 10240
	case "transfer_max_relays":
		return 0, 1<<(strconv.IntSize-1) - 1
	case "transfer_folder_concurrency":
		return 1, transferFolderMaxConcurrency
	case "transfer_max_file_mb":
		return 1, 10240
	case "transfer_reconnect_minutes":
		return 0, 60
	case "transfer_lifetime_hours":
		return 0, 876000
	case "transfer_offer_timeout_minutes":
		return 0, 5256000
	case "transfer_max_rooms":
		return 1, 256
	case "transfer_max_rooms_per_owner":
		return 1, 32
	}
	return 0, 0
}

func (a *App) restoreTransferSettings() error {
	rows, err := a.db.Query("SELECT key,value FROM settings WHERE key IN ('transfer_rate_mb','transfer_max_relays','transfer_max_file_mb','transfer_folder_concurrency','transfer_reconnect_minutes','transfer_lifetime_hours','transfer_offer_timeout_minutes','transfer_max_rooms','transfer_max_rooms_per_owner','transfer_stun','transfer_enabled')")
	if err != nil {
		return err
	}
	defer rows.Close()
	values := map[string]string{}
	for rows.Next() {
		var key, value string
		if err := rows.Scan(&key, &value); err != nil {
			return err
		}
		values[key] = value
	}
	if err := rows.Err(); err != nil {
		return err
	}
	a.applyTransferSettings(values)
	return nil
}

func (a *App) applyTransferSettings(values map[string]string) {
	h := a.transfers
	h.mu.Lock()
	defer h.mu.Unlock()
	for key, raw := range values {
		if key == "transfer_enabled" {
			if raw == "true" || raw == "false" {
				h.enabled.Store(raw == "true")
			}
			continue
		}
		if key == "transfer_stun" {
			// 仅在新配对消息中下发，保存设置不触发已有连接重新协商。
			if normalized, valid := normalizeTransferSTUN(raw); valid {
				h.stun = normalized
			}
			continue
		}
		n, err := strconv.ParseInt(raw, 10, 64)
		minimum, maximum := a.transferSettingRange(key)
		if err != nil || n < minimum || n > maximum {
			continue
		}
		switch key {
		case "transfer_rate_mb":
			h.bytesPerSecond = n << 20
			h.nextByte = time.Time{}
		case "transfer_max_relays":
			h.maxRelays = int(n)
		case "transfer_folder_concurrency":
			h.folderConcurrency = int(n)
		case "transfer_max_file_mb":
			h.maxFile = n << 20
		case "transfer_reconnect_minutes":
			h.reconnect = time.Duration(n) * time.Minute
		case "transfer_lifetime_hours":
			h.lifetime = time.Duration(n) * time.Hour
		case "transfer_offer_timeout_minutes":
			h.offerTimeout = time.Duration(n) * time.Minute
		case "transfer_max_rooms":
			h.maxRooms = int(n)
		case "transfer_max_rooms_per_owner":
			h.maxRoomsPerOwner = int(n)
		}
	}
	h.dispatchFolderQueuesLocked()
}

func (a *App) transferSettingValues() map[string]string {
	h := a.transfers
	h.mu.Lock()
	defer h.mu.Unlock()
	return map[string]string{
		"transfer_enabled":               strconv.FormatBool(h.enabled.Load()),
		"transfer_stun":                  h.stun,
		"transfer_rate_mb":               strconv.FormatInt(h.bytesPerSecond>>20, 10),
		"transfer_max_relays":            strconv.Itoa(h.maxRelays),
		"transfer_folder_concurrency":    strconv.Itoa(h.folderConcurrency),
		"transfer_max_file_mb":           strconv.FormatInt(h.maxFile>>20, 10),
		"transfer_reconnect_minutes":     strconv.FormatInt(int64(h.reconnect/time.Minute), 10),
		"transfer_lifetime_hours":        strconv.FormatInt(int64(h.lifetime/time.Hour), 10),
		"transfer_offer_timeout_minutes": strconv.FormatInt(int64(h.offerTimeout/time.Minute), 10),
		"transfer_max_rooms":             strconv.Itoa(h.maxRooms),
		"transfer_max_rooms_per_owner":   strconv.Itoa(h.maxRoomsPerOwner),
	}
}
