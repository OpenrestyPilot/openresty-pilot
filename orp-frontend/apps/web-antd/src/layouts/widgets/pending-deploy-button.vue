<script lang="ts" setup>
import { computed } from 'vue';
import { useRouter } from 'vue-router';

import { createIconifyIcon } from '@vben/icons';

import { Badge, Tooltip } from 'ant-design-vue';

import { usePublishStore } from '#/store';

const GitCompareIcon = createIconifyIcon('lucide:git-compare-arrows');

const router = useRouter();
const publishStore = usePublishStore();

const tooltipTitle = computed(() =>
  publishStore.pendingCount > 0
    ? `${publishStore.pendingCount} 个实例待下发`
    : '配置比对与下发',
);

function goPublish() {
  router.push('/config-publish');
}
</script>

<template>
  <Tooltip :title="tooltipTitle" placement="bottom">
    <Badge :count="publishStore.pendingCount" :offset="[-2, 2]" :overflow-count="99">
      <button
        aria-label="配置比对与下发"
        class="hover:bg-accent hover:text-foreground flex size-8 cursor-pointer items-center justify-center rounded-md bg-transparent text-sm transition-colors"
        type="button"
        @click="goPublish"
      >
        <GitCompareIcon class="size-4" />
      </button>
    </Badge>
  </Tooltip>
</template>
