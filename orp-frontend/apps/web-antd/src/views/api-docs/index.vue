<script setup lang="ts">
import { onBeforeUnmount, onMounted, ref } from 'vue';

import { Page } from '@vben/common-ui';

import { Alert, Button, Spin } from 'ant-design-vue';

defineOptions({ name: 'ApiDocs' });

const loading = ref(true);
const failed = ref(false);
const reloadKey = ref(0);

/** 静态文档加载超过该时长仍无 load 事件，按失败处理并给出重试入口。 */
const LOAD_TIMEOUT_MS = 15_000;
let timeoutTimer: number | undefined;

function clearTimer() {
  if (timeoutTimer) {
    window.clearTimeout(timeoutTimer);
    timeoutTimer = undefined;
  }
}

function startTimer() {
  clearTimer();
  timeoutTimer = window.setTimeout(() => {
    if (loading.value) {
      loading.value = false;
      failed.value = true;
    }
  }, LOAD_TIMEOUT_MS);
}

function onLoad() {
  clearTimer();
  loading.value = false;
  failed.value = false;
}

function onError() {
  clearTimer();
  loading.value = false;
  failed.value = true;
}

function retry() {
  failed.value = false;
  loading.value = true;
  reloadKey.value += 1;
  startTimer();
}

onMounted(startTimer);
onBeforeUnmount(clearTimer);
</script>

<template>
  <Page
    auto-content-height
    description="Go 控制面已实现端点的 OpenAPI 3.0 文档。"
    title="接口文档"
  >
    <div class="flex h-full min-h-96 flex-col gap-3">
      <Alert v-if="failed" show-icon type="error">
        <template #message>
          文档加载失败，请确认 <span class="orp-mono">/swagger/</span> 已随前端构建产出
        </template>
        <template #action>
          <Button size="small" @click="retry">重试</Button>
        </template>
      </Alert>
      <!-- 同源静态托管：public/swagger 构建后位于 /swagger/，由 iframe 内嵌官方 swagger-ui 渲染 -->
      <div
        class="relative min-h-96 flex-1 overflow-hidden rounded-md border border-border bg-card"
      >
        <iframe
          :key="reloadKey"
          allow="fullscreen"
          class="h-full w-full"
          src="swagger/index.html"
          title="ORP API 文档（Swagger UI）"
          @error="onError"
          @load="onLoad"
        ></iframe>
        <div
          v-if="loading"
          class="absolute inset-0 flex items-center justify-center bg-card/70"
        >
          <Spin />
        </div>
      </div>
    </div>
  </Page>
</template>