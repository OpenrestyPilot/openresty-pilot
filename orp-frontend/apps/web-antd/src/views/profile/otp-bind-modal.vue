<script lang="ts" setup>
/**
 * OTP 绑定 / 关闭弹窗（双模式）
 * - mode=bind：setupOtpApi 生成密钥 → 展示 Base32 密钥与 otpauth 链接 → 六分格验证启用
 * - mode=disable：直接六分格验证关闭
 */
import type { ProfileApi } from '#/api';

import { computed, nextTick, ref, watch } from 'vue';

import { useVbenModal } from '@vben/common-ui';

import { Button, message, Spin } from 'ant-design-vue';

import { disableOtpApi, enableOtpApi, setupOtpApi } from '#/api';

defineOptions({ name: 'OtpBindModal' });

const emit = defineEmits<{ success: [] }>();

type Mode = 'bind' | 'disable';

const mode = ref<Mode>('bind');
const setupInfo = ref<null | ProfileApi.OtpSetupResult>(null);
const loading = ref(false);
const cells = ref<string[]>(Array.from({ length: 6 }, () => ''));
const cellRefs = ref<HTMLInputElement[]>([]);
const errorMessage = ref('');

const code = computed(() => cells.value.join(''));
const filled = computed(() => code.value.length === 6);

const [Modal, modalApi] = useVbenModal({
  class: 'w-[420px]',
  closable: true,
  fullscreenButton: false,
  footer: false,
  showCancelButton: false,
  showConfirmButton: false,
  async onOpenChange(isOpen: boolean) {
    if (isOpen) {
      cells.value = Array.from({ length: 6 }, () => '');
      errorMessage.value = '';
      if (mode.value === 'bind' && !setupInfo.value) {
        apiLoading();
      }
      await nextTick();
      cellRefs.value[0]?.focus();
    }
  },
});

async function apiLoading() {
  loading.value = true;
  try {
    setupInfo.value = await setupOtpApi();
  } catch {
    // 错误由拦截器统一提示，直接关闭弹窗
    modalApi.close();
  } finally {
    loading.value = false;
  }
}

/** 打开弹窗（bind 模式首次生成密钥；disable 模式直接验证） */
function open(targetMode: Mode) {
  mode.value = targetMode;
  if (targetMode === 'bind') {
    setupInfo.value = null;
  }
  modalApi.open();
}

defineExpose({ open });

watch(code, async (v) => {
  if (v.length === 6 && !loading.value) {
    await nextTick();
    submit();
  }
});

/** 复制密钥或链接；剪贴板不可用时提示手动选择 */
async function copyText(text: string, label: string) {
  try {
    await navigator.clipboard.writeText(text);
    message.success(`${label}已复制`);
  } catch {
    message.warning('浏览器拒绝了剪贴板写入，请手动选择文本复制');
  }
}

function onInput(idx: number, event: Event) {
  const target = event.target as HTMLInputElement;
  const digits = target.value.replaceAll(/\D/g, '');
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

function fillFrom(idx: number, digits: string) {
  for (let i = 0; i < 6; i++) {
    const keep = cells.value[i] ?? '';
    cells.value[i] =
      i >= idx && i - idx < digits.length ? (digits[i - idx] ?? '') : keep;
  }
  const next = Math.min(idx + digits.length, 5);
  cellRefs.value[next]?.focus();
}

function onPaste(event: ClipboardEvent) {
  const text = event.clipboardData?.getData('text') ?? '';
  const digits = text.replaceAll(/\D/g, '').slice(0, 6);
  if (!digits) return;
  event.preventDefault();
  fillFrom(0, digits);
}

async function submit() {
  if (!filled.value || loading.value) return;
  loading.value = true;
  errorMessage.value = '';
  try {
    if (mode.value === 'bind') {
      await enableOtpApi(code.value);
      message.success('两步验证已开启');
    } else {
      await disableOtpApi(code.value);
      message.success('两步验证已关闭');
    }
    modalApi.close();
    emit('success');
  } catch (error: any) {
    errorMessage.value =
      error?.response?.data?.message ?? '动态口令校验失败，请重试';
    cells.value = Array.from({ length: 6 }, () => '');
    await nextTick();
    cellRefs.value[0]?.focus();
  } finally {
    loading.value = false;
  }
}
</script>

<template>
  <Modal>
    <div class="pb-2">
      <!-- 绑定模式：密钥与 otpauth 链接 -->
      <template v-if="mode === 'bind'">
        <p class="mt-0 mb-4 text-sm text-muted-foreground">
          在验证器应用中录入下方密钥或打开 otpauth 链接，再输入 6
          位动态口令启用两步验证
        </p>
        <div
          v-if="loading && !setupInfo"
          class="flex h-24 items-center justify-center"
        >
          <Spin />
        </div>
        <template v-else-if="setupInfo">
          <div
            class="rounded-lg border border-border bg-muted p-3"
            data-otp-secret
          >
            <div class="text-xs text-muted-foreground">密钥</div>
            <div class="mt-1 flex items-start gap-2">
              <code class="orp-mono min-w-0 flex-1 text-sm break-all">
                {{ setupInfo.otpSecret }}
              </code>
              <Button
                size="small"
                @click="copyText(setupInfo.otpSecret, '密钥')"
              >
                复制
              </Button>
            </div>
          </div>
          <div class="mt-3 rounded-lg border border-border bg-muted p-3">
            <div class="text-xs text-muted-foreground">otpauth 链接</div>
            <div class="mt-1 flex items-start gap-2">
              <code class="orp-mono min-w-0 flex-1 text-xs break-all">
                {{ setupInfo.otpauthUrl }}
              </code>
              <Button
                size="small"
                @click="copyText(setupInfo.otpauthUrl, '链接')"
              >
                复制
              </Button>
            </div>
          </div>
        </template>
      </template>

      <!-- 关闭模式 -->
      <p v-else class="mt-0 mb-4 text-sm text-muted-foreground">
        关闭两步验证将降低账户安全等级，输入当前验证器中的 6 位动态口令确认操作
      </p>

      <div class="mt-4 flex gap-2" data-otp-cells>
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
        <Button @click="modalApi.close()">取消</Button>
        <Button
          :disabled="!filled || loading"
          :loading="loading"
          data-otp-submit
          type="primary"
          @click="submit"
        >
          {{ mode === 'bind' ? '验证并启用' : '验证并关闭' }}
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
