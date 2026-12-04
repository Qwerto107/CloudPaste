package server

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
)

type setting struct {
	Key         string `json:"key"`
	Value       string `json:"value"`
	Type        string `json:"type"`
	Group       int    `json:"group_id"`
	Flags       int    `json:"flags"`
	Description string `json:"description"`
}

// 公开设置采用白名单；凭证、管理员密码和运行环境变量不会进入返回值。
var defaultSettings = []setting{
	{"audit_enabled", "false", "bool", 5, 0, "启用操作日志（默认关闭）"},
	{"audit_retention_days", "30", "number", 5, 0, "操作日志保留天数（1–3650，到期自动清理）"},
	{"audit_auth_enabled", "true", "bool", 5, 0, "记录账号认证日志"},
	{"audit_text_enabled", "true", "bool", 5, 0, "记录文本分享日志"},
	{"audit_file_enabled", "true", "bool", 5, 0, "记录文件分享日志"},
	{"audit_transfer_enabled", "true", "bool", 5, 0, "记录设备互传日志"},
	{"audit_storage_enabled", "true", "bool", 5, 0, "记录存储管理日志"},
	{"audit_keys_enabled", "true", "bool", 5, 0, "记录密钥管理日志"},
	{"audit_settings_enabled", "true", "bool", 5, 0, "记录系统设置日志"},
	{guestText, "false", "bool", 1, 0, "允许访客创建文本分享"},
	{guestUpload, "false", "bool", 1, 0, "允许访客上传文件"},
	{guestCreateTransfer, "false", "bool", 1, 0, "允许访客创建互传"},
	{guestJoinTransfer, "true", "bool", 1, 0, "允许访客加入互传"},
	{"proxy_sign_all", "true", "bool", 1, 2, "Go 后端始终验证下载票据"},
	{"proxy_sign_expires", "600", "number", 1, 2, "公开分享下载票据有效期（秒）"},
	{"max_upload_size", "10240", "number", 1, 0, "上传上限（MiB，最大 10 GiB）"},
	{"max_uploads", "16", "number", 1, 0, "普通文件上传并发（1–65535）"},
	{"max_downloads", "48", "number", 1, 0, "普通文件下载并发（1–65535）"},
	{"max_staged_size_mb", "20480", "number", 1, 0, "上传暂存总额度（MiB，不小于单文件上限）"},
	{"share_default_expiry_hours", "24", "number", 1, 0, "新分享默认有效期（小时，0 表示不过期）"},
	{"share_guest_max_expiry_hours", "0", "number", 1, 0, "访客分享最大有效期（小时，0 表示不限）"},
	{"share_apikey_max_expiry_hours", "0", "number", 1, 0, "API Key 分享最大有效期（小时，0 表示不限）"},
	{"share_admin_max_expiry_hours", "0", "number", 1, 0, "管理员分享最大有效期（小时，0 表示不限）"},
	{"share_auto_cleanup_enabled", "false", "bool", 1, 0, "自动清理过期分享（默认关闭，超过保留天数后清理记录与对应文件）"},
	{"share_expired_retention_days", "180", "number", 1, 0, "过期分享保留天数（0–3650，默认 180 天）"},
	{"preview_max_text_kb", "512", "number", 2, 0, "文本文件预览上限（KiB，16–2048）"},
	{"preview_text_types", "txt,md,markdown,json,xml,csv,log,yaml,yml,html,css,js,go,rs,py,toml", "text", 2, 0, "文本预览扩展名（逗号分隔）"},
	{"preview_image_types", "jpg,jpeg,png,gif,webp,avif,bmp,svg", "text", 2, 0, "图片预览扩展名"},
	{"preview_video_types", "mp4,webm,ogv,mov", "text", 2, 0, "视频预览扩展名（浏览器原生播放）"},
	{"preview_audio_types", "mp3,wav,ogg,flac,m4a,aac,opus", "text", 2, 0, "音频预览扩展名（浏览器原生播放）"},
	{"preview_allow_external_images", "false", "bool", 2, 0, "允许 Markdown 加载站外图片（默认关闭）"},
	{"transfer_enabled", "true", "bool", 3, 0, "启用设备互传（关闭后已有连接继续传输）"},
	{"transfer_lifetime_hours", "6", "number", 3, 0, "设备互传连接最长持续时间（小时，0 表示不限）"},
	{"transfer_offer_timeout_minutes", "30", "number", 3, 0, "文件待接收超时时长（分钟，0 表示不限）"},
	{"transfer_rate_mb", "64", "number", 3, 0, "全站中继速率（MiB/s，0 表示不限速）"},
	{"transfer_max_relays", "64", "number", 3, 0, "中继总并发请求数（0 表示不限，分段下载各占一路）"},
	{"transfer_folder_concurrency", "16", "number", 3, 0, "文件夹默认并发数"},
	{"transfer_max_file_mb", "10240", "number", 3, 0, "互传单文件上限（MiB，最大 10 GiB）"},
	{"transfer_reconnect_minutes", "5", "number", 3, 0, "断线恢复保留时长（分钟，0–60，0 表示断线立即结束）"},
	{"transfer_max_rooms", "32", "number", 3, 0, "全站最大在线房间数（1–256，默认 32）"},
	{"transfer_max_rooms_per_owner", "5", "number", 3, 0, "单用户/单 IP 最大房间数（1–32，默认 5）"},
	{"transfer_stun", defaultTransferSTUN, "textarea", 3, 0, "STUN 服务器（每行一个，最多 5 个，留空停用）"},
	{"transfer_debug_logs", "false", "bool", 3, 0, "点对点调试日志（浏览器控制台，默认关闭）"},
	{"site_title", "CloudPaste", "text", 4, 0, "站点标题"},
	{"site_favicon_url", "", "text", 4, 0, "站点图标 URL"},
	{"site_footer_markdown", "", "textarea", 4, 0, "站点页脚"},
	{"site_custom_head", "", "textarea", 4, 0, "页面顶部 HTML（过滤脚本与事件属性）"},
	{"site_custom_body", "", "textarea", 4, 0, "页面底部 HTML（过滤脚本与事件属性）"},
	{"site_home_editor_enabled", "true", "bool", 4, 0, "显示文本编辑入口"},
	{"site_upload_page_enabled", "true", "bool", 4, 0, "显示文件上传入口"},
	{"site_github_enabled", "true", "bool", 4, 0, "显示 GitHub 链接"},
	{"site_github_url", "https://github.com/Qwerto107/CloudPaste", "text", 4, 0, "GitHub 地址"},
	{"site_announcement_enabled", "false", "bool", 4, 0, "启用公告"},
	{"site_announcement_default_open", "false", "bool", 4, 0, "默认显示公告内容"},
	{"site_announcement_content", "", "textarea", 4, 0, "公告内容"},
	{"password_attempts_per_minute", "10", "number", 6, 0, "密码与 API Key 验证次数"},
	{"transfer_create_per_minute", "30", "number", 6, 0, "创建互传次数"},
	{"transfer_join_per_minute", "30", "number", 6, 0, "加入互传次数"},
	{"transfer_relay_per_minute", "180", "number", 6, 0, "普通中继请求次数"},
	{"transfer_ws_connect_per_minute", "30", "number", 6, 0, "WebSocket 连接尝试次数"},
	{"transfer_ws_messages_per_minute", "240", "number", 6, 0, "普通 WebSocket 消息次数"},
	{"transfer_tool_per_minute", "240", "number", 6, 0, "下载工具请求次数"},
	{"transfer_folder_ws_messages_per_minute", "12000", "number", 6, 0, "文件夹内部消息次数"},
	{"transfer_folder_relay_per_minute", "12000", "number", 6, 0, "文件夹中继请求次数"},
}

// 进行中的上传持有开始时的上限；新请求读取当前设置快照。
func (a *App) maxUploadBytes() int64 {
	return a.runtimeLimits().MaxUploadBytes
}

func privateSetting(item setting) bool {
	return item.Group == 5 || item.Group == 6 || item.Key == "transfer_stun" ||
		item.Key == "max_downloads" || item.Key == "max_uploads" || item.Key == "max_staged_size_mb" ||
		item.Key == "share_auto_cleanup_enabled" || item.Key == "share_expired_retention_days"
}

func shareMaxExpirySettingKey(p *Principal) string {
	if p == nil || p.Guest {
		return "share_guest_max_expiry_hours"
	}
	if p.Admin {
		return "share_admin_max_expiry_hours"
	}
	return "share_apikey_max_expiry_hours"
}

func (a *App) shareMaxExpiryHours(r *http.Request) (int64, error) {
	key := shareMaxExpirySettingKey(principal(r))
	var value string
	err := a.db.QueryRowContext(r.Context(), "SELECT value FROM settings WHERE key=?", key).Scan(&value)
	if err == sql.ErrNoRows {
		return 0, nil
	}
	if err != nil {
		return 0, err
	}
	parsed, err := strconv.ParseInt(value, 10, 64)
	if err != nil || parsed <= 0 || parsed > 876000 {
		return 0, nil
	}
	return parsed, nil
}

func (a *App) validateShareExpiry(r *http.Request, expires *string, maxViews int) error {
	if err := validateExpiry(expires, maxViews); err != nil {
		return err
	}
	maxHours, err := a.shareMaxExpiryHours(r)
	if err != nil {
		return err
	}
	if maxHours <= 0 {
		return nil
	}
	if expires == nil || *expires == "" {
		return badRequest(fmt.Sprintf("当前身份分享最长有效期为 %d 小时，不能设为长期保留", maxHours))
	}
	parsed, err := time.Parse(time.RFC3339, *expires)
	if err != nil {
		return badRequest("expires_at 必须为 RFC3339 时间")
	}
	// 预留 1 分钟时钟与传输容差，避免前端恰好选择上限时因毫秒误差被拒绝。
	if parsed.After(time.Now().Add(time.Duration(maxHours)*time.Hour + time.Minute)) {
		return badRequest(fmt.Sprintf("分享有效期不能超过 %d 小时", maxHours))
	}
	return nil
}

func (a *App) defaultShareExpiry(r *http.Request) (*string, error) {
	hours := int64(24)
	var value string
	err := a.db.QueryRowContext(r.Context(), "SELECT value FROM settings WHERE key=?", "share_default_expiry_hours").Scan(&value)
	if err != nil && err != sql.ErrNoRows {
		return nil, err
	}
	if err == nil {
		parsed, e := strconv.ParseInt(value, 10, 64)
		if e == nil && parsed >= 0 && parsed <= 876000 {
			hours = parsed
		}
	}
	maxHours, err := a.shareMaxExpiryHours(r)
	if err != nil {
		return nil, err
	}
	if maxHours > 0 && (hours == 0 || hours > maxHours) {
		hours = maxHours
	}
	if hours == 0 {
		return nil, nil
	}
	expiry := time.Now().Add(time.Duration(hours) * time.Hour).UTC().Format(time.RFC3339)
	return &expiry, nil
}

func (a *App) registerSystem(mux *apiMux) {
	// 健康检查由程序和容器调用，不生成额外的管理员入口。
	mux.ServeMux.HandleFunc("GET /api/health", a.handle(func(w http.ResponseWriter, r *http.Request) error {
		if err := a.db.PingContext(r.Context()); err != nil {
			return err
		}
		a.write(w, 200, map[string]any{"status": "ok", "uploads": true, "readOnlyStorage": false}, "服务正常")
		return nil
	}))
	mux.ServeMux.HandleFunc("GET /api/public/settings", a.handle(a.settings))
	mux.HandleFunc("GET /api/admin/settings", a.protected(0, true, a.settings))
	mux.HandleFunc("PUT /api/admin/settings/group/{group}", a.protected(0, true, a.updateSettings))
	a.registerAdminStatus(mux)
}
func (a *App) loadSettings(r *http.Request) ([]setting, error) {
	items := append([]setting(nil), defaultSettings...)
	rows, err := a.db.QueryContext(r.Context(), "SELECT key,value FROM settings")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	values := map[string]string{}
	for rows.Next() {
		var key, value string
		if err = rows.Scan(&key, &value); err != nil {
			return nil, err
		}
		values[key] = value
	}
	if err = rows.Err(); err != nil {
		return nil, err
	}
	transferValues := a.transferSettingValues()
	runtimeValues := a.runtimeSettingValues()
	for i := range items {
		if v, ok := values[items[i].Key]; ok && items[i].Flags != 2 {
			items[i].Value = v
		}
		if value, ok := runtimeValues[items[i].Key]; ok {
			items[i].Value = value
		}
		if value, ok := transferValues[items[i].Key]; ok {
			items[i].Value = value
		}

	}
	return items, nil
}
func (a *App) settings(w http.ResponseWriter, r *http.Request) error {
	items, err := a.loadSettings(r)
	if err != nil {
		return err
	}
	group := r.URL.Query().Get("group")
	if group != "" {
		id, err := strconv.Atoi(group)
		if err != nil || id < 1 || id > 6 {
			return badRequest("分组编号无效")
		}
		if (id == 5 || id == 6) && !adminRequest(r) {
			return forbidden()
		}
		filtered := []setting{}
		for _, s := range items {
			if s.Group == id {
				if privateSetting(s) && !adminRequest(r) {
					continue
				}
				filtered = append(filtered, s)
			}
		}
		a.write(w, 200, filtered, "获取设置成功")
		return nil
	}
	groups := map[int][]setting{2: {}}
	for _, s := range items {
		// 日志规则及 STUN 配置不在公开设置中披露；配对后通过信令下发 STUN。
		if !adminRequest(r) && privateSetting(s) {
			continue
		}
		groups[s.Group] = append(groups[s.Group], s)
	}
	a.write(w, 200, groups, "获取设置成功")
	return nil
}
func (a *App) updateSettings(w http.ResponseWriter, r *http.Request) error {
	group, err := strconv.Atoi(r.PathValue("group"))
	if err != nil || group < 1 || group > 6 {
		return badRequest("分组编号无效")
	}
	var body map[string]json.RawMessage
	if err = decode(w, r, &body); err != nil {
		return err
	}
	values := map[string]string{}
	for key, raw := range body {
		var definition *setting
		for i := range defaultSettings {
			if defaultSettings[i].Key == key {
				definition = &defaultSettings[i]
				break
			}
		}
		if definition == nil || definition.Group != group || definition.Flags == 2 {
			return badRequest("包含未知、只读或不属于此分组的设置")
		}
		var value string
		if json.Unmarshal(raw, &value) != nil {
			if definition.Type == "bool" {
				var flag bool
				if json.Unmarshal(raw, &flag) != nil {
					return badRequest("布尔值无效")
				}
				value = strconv.FormatBool(flag)
			} else if definition.Type == "number" {
				// 浏览器数字输入会提交 JSON 数字；同时兼容旧客户端的字符串值。
				var number json.Number
				if json.Unmarshal(raw, &number) != nil {
					return badRequest("数值无效")
				}
				value = number.String()
			} else {
				return badRequest("设置值必须为字符串")
			}
		}
		if len(value) > 65536 {
			return badRequest("设置值过长")
		}
		if key == "transfer_stun" {
			normalized, valid := normalizeTransferSTUN(value)
			if !valid {
				return badRequest("STUN 地址每行一个，最多 5 个；格式为 stun:主机:端口，端口范围 1–65535；留空停用")
			}
			value = normalized
		}
		if definition.Type == "bool" && value != "true" && value != "false" {
			return badRequest("布尔值必须为 true 或 false")
		}
		// 导航链接只接受网页地址，不能通过配置注入脚本协议或携带登录凭据。
		if key == "site_github_url" && value != "" {
			u, err := url.Parse(value)
			if err != nil || (u.Scheme != "https" && u.Scheme != "http") || u.Hostname() == "" || u.User != nil || strings.ContainsAny(value, "\r\n\t") || len(value) > 2048 {
				return badRequest("GitHub 地址必须为有效的 HTTP 或 HTTPS 链接")
			}
		}
		if definition.Type == "number" {
			number, err := strconv.ParseInt(value, 10, 64)
			minimum, maximum := int64(0), int64(876000)
			if low, high, ok := runtimeSettingRange(key); ok {
				minimum, maximum = low, high
			}
			if key == "preview_max_text_kb" {
				minimum, maximum = 16, 2048
			}
			if key == "audit_retention_days" {
				minimum, maximum = 1, 3650
			}
			if key == "share_expired_retention_days" {
				minimum, maximum = 0, 3650
			}
			if definition.Group == 3 {
				minimum, maximum = a.transferSettingRange(key)
			}
			if err != nil || number < minimum || number > maximum {
				return badRequest("数值超出允许范围")
			}
		}
		if strings.HasPrefix(key, "preview_") && strings.HasSuffix(key, "_types") {
			if len(value) > 2048 {
				return badRequest("扩展名列表过长")
			}
			for _, extension := range strings.Split(value, ",") {
				for _, char := range strings.TrimSpace(extension) {
					if !(char >= 'a' && char <= 'z' || char >= 'A' && char <= 'Z' || char >= '0' && char <= '9') {
						return badRequest("扩展名只允许字母和数字")
					}
				}
			}
		}
		values[key] = value
	}
	// 请求解码与响应写入不占用全局写锁；只序列化提交及运行时限制更新。
	changes := map[string]any{}
	err = func() error {
		a.mutationMu.Lock()
		defer a.mutationMu.Unlock()
		limits := a.updatedRuntimeLimits(values)
		if limits.MaxStagedBytes < limits.MaxUploadBytes {
			return badRequest("上传暂存总额度不能小于单文件上传上限")
		}
		tx, err := a.db.BeginTx(r.Context(), nil)
		if err != nil {
			return err
		}
		defer tx.Rollback()
		for key, value := range values {
			var previous string
			err := tx.QueryRowContext(r.Context(), "SELECT value FROM settings WHERE key=?", key).Scan(&previous)
			if err != nil && err != sql.ErrNoRows {
				return err
			}
			if err == sql.ErrNoRows {
				for _, definition := range defaultSettings {
					if definition.Key == key {
						previous = definition.Value
						break
					}
				}
			}
			if previous != value {
				changes[key] = map[string]string{"before": auditSettingValue(key, previous), "after": auditSettingValue(key, value)}
			}
			if _, err = tx.ExecContext(r.Context(), "INSERT INTO settings(key,value) VALUES(?,?) ON CONFLICT(key) DO UPDATE SET value=excluded.value", key, value); err != nil {
				return err
			}
		}
		if err = tx.Commit(); err != nil {
			return err
		}
		a.limits.Store(&limits)
		if group == 3 {
			a.applyTransferSettings(values)
		}
		if a.audit != nil {
			a.audit.applySettings(values)
		}
		if a.cleaner != nil {
			a.cleaner.applySettings(values)
		}
		if value, ok := values["audit_retention_days"]; ok && a.audit != nil {
			days, _ := strconv.ParseInt(value, 10, 64)
			a.audit.days.Store(days)
			select {
			case a.audit.cleanup <- struct{}{}:
			default:
			}
		}
		return nil
	}()
	if err != nil {
		return err
	}
	setAuditDetails(r, changes)
	a.write(w, 200, map[string]any{"groupId": group, "updatedCount": len(values), "totalCount": len(values), "errors": []string{}, "success": true}, "设置已更新")
	return nil
}
