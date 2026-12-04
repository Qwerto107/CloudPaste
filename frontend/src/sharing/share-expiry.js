export const expiryPresets = [
  [1, "1 小时"],
  [3, "3 小时"],
  [12, "12 小时"],
  [24, "1 天"],
  [72, "3 天"],
  [120, "5 天"],
  [168, "7 天"],
  [336, "14 天"],
  [720, "30 天"],
  [0, "长期"],
];

export function shareMaxExpiryHours(sessionType, settings) {
  const key =
    sessionType === "admin"
      ? "share_admin_max_expiry_hours"
      : sessionType === "apikey"
        ? "share_apikey_max_expiry_hours"
        : "share_guest_max_expiry_hours";
  const value = Number(settings?.[key] ?? 0);
  return Number.isFinite(value) && value > 0 ? value : 0;
}

export function clampShareDefaultHours(defaultHours, maxHours) {
  const fallback =
    Number.isFinite(defaultHours) && defaultHours >= 0 ? defaultHours : 24;
  if (maxHours > 0 && (fallback === 0 || fallback > maxHours)) return maxHours;
  return fallback;
}

export function formatExpiryLimit(hours) {
  if (!hours || hours <= 0) return "不限";
  if (hours % 8760 === 0) return `${hours / 8760} 年`;
  if (hours % 720 === 0) return `${hours / 720} 个月`;
  if (hours % 24 === 0) return `${hours / 24} 天`;
  return `${hours} 小时`;
}

export function shareSettingsSummary(hours, password, maxViews) {
  const expiry =
    expiryPresets.find(([value]) => value === hours)?.[1] || "自定义有效期";
  return [
    expiry,
    password ? "密码保护" : "无密码",
    maxViews > 0 ? `限 ${maxViews} 次` : "不限次数",
  ].join(" · ");
}
