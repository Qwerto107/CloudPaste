<script setup>
import { onBeforeUnmount, onMounted, ref } from "vue";
import { request } from "../api.js";
import { formatFileSize } from "../file-display.js";
import { useConfirmation } from "../ui/confirm.js";
import { useNotify } from "../ui/notify.js";
import Icon from "../Icon.vue";

const confirmAction = useConfirmation();
const notify = useNotify();

const status = ref(null);
const loading = ref(false);
const cleaning = ref(false);
const error = ref("");
let controller;

function formatTime(iso) {
  if (!iso) return "尚未执行";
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
    status.value = await request("/admin/runtime/status", {
      signal: active.signal,
    });
    error.value = "";
  } catch (reason) {
    if (reason.name !== "AbortError") {
      error.value = reason.message || "获取运行状态失败";
    }
  } finally {
    if (controller === active) loading.value = false;
  }
}

async function runCleanup() {
  if (cleaning.value) return;
  const days = status.value?.cleanup?.retention_days ?? 180;
  const ok = await confirmAction(
    `将立即按当前保留天数（${days} 天）清理已过期的文本、文件记录及对应存储原件，删除后无法恢复。确认继续？`,
    { title: "立即清理过期分享", positiveText: "立即清理" },
  );
  if (!ok) return;
  cleaning.value = true;
  try {
    const res = await request("/admin/shares/cleanup", { method: "POST" });
    notify(
      "success",
      `清理完成：删除 ${res.pastes_deleted} 条文本、${res.shares_deleted} 个文件`,
    );
    await load(true);
  } catch (reason) {
    notify("error", reason.message || "清理失败");
  } finally {
    cleaning.value = false;
  }
}

onMounted(() => load());
onBeforeUnmount(() => controller?.abort());
</script>

<template>
  <section class="panel admin-status-card" aria-label="并发与分享运行状态">
    <header class="admin-status-head">
      <div class="admin-status-title">
        <span class="settings-card-icon"><Icon name="storage" /></span>
        <div>
          <h2>运行与分享概览</h2>
          <p class="muted small">当前上传/下载并发、暂存空间占用与过期分享统计</p>
        </div>
      </div>
      <div class="admin-status-actions">
        <UiButton
          type="button"
          size="small"
          :disabled="cleaning || loading"
          @click="runCleanup"
        >
          {{ cleaning ? "清理中…" : "立即清理过期分享" }}
        </UiButton>
        <UiButton type="button" size="small" :disabled="loading" @click="load()">
          <Icon name="retry" />{{ loading ? "刷新中…" : "刷新" }}
        </UiButton>
      </div>
    </header>

    <p v-if="error" class="error small" role="alert">{{ error }}</p>

    <div v-if="status" class="admin-status-grid">
      <div class="admin-metric">
        <span class="admin-metric-label">当前上传并发</span>
        <strong class="admin-metric-value"
          >{{ status.concurrency.uploads }}
          <small>/ {{ status.concurrency.max_uploads }}</small></strong
        >
        <span class="admin-metric-sub">正在写入服务器的文件数</span>
      </div>
      <div class="admin-metric">
        <span class="admin-metric-label">当前下载并发</span>
        <strong class="admin-metric-value"
          >{{ status.concurrency.downloads }}
          <small>/ {{ status.concurrency.max_downloads }}</small></strong
        >
        <span class="admin-metric-sub">正在传输中的下载请求数</span>
      </div>
      <div class="admin-metric">
        <span class="admin-metric-label">上传暂存占用</span>
        <strong class="admin-metric-value"
          >{{ formatFileSize(status.concurrency.staged_bytes) }}
          <small>/ {{ formatFileSize(status.concurrency.max_staged_bytes) }}</small></strong
        >
        <span class="admin-metric-sub">进行中上传预留的临时空间</span>
      </div>
      <div class="admin-metric">
        <span class="admin-metric-label">文本分享</span>
        <strong class="admin-metric-value"
          >{{ status.shares.texts_active }} <small>有效</small></strong
        >
        <span class="admin-metric-sub"
          >已过期 / 达次数上限：{{ status.shares.texts_expired }} 条</span
        >
      </div>
      <div class="admin-metric">
        <span class="admin-metric-label">文件分享</span>
        <strong class="admin-metric-value"
          >{{ status.shares.files_active }} <small>有效</small></strong
        >
        <span class="admin-metric-sub"
          >已过期 {{ status.shares.files_expired }} 个 · 总计
          {{ formatFileSize(status.shares.files_total_bytes) }}</span
        >
      </div>
      <div class="admin-metric">
        <span class="admin-metric-label">过期自动清理</span>
        <strong class="admin-metric-value">
          {{ status.cleanup.enabled ? "已开启" : "未开启" }}
          <small>保留 {{ status.cleanup.retention_days }} 天</small>
        </strong>
        <span class="admin-metric-sub"
          >上次执行：{{ formatTime(status.cleanup.last_run_at)
          }}<template v-if="status.cleanup.last_run_at">
            （清 {{ status.cleanup.last_pastes_deleted }} 文本 /
            {{ status.cleanup.last_shares_deleted }} 文件）</template
          ></span
        >
      </div>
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
}
.admin-status-title p {
  margin: 2px 0 0;
}
.admin-status-actions {
  display: flex;
  align-items: center;
  gap: 8px;
  flex-wrap: wrap;
}
.admin-status-grid {
  display: grid;
  grid-template-columns: repeat(auto-fit, minmax(185px, 1fr));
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
  font-size: 18px;
  font-weight: 700;
  font-variant-numeric: tabular-nums;
  line-height: 1.25;
}
.admin-metric-value small {
  font-size: 12px;
  font-weight: 500;
  color: var(--muted);
}
.admin-metric-sub {
  font-size: 11px;
  color: var(--muted);
}
</style>
