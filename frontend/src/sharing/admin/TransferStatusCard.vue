<script setup>
import { computed, onBeforeUnmount, onMounted, ref } from "vue";
import { request } from "../api.js";
import { useConfirmation } from "../ui/confirm.js";
import { useNotify } from "../ui/notify.js";
import Icon from "../Icon.vue";

const confirmAction = useConfirmation();
const notify = useNotify();

const status = ref(null);
const loading = ref(false);
const error = ref("");
const disconnecting = ref("");
let timer;
let controller;

const activeTasks = computed(() =>
  (status.value?.rooms || []).reduce(
    (sum, room) => sum + (room.active_files || 0),
    0,
  ),
);

function roomStateLabel(state) {
  if (state === "paired") return "已配对";
  if (state === "reconnecting") return "断线保留";
  return "等待加入";
}

function formatTime(iso) {
  if (!iso) return "不限";
  const date = new Date(iso);
  if (Number.isNaN(date.getTime())) return "—";
  return date.toLocaleString("zh-CN", {
    month: "2-digit",
    day: "2-digit",
    hour: "2-digit",
    minute: "2-digit",
    second: "2-digit",
    hour12: false,
  });
}

async function load(silent = false) {
  if (!silent) loading.value = true;
  controller?.abort();
  const active = (controller = new AbortController());
  try {
    const data = await request("/admin/transfer/status", {
      signal: active.signal,
    });
    status.value = data;
    error.value = "";
  } catch (reason) {
    if (reason.name !== "AbortError") {
      error.value = reason.message || "获取互传状态失败";
    }
  } finally {
    if (controller === active) loading.value = false;
  }
}

async function disconnect(room) {
  if (disconnecting.value) return;
  const names = (room.members || []).map((m) => m.name).filter(Boolean).join(" / ");
  const ok = await confirmAction(
    `确定强制断开此互传连接吗？${names ? `（${names}）` : ""}正在进行中的传输会立即中止。`,
    { title: "强制断开互传连接", positiveText: "确认断开" },
  );
  if (!ok) return;
  disconnecting.value = room.id;
  try {
    await request(`/admin/transfer/rooms/${encodeURIComponent(room.id)}`, {
      method: "DELETE",
    });
    notify("success", "已强制断开该互传连接");
    await load(true);
  } catch (reason) {
    notify("error", reason.message || "断开失败");
  } finally {
    disconnecting.value = "";
  }
}

onMounted(() => {
  load();
  timer = setInterval(() => {
    if (!document.hidden) load(true);
  }, 10000);
});

onBeforeUnmount(() => {
  clearInterval(timer);
  controller?.abort();
});
</script>

<template>
  <section class="panel admin-status-card" aria-label="设备互传实时状态">
    <header class="admin-status-head">
      <div class="admin-status-title">
        <span class="settings-card-icon"><Icon name="transfer" /></span>
        <div>
          <h2>
            实时互传状态
            <span
              v-if="status"
              class="admin-status-pill"
              :class="status.enabled ? 'is-ok' : 'is-off'"
              >{{ status.enabled ? "运行中" : "已停用" }}</span
            >
          </h2>
          <p class="muted small">每 10 秒自动刷新，可查看当前在线房间并强制断开异常连接</p>
        </div>
      </div>
      <UiButton type="button" size="small" :disabled="loading" @click="load()">
        <Icon name="retry" />{{ loading ? "刷新中…" : "刷新" }}
      </UiButton>
    </header>

    <p v-if="error" class="error small" role="alert">{{ error }}</p>

    <div v-if="status" class="admin-status-grid">
      <div class="admin-metric">
        <span class="admin-metric-label">在线房间</span>
        <strong class="admin-metric-value"
          >{{ status.rooms_total }} <small>/ {{ status.max_rooms }}</small></strong
        >
        <span class="admin-metric-sub"
          >已配对 {{ status.rooms_paired }} · 等待 {{ status.rooms_waiting }} · 保留
          {{ status.rooms_reconnecting }}</span
        >
      </div>
      <div class="admin-metric">
        <span class="admin-metric-label">在线设备（WS）</span>
        <strong class="admin-metric-value"
          >{{ status.connections }}
          <small>/ {{ status.max_connections }}</small></strong
        >
        <span class="admin-metric-sub">当前活跃 WebSocket 连接</span>
      </div>
      <div class="admin-metric">
        <span class="admin-metric-label">活跃中继路数</span>
        <strong class="admin-metric-value"
          >{{ status.relays }}
          <small>/ {{ status.max_relays || "不限" }}</small></strong
        >
        <span class="admin-metric-sub">分段下载每路各占 1 个名额</span>
      </div>
      <div class="admin-metric">
        <span class="admin-metric-label">进行中文件任务</span>
        <strong class="admin-metric-value">{{ activeTasks }}</strong>
        <span class="admin-metric-sub">待接收与传输中文件总数</span>
      </div>
    </div>

    <div v-if="status" class="admin-rooms-wrap">
      <div v-if="!status.rooms?.length" class="admin-rooms-empty muted small">
        当前没有在线互传房间
      </div>
      <ul v-else class="admin-rooms-list">
        <li v-for="room in status.rooms" :key="room.id" class="admin-room-row">
          <div class="admin-room-main">
            <div class="admin-room-top">
              <span
                class="admin-room-state"
                :class="'state-' + room.state"
                >{{ roomStateLabel(room.state) }}</span
              >
              <span v-if="room.relay_only" class="admin-room-tag">仅中继</span>
              <span class="admin-room-peers">
                <template v-for="(member, idx) in room.members" :key="idx">
                  <span v-if="idx > 0" class="muted"> ⇄ </span>
                  <span :class="{ 'is-offline': !member.connected }">
                    {{ member.name || "未命名设备" }}
                    <small v-if="member.ip" class="muted">({{ member.ip }})</small>
                  </span>
                </template>
              </span>
            </div>
            <div class="admin-room-meta muted small">
              <span>创建：{{ formatTime(room.created_at) }}</span>
              <span>到期：{{ formatTime(room.expires_at) }}</span>
              <span v-if="room.active_files > 0"
                >活跃任务：{{ room.active_files }}</span
              >
            </div>
          </div>
          <UiButton
            type="button"
            size="small"
            class="danger"
            :disabled="disconnecting === room.id"
            @click="disconnect(room)"
          >
            {{ disconnecting === room.id ? "断开中…" : "断开" }}
          </UiButton>
        </li>
      </ul>
    </div>
  </section>
</template>

<style scoped>
.admin-status-card {
  margin-bottom: 16px;
  padding: 18px 20px;
  display: grid;
  gap: 14px;
}
.admin-status-head {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 12px;
  flex-wrap: wrap;
}
.admin-status-title {
  display: flex;
  align-items: center;
  gap: 12px;
}
.admin-status-title h2 {
  margin: 0;
  font-size: 15px;
  display: flex;
  align-items: center;
  gap: 8px;
}
.admin-status-title p {
  margin: 2px 0 0;
}
.admin-status-pill {
  font-size: 11px;
  font-weight: 600;
  padding: 2px 8px;
  border-radius: 999px;
}
.admin-status-pill.is-ok {
  background: color-mix(in srgb, var(--accent) 14%, transparent);
  color: var(--accent);
}
.admin-status-pill.is-off {
  background: color-mix(in srgb, var(--muted) 16%, transparent);
  color: var(--muted);
}
.admin-status-grid {
  display: grid;
  grid-template-columns: repeat(auto-fit, minmax(170px, 1fr));
  gap: 10px;
}
.admin-metric {
  padding: 12px 14px;
  border-radius: 10px;
  border: 1px solid var(--line);
  background: var(--surface-subtle, var(--surface));
  display: grid;
  gap: 4px;
}
.admin-metric-label {
  font-size: 12px;
  color: var(--muted);
}
.admin-metric-value {
  font-size: 20px;
  font-weight: 700;
  font-variant-numeric: tabular-nums;
  line-height: 1.2;
}
.admin-metric-value small {
  font-size: 13px;
  font-weight: 500;
  color: var(--muted);
}
.admin-metric-sub {
  font-size: 11px;
  color: var(--muted);
}
.admin-rooms-empty {
  padding: 10px 12px;
  border-radius: 8px;
  border: 1px dashed var(--line);
  text-align: center;
}
.admin-rooms-list {
  list-style: none;
  margin: 0;
  padding: 0;
  display: grid;
  gap: 8px;
}
.admin-room-row {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 12px;
  padding: 10px 12px;
  border-radius: 10px;
  border: 1px solid var(--line);
  background: var(--surface);
}
.admin-room-main {
  min-width: 0;
  display: grid;
  gap: 4px;
}
.admin-room-top {
  display: flex;
  align-items: center;
  flex-wrap: wrap;
  gap: 6px;
  font-size: 13px;
}
.admin-room-state {
  font-size: 11px;
  font-weight: 600;
  padding: 2px 7px;
  border-radius: 6px;
}
.admin-room-state.state-paired {
  background: color-mix(in srgb, var(--accent) 14%, transparent);
  color: var(--accent);
}
.admin-room-state.state-waiting {
  background: color-mix(in srgb, #f59e0b 15%, transparent);
  color: #d97706;
}
.admin-room-state.state-reconnecting {
  background: color-mix(in srgb, #ef4444 14%, transparent);
  color: #dc2626;
}
.admin-room-tag {
  font-size: 11px;
  padding: 1px 6px;
  border-radius: 6px;
  border: 1px solid var(--line);
  color: var(--muted);
}
.admin-room-peers .is-offline {
  opacity: 0.55;
  text-decoration: line-through;
}
.admin-room-meta {
  display: flex;
  flex-wrap: wrap;
  gap: 12px;
  font-variant-numeric: tabular-nums;
}
</style>
