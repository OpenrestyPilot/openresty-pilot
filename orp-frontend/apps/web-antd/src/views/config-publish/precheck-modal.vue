<script lang="ts" setup>
import type { PublishPrecheckResult } from '#/api';

import { ref } from 'vue';

import { useVbenModal } from '@vben/common-ui';

import { Alert, Button, Spin, Tag } from 'ant-design-vue';

import { precheckPublishApi } from '#/api';

defineOptions({ name: 'PublishPrecheckModal' });

const emit = defineEmits<{ confirmed: [nodeIds: number[]] }>();

const loading = ref(false);
const checking = ref(false);
const result = ref<null | PublishPrecheckResult>(null);
const nodeIds = ref<number[]>([]);

const failedItems = () => result.value?.items.filter((x) => !x.passed) ?? [];

async function runCheck(ids: number[]) {
  checking.value = true;
  result.value = null;
  try {
    result.value = await precheckPublishApi(ids);
  } catch {
    // 错误提示由请求拦截器统一处理，关闭后可重试
  } finally {
    checking.value = false;
  }
}

const [PrecheckModal, modalApi] = useVbenModal<{ nodeIds?: number[] }>({
  class: 'w-[680px]',
  footer: false,
  onOpenChange(isOpen) {
    if (isOpen) {
      nodeIds.value = modalApi.getData()?.nodeIds ?? [];
      result.value = null;
      runCheck(nodeIds.value);
    } else {
      loading.value = false;
    }
  },
  title: 'Nginx 配置语法预检',
});

/** 重新预检 */
function recheck() {
  runCheck(nodeIds.value);
}

/** 全部通过后通知父组件继续下发（由父组件在下发完成后关闭本弹窗） */
function onConfirm() {
  if (checking.value || !result.value?.passed) {
    return;
  }
  loading.value = true;
  emit('confirmed', nodeIds.value);
}
</script>

<template>
  <PrecheckModal>
    <div class="flex flex-col gap-3 py-1">
      <Alert
        v-if="result && result.passed"
        message="全部实例语法校验通过，可继续下发"
        show-icon
        type="success"
      />
      <Alert
        v-else-if="result"
        show-icon
        type="error"
      >
        <template #message>
          <span>{{ failedItems().length }} 个实例语法校验未通过，已阻断下发：{{ failedItems().map((x) => x.nodeName).join('、') }}</span>
        </template>
        <template #description>
          请先在对应模块修正配置错误（缺少分号、括号不匹配、指令值非法等），修正后重新发起预检。
        </template>
      </Alert>

      <div
        v-for="item in result?.items ?? []"
        :key="item.nodeId"
        class="rounded-md border border-border p-3"
      >
        <div class="flex flex-wrap items-center gap-2">
          <span class="font-medium">{{ item.nodeName }}</span>
          <Tag class="!m-0">{{ item.centerName }}</Tag>
          <Tag class="!m-0" :color="item.passed ? 'success' : 'error'">
            {{ item.passed ? '通过' : '未通过' }}
          </Tag>
        </div>
        <div class="mt-1 orp-mono text-xs text-muted-foreground">
          {{ item.command }}
        </div>
        <div v-if="item.candidateDigest" class="mt-2 text-xs text-muted-foreground">
          候选摘要：<span class="orp-mono">{{ item.candidateDigest }}</span>
          · 文本差异 <span class="text-success">+{{ item.addCount ?? 0 }}</span>
          / <span class="text-destructive">-{{ item.delCount ?? 0 }}</span>
        </div>
        <div v-if="item.semanticDiff?.length" class="mt-2 max-h-24 overflow-y-auto text-xs text-muted-foreground">
          <div v-for="(change, index) in item.semanticDiff" :key="index">
            {{ change.action }} · {{ change.kind }} {{ change.id }}
            <span v-if="change.fields?.length">（{{ change.fields.join('、') }}）</span>
          </div>
        </div>
        <pre
          class="mt-2 max-h-32 overflow-y-auto rounded-md bg-muted p-3 orp-mono text-xs whitespace-pre-wrap"
          :class="item.passed ? 'text-muted-foreground' : 'text-destructive'"
          >{{ item.output }}</pre>
      </div>

      <div
        v-if="checking"
        class="flex items-center justify-center gap-2 py-8 text-sm text-muted-foreground"
      >
        <Spin size="small" />
        执行 nginx -t 语法校验中
      </div>

      <div class="flex justify-end gap-2 border-t border-border pt-3">
        <Button :disabled="checking" @click="modalApi.close()">取消</Button>
        <Button v-if="result && !result.passed" :loading="checking" @click="recheck">
          重新预检
        </Button>
        <Button
          :disabled="!result?.passed"
          :loading="loading || checking"
          type="primary"
          @click="onConfirm"
        >
          继续下发
        </Button>
      </div>
    </div>
  </PrecheckModal>
</template>