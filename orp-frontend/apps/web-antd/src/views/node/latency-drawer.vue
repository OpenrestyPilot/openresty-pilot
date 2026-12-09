<script lang="ts" setup>
import type { EChartsOption } from 'echarts';

import type { LatencyHistory, NodeItem } from '#/api';

import { computed, ref, shallowRef, watch } from 'vue';

import { useVbenDrawer } from '@vben/common-ui';

import {
  Button,
  Descriptions,
  DescriptionsItem,
  Empty,
  Segmented,
  Select,
  Spin,
  Tag,
} from 'ant-design-vue';

import { getNodeLatencyHistoryApi, listNodesApi } from '#/api';
import { healthMeta, TONE_TAG } from '#/utils/status';
import { EMPTY_VALUE } from '#/utils/ui';

import EChart from '../dashboard/echart.vue';

defineOptions({ name: 'NodeLatencyDrawer' });

/** 最多同时对比的节点数 */
const MAX_COMPARE = 3;

const loading = ref(false);
const histories = shallowRef<LatencyHistory[]>([]);
const selectedIds = ref<number[]>([]);
const limit = ref(50);
const nodeOptions = ref<{ label: string; value: number }[]>([]);

const LIMIT_OPTIONS = [
  { label: '近 20 次', value: 20 },
  { label: '近 50 次', value: 50 },
  { label: '近 100 次', value: 100 },
];

/** 当前抽屉主体节点（首个选中项） */
const primary = computed(() => histories.value[0]);

function formatLatency(value?: null | number): string {
  return value == null ? EMPTY_VALUE : `${value} ms`;
}

function healthTag(status?: string) {
  const meta = healthMeta(status);
  return { color: TONE_TAG[meta.tone], label: meta.label };
}

async function loadOptions(centerId: number) {
  try {
    const res = await listNodesApi({ centerId, page: 1, pageSize: 100 });
    nodeOptions.value = res.items.map((item) => ({
      label: item.name,
      value: item.id,
    }));
  } catch {
    nodeOptions.value = [];
  }
}

async function loadHistories() {
  if (selectedIds.value.length === 0) {
    histories.value = [];
    return;
  }
  loading.value = true;
  try {
    const list = await Promise.all(
      selectedIds.value.map((id) => getNodeLatencyHistoryApi(id, limit.value)),
    );
    histories.value = list;
  } catch (err) {
    console.error('[latency] 采样数据加载失败', err);
    histories.value = [];
  } finally {
    loading.value = false;
  }
}

/** 延迟趋势折线图：横轴采样时间、纵轴 RTT（ms）；超时样本断线呈现 */
const chartOption = computed<EChartsOption>(() => ({
  dataZoom: [{ type: 'inside' }, { bottom: 6, height: 16, type: 'slider' }],
  grid: { bottom: 52, containLabel: true, left: 12, right: 16, top: 40 },
  legend: { top: 8, type: 'scroll' },
  series: histories.value.map((h) => ({
    connectNulls: false,
    data: h.samples.map((s) => [s.ts, s.rtt]),
    lineStyle: { width: 1.6 },
    name: h.nodeName,
    showSymbol: false,
    smooth: true,
    type: 'line',
  })),
  tooltip: {
    trigger: 'axis',
    valueFormatter: (value) => (value ? `${value} ms` : EMPTY_VALUE),
  },
  xAxis: {
    axisLabel: { formatter: '{HH}:{mm}:{ss}' },
    type: 'time',
  },
  yAxis: { name: 'ms', scale: true, type: 'value' },
}));

watch(selectedIds, (value) => {
  if (value.length > MAX_COMPARE) {
    selectedIds.value = value.slice(-3);
  } else {
    void loadHistories();
  }
});
watch(limit, () => void loadHistories());

const [Drawer, drawerApi] = useVbenDrawer<{ record?: NodeItem }>({
  class: 'w-[680px]',
  footer: false,
  onOpenChange(isOpen) {
    if (isOpen) {
      const record = drawerApi.getData()?.record;
      if (record) {
        selectedIds.value = [record.id];
        void loadOptions(record.centerId);
        void loadHistories();
      }
    }
  },
  title: '延迟响应趋势',
});
</script>

<template>
  <Drawer title="延迟响应趋势">
    <Spin :spinning="loading">
      <!-- 抽屉顶部唯一刷新入口：打开时自动加载，变化后再手动拉一次 -->
      <div class="mb-3 flex items-center justify-between gap-2">
        <span class="text-xs text-muted-foreground">
          最多同时对比 {{ MAX_COMPARE }} 个节点
        </span>
        <Button size="small" @click="loadHistories()">刷新</Button>
      </div>

      <div class="mb-4 flex flex-wrap items-center gap-2">
        <Select
          v-model:value="selectedIds"
          :max-tag-count="2"
          :options="nodeOptions"
          class="min-w-64"
          mode="multiple"
          option-filter-prop="label"
          placeholder="选择同中心节点对比"
          show-search
        />
        <Segmented v-model:value="limit" :options="LIMIT_OPTIONS" />
      </div>

      <template v-if="histories.length > 0">
        <!-- 单节点：完整统计摘要 -->
        <Descriptions
          v-if="histories.length === 1 && primary"
          :column="3"
          bordered
          size="small"
          title="探活统计摘要"
        >
          <DescriptionsItem label="健康状态">
            <Tag :color="healthTag(primary.healthStatus).color">
              {{ healthTag(primary.healthStatus).label }}
            </Tag>
          </DescriptionsItem>
          <DescriptionsItem label="平均延迟">
            <span class="orp-mono">{{ formatLatency(primary.summary.avgMs) }}</span>
          </DescriptionsItem>
          <DescriptionsItem label="P95 延迟">
            <span class="orp-mono">{{ formatLatency(primary.summary.p95Ms) }}</span>
          </DescriptionsItem>
          <DescriptionsItem label="最大延迟">
            <span class="orp-mono">{{ formatLatency(primary.summary.maxMs) }}</span>
          </DescriptionsItem>
          <DescriptionsItem label="最小延迟">
            <span class="orp-mono">{{ formatLatency(primary.summary.minMs) }}</span>
          </DescriptionsItem>
          <DescriptionsItem label="丢包率">
            <span class="orp-mono">{{ primary.summary.lossRate }}%</span>
          </DescriptionsItem>
          <DescriptionsItem label="采样次数">
            <span class="orp-mono">{{ primary.summary.sampleCount }} 次</span>
          </DescriptionsItem>
          <DescriptionsItem label="采样间隔">
            <span class="orp-mono">{{ primary.intervalSec }} 秒</span>
          </DescriptionsItem>
          <DescriptionsItem label="超时阈值">
            <span class="orp-mono">{{ primary.summary.timeoutMs }} ms</span>
          </DescriptionsItem>
        </Descriptions>

        <!-- 多节点对比：逐节点摘要行 -->
        <div v-else class="mb-4 flex flex-col gap-2">
          <div
            v-for="h in histories"
            :key="h.nodeId"
            class="flex flex-wrap items-center gap-x-4 gap-y-1 rounded border border-border px-3 py-2 text-xs"
          >
            <span class="font-medium">{{ h.nodeName }}</span>
            <Tag class="!m-0" :color="healthTag(h.healthStatus).color">
              {{ healthTag(h.healthStatus).label }}
            </Tag>
            <span class="orp-mono">平均 {{ formatLatency(h.summary.avgMs) }}</span>
            <span class="orp-mono">P95 {{ formatLatency(h.summary.p95Ms) }}</span>
            <span class="orp-mono">丢包 {{ h.summary.lossRate }}%</span>
            <span class="orp-mono">{{ h.summary.sampleCount }} 次采样</span>
          </div>
        </div>

        <EChart v-if="!loading" :option="chartOption" height="320px" />
      </template>

      <Empty
        v-else-if="!loading"
        :image="Empty.PRESENTED_IMAGE_SIMPLE"
        class="orp-empty"
        description="暂无探活采样数据"
      />
    </Spin>
  </Drawer>
</template>