import { reactive } from "vue";
import { request } from "./api.js";

export const settings = reactive({
  guest_text_share_enabled: "false",
  guest_file_upload_enabled: "false",
  guest_transfer_create_enabled: "false",
  guest_transfer_join_enabled: "true",
  site_title: "CloudPaste",
  site_home_editor_enabled: "true",
  site_upload_page_enabled: "true",
  site_github_enabled: "true",
  site_github_url: "https://github.com/Qwerto107/CloudPaste",
  site_announcement_default_open: "false",
  share_default_expiry_hours: "24",
  share_guest_max_expiry_hours: "0",
  share_apikey_max_expiry_hours: "0",
  share_admin_max_expiry_hours: "0",
  preview_max_text_kb: "512",
  max_upload_size: "10240",
  transfer_debug_logs: "false",
  transfer_enabled: "true",
});
let pending;
export function loadSettings(force = false) {
  if (!pending || force)
    pending = request("/public/settings", { public: true })
      .then((groups) => {
        for (const items of Object.values(groups || {}))
          for (const item of items) settings[item.key] = item.value;
        return settings;
      })
      .catch(() => settings);
  return pending;
}
