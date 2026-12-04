<script setup>
import { computed, ref, watch } from "vue";
import { session } from "./session.js";
import { settings } from "./settings.js";
import {
  expiryPresets as quick,
  formatExpiryLimit,
  shareMaxExpiryHours,
} from "./share-expiry.js";

const props = defineProps({
  maxHours: { type: Number, default: null },
});
const hours = defineModel({ type: Number, required: true });
// 与文件上传接口统一使用小时；小数表示分钟，服务端上限为 876000 小时。
const MAX_HOURS = 876000;
const CUSTOM = -1;
const units = [
  [1 / 60, "分钟"],
  [1, "小时"],
  [24, "天"],
  [168, "周"],
  [720, "月"],
  [8760, "年"],
];
const maxLimit = computed(() => {
  if (props.maxHours != null && Number.isFinite(props.maxHours)) {
    return props.maxHours > 0 ? Math.min(props.maxHours, MAX_HOURS) : 0;
  }
  const configured = shareMaxExpiryHours(session.type, settings);
  return configured > 0 ? Math.min(configured, MAX_HOURS) : 0;
});
const maxLimitText = computed(() =>
  maxLimit.value > 0 ? formatExpiryLimit(maxLimit.value) : "100 年",
);
function isDisabled(value) {
  if (maxLimit.value <= 0) return false;
  return value === 0 || value > maxLimit.value + 1e-9;
}
// 快捷项以外的站点默认时长自动进入自定义，保留原有时长。
const isPreset = (value) =>
  quick.some(([preset]) => Math.abs(preset - value) < 1e-9);
// 不在预设内的值（如站点默认 2 小时）直接显示为自定义，换算成最合适的单位。
function split(value) {
  for (const [size] of [...units].reverse())
    if (
      value >= size &&
      Math.abs(value / size - Math.round(value / size)) < 1e-9
    )
      return { amount: Math.round(value / size), unit: size };
  return { amount: Math.max(1, Math.round(value * 60)), unit: 1 / 60 };
}
const choice = ref(isPreset(hours.value) ? hours.value : CUSTOM);
const amount = ref(split(hours.value || 24).amount);
const unit = ref(split(hours.value || 24).unit);
const customHours = computed(() => Number(amount.value) * unit.value);
const customError = computed(() => {
  if (choice.value !== CUSTOM) return "";
  if (!Number.isFinite(customHours.value) || customHours.value <= 0)
    return "请输入大于 0 的时长";
  if (customHours.value < 1 / 60 - 1e-9) return "最短 1 分钟";
  const upper = maxLimit.value > 0 ? maxLimit.value : MAX_HOURS;
  if (customHours.value > upper + 1e-9)
    return maxLimit.value > 0
      ? `最长 ${maxLimitText.value}`
      : "最长 100 年";
  return "";
});
watch([choice, customHours, maxLimit], () => {
  if (choice.value !== CUSTOM) {
    if (isDisabled(choice.value)) {
      const clamped = maxLimit.value;
      if (isPreset(clamped)) choice.value = clamped;
      else {
        choice.value = CUSTOM;
        ({ amount: amount.value, unit: unit.value } = split(clamped));
      }
      hours.value = clamped;
      return;
    }
    hours.value = choice.value;
  }
  // 自定义值无效时写入 NaN，页面据此禁用提交，避免沿用上一次的有效期。
  else hours.value = customError.value ? NaN : customHours.value;
}, { immediate: true });
// 外部重置（如提交后恢复默认）时同步控件状态。
watch(hours, (value) => {
  if (maxLimit.value > 0 && (value === 0 || value > maxLimit.value + 1e-9)) {
    hours.value = maxLimit.value;
    return;
  }
  if (
    choice.value === CUSTOM &&
    (Number.isNaN(value) || Math.abs(value - customHours.value) < 1e-9)
  )
    return;
  if (isPreset(value) && !isDisabled(value)) choice.value = value;
  else {
    choice.value = CUSTOM;
    ({ amount: amount.value, unit: unit.value } = split(value));
  }
});
function pick(value) {
  if (isDisabled(value)) return;
  choice.value = value;
}
</script>

<template>
  <div class="expiry-select" role="group" aria-label="有效期">
    <span>有效期</span>
    <div class="expiry-quick" role="group" aria-label="常用有效期">
      <button
        v-for="[value, text] in quick"
        :key="value"
        type="button"
        class="expiry-chip"
        :class="{ active: choice === value }"
        :disabled="isDisabled(value)"
        :title="isDisabled(value) ? `当前身份最长 ${maxLimitText}` : undefined"
        :aria-pressed="choice === value"
        @click="pick(value)"
      >
        {{ text }}
      </button>
      <button
        type="button"
        class="expiry-chip"
        :class="{ active: choice === CUSTOM }"
        :aria-pressed="choice === CUSTOM"
        @click="pick(CUSTOM)"
      >
        自定义
      </button>
    </div>
    <div
      class="field-reveal"
      :class="{ expanded: choice === CUSTOM }"
      :inert="choice !== CUSTOM"
    >
      <div>
        <div class="expiry-custom">
          <UiInput
            v-model.number="amount"
            type="number"
            size="small"
            min="1"
            step="1"
            aria-label="自定义有效期数值"
          />
          <UiSelect
            v-model.number="unit"
            size="small"
            aria-label="自定义有效期单位"
          >
            <option v-for="[size, text] in units" :key="text" :value="size">
              {{ text }}
            </option>
          </UiSelect>
        </div>
      </div>
    </div>
    <small v-if="customError" class="expiry-error" role="alert">{{
      customError
    }}</small>
    <small v-else-if="choice === CUSTOM" class="muted expiry-hint"
      >最短 1 分钟，最长 {{ maxLimitText }}</small
    >
    <small v-else-if="maxLimit > 0" class="muted expiry-hint"
      >当前身份最长有效期：{{ maxLimitText }}</small
    >
  </div>
</template>
