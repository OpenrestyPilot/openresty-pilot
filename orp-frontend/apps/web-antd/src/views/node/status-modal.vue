<script lang="ts" setup>
import type { NodeItem, NodeStatus } from '#/api';

import { ref } from 'vue';

import { useVbenModal } from '@vben/common-ui';

import { message } from 'ant-design-vue';

import { updateNodeStatusApi } from '#/api';
import { nodeStatusMeta, TONE_DOT } from '#/utils/status';
import { EMPTY_VALUE } from '#/utils/ui';

import { STATUS_VALUES } from './status-meta';

defineOptions({ name: 'NodeStatusModal' });

const emit = defineEmits<{ success: [] }>();

const nodeName = ref('');
const nodeHost = ref('');
const currentStatus = ref<NodeStatus>('running');
const target = ref<NodeStatus>('running');

const [Modal, modalApi] = useVbenModal<{ record?: NodeItem }>({
  fullscreenButton: false,
  async onConfirm() {
    const record = modalApi.getData()?.record;
    if (!record) return;
    // 目标状态与当前一致：直接关闭，不产生冗余变更与审计记录
    if (target.value === record.status) {
      modalApi.close();
      return;
    }
    modalApi.lock();
    try {
      await updateNodeStatusApi(record.id, target.value);
      message.success(
        `节点「${record.name}」运行状态已更新为「${nodeStatusMeta(target.value).label}」`,
      );
      modalApi.close();
      emit('success');
    } catch {
      // 错误提示由请求拦截器统一处理
    } finally {
      modalApi.unlock();
    }
  },
  onOpenChange(isOpen: boolean) {
    if (isOpen) {
      const record = modalApi.getData()?.record;
      nodeName.value = record?.name ?? '';
      nodeHost.value = record?.host ?? '';
      currentStatus.value = record?.status ?? 'running';
      target.value = record?.status ?? 'running';
      modalApi.setState({ title: '修改运行状态' });
    }
  },
});
</script>

<template>
  <Modal class="w-[420px]">
    <div class="text-sm">
      <!-- 当前节点与运行状态：纯文字摘要 -->
      <div class="flex items-center justify-between gap-3">
        <div class="flex min-w-0 items-baseline gap-2">
          <span class="truncate font-medium">{{ nodeName }}</span>
          <span class="orp-mono truncate text-xs text-muted-foreground">
            {{ nodeHost || EMPTY_VALUE }}
          </span>
        </div>
        <span class="inline-flex shrink-0 items-center gap-1.5 text-xs">
          <span
            class="size-1.5 rounded-full"
            :class="TONE_DOT[nodeStatusMeta(currentStatus).tone]"
          ></span>
          <span class="text-foreground">
            {{ nodeStatusMeta(currentStatus).label }}
          </span>
        </span>
      </div>

      <div class="mt-6 font-medium">目标状态</div>
      <p class="mt-1 text-xs text-muted-foreground">
        确认后立即生效并记录审计日志；选择与当前一致的状态不会产生变更。
      </p>
      <div class="mt-3 grid grid-cols-2 gap-2">
        <button
          v-for="value in STATUS_VALUES"
          :key="value"
          data-status-option
          :data-value="value"
          type="button"
          class="inline-flex items-center justify-center gap-1.5 rounded border px-3 py-2 text-sm transition-colors" :class="[
            target === value
              ? 'border-primary bg-accent font-medium text-foreground'
              : 'border-border bg-card text-muted-foreground hover:border-primary/40 hover:bg-accent',
          ]"
          @click="target = value"
        >
          <span
            class="size-1.5 rounded-full"
            :class="TONE_DOT[nodeStatusMeta(value).tone]"
          ></span>
          {{ nodeStatusMeta(value).label }}
        </button>
      </div>
    </div>
  </Modal>
</template>