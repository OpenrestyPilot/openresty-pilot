<script lang="ts" setup>
/**
 * OTP 动态口令验证弹窗（登录二次验证）
 * - 420px 六分格输入（等宽数字、居中光标）
 * - 粘贴/输入自动前移、退格回跳、填满 6 位自动提交
 * - 校验通过 → otpStore.submit(otpCode) → store/auth.ts 重放登录
 */
import { computed, nextTick, ref, watch } from 'vue';

import { useVbenModal } from '@vben/common-ui';

import { Button } from 'ant-design-vue';

import { useOtpStore } from '#/store';

defineOptions({ name: 'OtpVerifyModal' });

const otpStore = useOtpStore();

/** 六分格内容（每格一位数字） */
const cells = ref<string[]>(Array.from({ length: 6 }, () => ''));
/** 每格原生 input 引用，用于聚焦控制 */
const cellRefs = ref<HTMLInputElement[]>([]);
const submitting = ref(false);
const errorMessage = ref('');

const [Modal, modalApi] = useVbenModal({
  class: 'w-[420px]',
  closable: true,
  fullscreenButton: false,
  footer: false,
  showCancelButton: false,
  showConfirmButton: false,
  title: '两步验证',
  async onOpenChange(isOpen: boolean) {
    if (isOpen) {
      cells.value = Array.from({ length: 6 }, () => '');
      errorMessage.value = '';
      await nextTick();
      cellRefs.value[0]?.focus();
    }
  },
});

const code = computed(() => cells.value.join(''));
const filled = computed(() => code.value.length === 6);

watch(
  () => otpStore.visible,
  (v) => {
    if (v) {
      modalApi.open();
    } else {
      modalApi.close();
    }
  },
);

/** 单格输入：仅数字，写入后自动前移 */
function onInput(idx: number, event: Event) {
  const target = event.target as HTMLInputElement;
  const raw = target.value;
  // 兼容输入法/粘贴多字符：取全部数字，逐格填充
  const digits = raw.replaceAll(/\D/g, '');
  if (digits.length > 1) {
    fillFrom(idx, digits);
    return;
  }
  cells.value[idx] = digits;
  if (digits && idx < 5) {
    cellRefs.value[idx + 1]?.focus();
  }
  errorMessage.value = '';
}

/** 键盘事件：退格回跳、方向键移动、回车提交 */
function onKeydown(idx: number, event: KeyboardEvent) {
  if (event.key === 'Backspace' && !cells.value[idx] && idx > 0) {
    event.preventDefault();
    cells.value[idx - 1] = '';
    cellRefs.value[idx - 1]?.focus();
  } else if (event.key === 'ArrowLeft' && idx > 0) {
    event.preventDefault();
    cellRefs.value[idx - 1]?.focus();
  } else if (event.key === 'ArrowRight' && idx < 5) {
    event.preventDefault();
    cellRefs.value[idx + 1]?.focus();
  } else if (event.key === 'Enter' && filled.value) {
    event.preventDefault();
    submit();
  }
}

/** 从 idx 起逐格填充（粘贴 6 位口令场景） */
function fillFrom(idx: number, digits: string) {
  for (let i = 0; i < 6; i++) {
    cells.value[i] =
      i >= idx && i - idx < digits.length
        ? (digits[i - idx] ?? '')
        : (cells.value[i] ?? '');
  }
  const next = Math.min(idx + digits.length, 5);
  cellRefs.value[next]?.focus();
}

/** 整段粘贴（任意一格触发） */
function onPaste(event: ClipboardEvent) {
  const text = event.clipboardData?.getData('text') ?? '';
  const digits = text.replaceAll(/\D/g, '').slice(0, 6);
  if (!digits) return;
  event.preventDefault();
  fillFrom(0, digits);
}

/** 填满自动提交 */
watch(code, async (v) => {
  if (v.length === 6 && !submitting.value) {
    await nextTick();
    submit();
  }
});

async function submit() {
  if (!filled.value || submitting.value) return;
  submitting.value = true;
  errorMessage.value = '';
  try {
    await otpStore.submit(code.value);
  } catch (error: any) {
    // 服务器拒绝：清空重输，展示错误文案（全局拦截器已 toast，这里内联展示便于重试）
    const msg = error?.response?.data?.message ?? '动态口令校验失败，请重试';
    errorMessage.value = msg;
    cells.value = Array.from({ length: 6 }, () => '');
    await nextTick();
    cellRefs.value[0]?.focus();
  } finally {
    submitting.value = false;
  }
}

/** 取消登录：关闭即放弃，不再额外提示 */
function handleCancel() {
  otpStore.close();
}
</script>

<template>
  <Modal>
    <div class="pb-2" data-otp-modal-body>
      <p class="mt-0 mb-4 text-sm text-muted-foreground">
        账户已开启两步验证（TOTP），请输入验证器应用中的 6 位动态口令完成登录
      </p>
      <div class="flex gap-2" data-otp-cells>
        <input
          v-for="(cell, idx) in cells"
          :key="idx"
          :ref="(el) => (cellRefs[idx] = el as HTMLInputElement)"
          :class="{ filled: !!cell }"
          :value="cell"
          autocomplete="one-time-code"
          class="orp-mono otp-cells-input"
          data-otp-cell
          inputmode="numeric"
          maxlength="2"
          type="text"
          @input="onInput(idx, $event)"
          @keydown="onKeydown(idx, $event)"
          @paste="onPaste"
        />
      </div>
      <div
        v-if="errorMessage"
        class="mt-3 text-xs text-destructive"
        data-otp-error
      >
        {{ errorMessage }}
      </div>
      <div class="mt-5 flex justify-end gap-2">
        <Button @click="handleCancel">取消登录</Button>
        <Button
          :disabled="!filled || submitting"
          :loading="submitting"
          data-otp-submit
          type="primary"
          @click="submit"
        >
          验证并登录
        </Button>
      </div>
      <p class="mt-3 mb-0 text-xs text-muted-foreground">
        口令 30 秒轮换一次；若持续失败，请校准设备时间后重试
      </p>
    </div>
  </Modal>
</template>

<style scoped>
/* 六分格：控件 8px 圆角，等宽数字，聚焦用 outline 而不是外发光 */
.otp-cells-input {
  width: 100%;
  flex: 1;
  min-width: 0;
  height: 48px;
  padding: 0;
  font-size: 24px;
  font-weight: 500;
  text-align: center;
  color: hsl(var(--foreground));
  background: hsl(var(--card));
  border: 1px solid hsl(var(--input));
  border-radius: 8px;
  outline: none;
  transition:
    border-color 0.15s ease,
    background-color 0.15s ease;
}

.otp-cells-input.filled {
  background: hsl(var(--muted));
}

.otp-cells-input:focus-visible {
  border-color: hsl(var(--ring));
  outline: 2px solid hsl(var(--primary) / 60%);
  outline-offset: 2px;
}
</style>
