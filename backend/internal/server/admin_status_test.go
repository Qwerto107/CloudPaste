package server

import (
	"testing"
	"time"
)

func TestAdminStatusEndpoints(t *testing.T) {
	f := newFixture(t)

	// 未登录访问管理状态接口返回 401
	f.request(t, "GET", "/api/admin/transfer/status", "", nil, nil, 401)
	f.request(t, "GET", "/api/admin/runtime/status", "", nil, nil, 401)

	// 创建一个互传房间，检查状态与强制断开
	created := dataMap(t, f.request(t, "POST", "/api/transfer/create", f.admin, map[string]any{"name": "HostPC"}, nil, 201))
	_ = created
	status := dataMap(t, f.request(t, "GET", "/api/admin/transfer/status", f.admin, nil, nil, 200))
	if status["rooms_total"].(float64) != 1 || status["rooms_waiting"].(float64) != 1 {
		t.Fatalf("期望 1 个等待中房间，实际 %+v", status)
	}
	rooms := status["rooms"].([]any)
	roomID := rooms[0].(map[string]any)["id"].(string)
	f.request(t, "DELETE", "/api/admin/transfer/rooms/"+roomID, f.admin, nil, nil, 200)
	after := dataMap(t, f.request(t, "GET", "/api/admin/transfer/status", f.admin, nil, nil, 200))
	if after["rooms_total"].(float64) != 0 {
		t.Fatalf("强制断开后房间数应为 0，实际 %v", after["rooms_total"])
	}

	// 创建一个过期文本（满足保留 0 天即清理）与一个有效文本，验证统计与手动清理
	f.request(t, "PUT", "/api/admin/settings/group/1", f.admin, map[string]any{"share_expired_retention_days": 0}, nil, 200)
	f.request(t, "POST", "/api/paste", f.admin, map[string]any{"content": "active-text"}, nil, 201)
	f.request(t, "POST", "/api/paste", f.admin, map[string]any{"content": "expired-text", "expires_at": time.Now().Add(-time.Hour).UTC().Format(time.RFC3339)}, nil, 201)

	rt := dataMap(t, f.request(t, "GET", "/api/admin/runtime/status", f.admin, nil, nil, 200))
	shares := rt["shares"].(map[string]any)
	if shares["texts_active"].(float64) != 1 || shares["texts_expired"].(float64) != 1 {
		t.Fatalf("期望有效文本 1、过期文本 1，实际 %+v", shares)
	}
	cleaned := dataMap(t, f.request(t, "POST", "/api/admin/shares/cleanup", f.admin, nil, nil, 200))
	if cleaned["pastes_deleted"].(float64) != 1 {
		t.Fatalf("手动清理应删除 1 条过期文本，实际 %+v", cleaned)
	}

	// 插入第二条管理员会话并测试一键下线其他设备
	var adminID string
	if err := f.app.db.QueryRow("SELECT id FROM admins LIMIT 1").Scan(&adminID); err != nil {
		t.Fatal(err)
	}
	if _, err := f.app.db.Exec("INSERT INTO sessions VALUES(?,?,?,?)", secretHash("other-token"), adminID, time.Now().Add(time.Hour).Unix(), time.Now().UnixNano()); err != nil {
		t.Fatal(err)
	}
	revoked := dataMap(t, f.request(t, "POST", "/api/admin/sessions/revoke-others", f.admin, nil, nil, 200))
	if revoked["revoked"].(float64) < 1 {
		t.Fatalf("应至少下线 1 条其他会话，实际 %+v", revoked)
	}
}
