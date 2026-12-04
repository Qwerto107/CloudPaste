<script setup>
import { onBeforeUnmount, onMounted, ref } from "vue";
import { useRouter } from "vue-router";
import { request } from "../api.js";
import { formatFileSize } from "../file-display.js";
import { session, clearSession } from "../session.js";
import { useConfirmation } from "../ui/confirm.js";
import { useNotify } from "../ui/notify.js";
import Icon from "../Icon.vue";

defineProps({
  permissions: { type: Array, required: true },
  busy: { type: Boolean, default: false },
});

const emit = defineEmits(["update:busy", "error"]);
const router = useRouter();
const confirmAction = useConfirmation();
const notify = useNotify();

const appVersion = typeof __APP_VERSION__ !== "undefined" ? __APP_VERSION__ : "";
const appCommit = typeof __APP_COMMIT__ !== "undefined" ? __APP_COMMIT__ : "";
const currentPassword = ref("");
const newPassword = ref("");
const newUsername = ref(session.name);

const runtime = ref(null);
const loadingRuntime = ref(false);
const revoking = ref(false);
let controller;

function formatUptime(seconds) {
  const s = Math.max(0, Number(seconds) || 0);
  const days = Math.floor(s / 86400);
  const hours = Math.floor((s % 86400) / 3600);
  const minutes = Math.floor((s % 3600) / 60);
  const parts = [];
  if (days > 0) parts.push(`${days} 天`);
  if (hours > 0 || days > 0) parts.push(`${hours} 小时`);
  parts.push(`${minutes} 分钟`);
  return parts.join(" ");
}

function formatTime(iso) {
  if (!iso) return "—";
  const date = new Date(iso);
  if (Number.isNaN(date.getTime())) return "—";
  return date.toLocaleString("zh-CN", {
    month: "2-digit",
    day: "2-digit",
    hour: "2-digit",
    minute: "2-digit",
    hour12: false,
  });
}

async function loadRuntime() {
  if (session.type !== "admin") return;
  loadingRuntime.value = true;
  controller?.abort();
  const active = (controller = new AbortController());
  try {
    runtime.value = await request("/admin/runtime/status", {
      signal: active.signal,
    });
  } catch (reason) {
    if (reason.name !== "AbortError") {
      notify("error", reason.message || "获取系统状态失败");
    }
  } finally {
    if (controller === active) loadingRuntime.value = false;
  }
}

async function revokeOthers() {
  if (revoking.value) return;
  const ok = await confirmAction(
    "确定下线除当前浏览器以外的所有管理员登录会话吗？",
    { title: "下线其他设备", positiveText: "确认下线" },
  );
  if (!ok) return;
  revoking.value = true;
  try {
    const res = await request("/admin/sessions/revoke-others", {
      method: "POST",
    });
    notify("success", `已下线 ${res.revoked} 个其他设备会话`);
    await loadRuntime();
  } catch (reason) {
    notify("error", reason.message || "操作失败");
  } finally {
    revoking.value = false;
  }
}

async function changePassword() {
  emit("update:busy", true);
  emit("error", "");
  try {
    await request("/admin/change-password", {
      method: "POST",
      body: {
        currentPassword: currentPassword.value,
        newPassword: newPassword.value,
        newUsername: newUsername.value,
      },
    });
    clearSession();
    await router.replace("/admin/login");
  } catch (reason) {
    emit("error", reason.message);
  } finally {
    emit("update:busy", false);
  }
}

onMounted(() => loadRuntime());
onBeforeUnmount(() => controller?.abort());
</script>

<template>
  <section class="panel management-editor account-panel">
    <div class="editor-heading">
      <h2>{{ session.name || "当前账号" }}</h2>
      <span class="muted small">{{
        session.type === "admin" ? "管理员" : "API Key 用户"
      }}</span>
    </div>
    <template v-if="session.type === 'admin'">
      <form class="account-form" @submit.prevent="changePassword">
        <label
          >账号<UiInput
            v-model="newUsername"
            required
            autocomplete="username" /></label
        ><label
          >当前密码<UiInput
            v-model="currentPassword"
            type="password"
            required
            autocomplete="current-password" /></label
        ><label
          >新密码<UiInput
            v-model="newPassword"
            type="password"
            minlength="6"
            maxlength="72"
            required
            aria-label="新密码"
            autocomplete="new-password" /></label
        ><small class="muted account-password-hint"
          >至少 6 个字符，最多 72 字节</small
        >
        <div>
          <UiButton class="primary" :disabled="busy"
            >更新账号并重新登录</UiButton
          >
        </div>
      </form>
    </template>
    <div v-else class="management-panel-body">
      <p>当前权限：</p>
      <ul>
        <li
          v-for="entry in permissions.filter(
            (entry) => (session.permissions & entry.bit) !== 0,
          )"
          :key="entry.bit"
        >
          {{ entry.label }}
        </li>
      </ul>
    </div>
  </section>

  <section
    v-if="session.type === 'admin'"
    class="panel system-overview-card"
    aria-label="系统运行概览与在线会话"
  >
    <div class="system-overview-head">
      <div>
        <h2>系统运行概览</h2>
        <p class="muted small">
          版本 v{{ appVersion || "dev"
          }}<template v-if="appCommit && appCommit !== 'unknown'">
            ({{ appCommit }})</template
          >
        </p>
      </div>
      <UiButton
        type="button"
        size="small"
        :disabled="loadingRuntime"
        @click="loadRuntime"
      >
        <Icon name="retry" />{{ loadingRuntime ? "刷新中…" : "刷新" }}
      </UiButton>
    </div>

    <div v-if="runtime" class="system-metrics-grid">
      <div class="system-metric">
        <span class="muted small">服务运行时长</span>
        <strong>{{ formatUptime(runtime.system.uptime_seconds) }}</strong>
        <span class="muted small"
          >启动于 {{ formatTime(runtime.system.started_at) }}</span
        >
      </div>
      <div class="system-metric">
        <span class="muted small">数据库体积</span>
        <strong>{{ formatFileSize(runtime.system.db_size_bytes) }}</strong>
        <span class="muted small"
          >日志库 {{ formatFileSize(runtime.system.audit_db_size_bytes) }}</span
        >
      </div>
      <div class="system-metric">
        <span class="muted small">数据目录剩余空间</span>
        <strong v-if="runtime.system.disk_available">{{
          formatFileSize(runtime.system.data_dir_free_bytes)
        }}</strong>
        <strong v-else>—</strong>
        <span v-if="runtime.system.disk_available" class="muted small"
          >总计 {{ formatFileSize(runtime.system.data_dir_total_bytes) }}</span
        >
      </div>
    </div>

    <div v-if="runtime" class="sessions-block">
      <div class="sessions-head">
        <h3>在线管理员会话（{{ runtime.sessions.total }}）</h3>
        <UiButton
          v-if="runtime.sessions.total > 1"
          type="button"
          size="small"
          class="danger"
          :disabled="revoking"
          @click="revokeOthers"
        >
          {{ revoking ? "处理中…" : "下线其他设备" }}
        </UiButton>
      </div>
      <ul class="sessions-list">
        <li
          v-for="item in runtime.sessions.items"
          :key="item.id"
          class="session-row"
        >
          <span class="session-id">
            <code>#{{ item.id }}</code>
            <span v-if="item.is_current" class="session-current-tag"
              >当前设备</span
            >
          </span>
          <span class="muted small"
            >登录：{{ formatTime(item.created_at) }} · 过期：{{
              formatTime(item.expires_at)
            }}</span
          >
        </li>
      </ul>
    </div>
  </section>
</template>

<style scoped>
.system-overview-card {
  margin-top: 16px;
  padding: 18px 20px;
  display: grid;
  gap: 16px;
}
.system-overview-head {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 12px;
}
.system-overview-head h2 {
  margin: 0;
  font-size: 15px;
}
.system-overview-head p {
  margin: 2px 0 0;
}
.system-metrics-grid {
  display: grid;
  grid-template-columns: repeat(auto-fit, minmax(170px, 1fr));
  gap: 10px;
}
.system-metric {
  padding: 12px 14px;
  border-radius: 10px;
  border: 1px solid var(--line);
  background: var(--surface-subtle, var(--surface));
  display: grid;
  gap: 4px;
}
.system-metric strong {
  font-size: 17px;
  font-variant-numeric: tabular-nums;
}
.sessions-block {
  display: grid;
  gap: 10px;
  padding-top: 12px;
  border-top: 1px solid var(--line);
}
.sessions-head {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 12px;
}
.sessions-head h3 {
  margin: 0;
  font-size: 14px;
}
.sessions-list {
  list-style: none;
  margin: 0;
  padding: 0;
  display: grid;
  gap: 8px;
}
.session-row {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 12px;
  flex-wrap: wrap;
  padding: 8px 12px;
  border-radius: 8px;
  border: 1px solid var(--line);
  font-size: 13px;
}
.session-id {
  display: flex;
  align-items: center;
  gap: 8px;
}
.session-current-tag {
  font-size: 11px;
  font-weight: 600;
  padding: 2px 7px;
  border-radius: 999px;
  background: color-mix(in srgb, var(--accent) 14%, transparent);
  color: var(--accent);
}
</style>

