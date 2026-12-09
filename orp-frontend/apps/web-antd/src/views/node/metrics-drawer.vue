<script lang="ts" setup>
import type { NodeItem, NodeMetrics } from '#/api';

import { computed, ref, watch } from 'vue';

import { useVbenDrawer } from '@vben/common-ui';

import {
  Descriptions,
  DescriptionsItem,
  message,
  Progress,
  Spin,
  Tag,
} from 'ant-design-vue';
import dayjs from 'dayjs';

import { consumeNodeMetricEvents } from '#/api';
import { nodeStatusMeta, TONE_TAG } from '#/utils/status';
import { EMPTY_VALUE } from '#/utils/ui';

defineOptions({ name: 'NodeMetricsDrawer' });

const loading = ref(false);
const node = ref<NodeItem>();
const metrics = ref<NodeMetrics>();
const connected = ref(false);
const updatedAt = ref<null | string>(null);
let controller: AbortController | undefined;

/** 时间统一按本地时区呈现 */
function formatDateTime(value?: null | string): string {
  if (!value) return EMPTY_VALUE;
  const parsed = dayjs(value);
  return parsed.isValid() ? parsed.format('YYYY-MM-DD HH:mm:ss') : EMPTY_VALUE;
}

function formatNumber(value?: number): string {
  return value === undefined ? EMPTY_VALUE : value.toLocaleString();
}

function formatBandwidth(value: number | undefined) {
  if (value === undefined || !Number.isFinite(value) || value < 0)
    return EMPTY_VALUE;
  if (value > 0 && value < 0.001) return '< 0.001';
  return new Intl.NumberFormat('zh-CN', {
    maximumFractionDigits: 3,
  }).format(value);
}

function formatUptime(days: number | undefined) {
  if (days === undefined || !Number.isFinite(days) || days < 0)
    return EMPTY_VALUE;
  const totalMinutes = Math.floor(days * 24 * 60);
  const wholeDays = Math.floor(totalMinutes / (24 * 60));
  const hours = Math.floor((totalMinutes % (24 * 60)) / 60);
  const minutes = totalMinutes % 60;
  const parts = [];
  if (wholeDays) parts.push(`${wholeDays} 天`);
  if (hours) parts.push(`${hours} 小时`);
  if (minutes || parts.length === 0) parts.push(`${minutes} 分钟`);
  return parts.join(' ');
}

interface UsageItem {
  label: string;
  percent: number;
  status: 'exception' | 'normal';
}

/** CPU 与内存使用率同一渲染块：一列两项，超阈值转告警态 */
const usageItems = computed<UsageItem[]>(() => [
  {
    label: 'CPU 使用率',
    percent: metrics.value?.cpuPercent ?? 0,
    status: (metrics.value?.cpuPercent ?? 0) > 80 ? 'exception' : 'normal',
  },
  {
    label: '内存使用率',
    percent: metrics.value?.memPercent ?? 0,
    status: (metrics.value?.memPercent ?? 0) > 80 ? 'exception' : 'normal',
  },
]);

const statusTag = computed(() => {
  const meta = nodeStatusMeta(node.value?.status);
  return { color: TONE_TAG[meta.tone], label: meta.label };
});

function stopMetricsStream() {
  controller?.abort();
  controller = undefined;
  connected.value = false;
}

async function startMetricsStream(id: number) {
  stopMetricsStream();
  controller = new AbortController();
  const current = controller;
  loading.value = !metrics.value;
  try {
    await consumeNodeMetricEvents(
      id,
      current.signal,
      (snapshot) => {
        metrics.value = snapshot;
        updatedAt.value = new Date().toISOString();
        loading.value = false;
      },
      (state) => {
        connected.value = state;
      },
    );
  } catch (error) {
    if (!current.signal.aborted) {
      message.error(
        error instanceof Error ? error.message : '节点指标连接失败',
      );
    }
  } finally {
    if (controller === current) {
      loading.value = false;
      connected.value = false;
    }
  }
}

const [Drawer, drawerApi] = useVbenDrawer<{ record?: NodeItem }>({
  class: 'w-[560px]',
  onOpenChange(isOpen) {
    if (isOpen) {
      const record = drawerApi.getData()?.record;
      if (record) {
        node.value = record;
        metrics.value = undefined;
        updatedAt.value = null;
        startMetricsStream(record.id);
      }
    } else {
      stopMetricsStream();
    }
  },
  title: '节点指标',
});

watch(
  () => node.value?.id,
  () => {
    drawerApi.setState({
      title: node.value ? `节点指标 - ${node.value.name}` : '节点指标',
    });
  },
);
</script>

<template>
  <Drawer>
    <div class="mb-3 flex items-center justify-between text-xs">
      <Tag :color="connected ? 'success' : 'default'">
        {{ connected ? '实时连接中 · 1 秒刷新' : '连接中' }}
      </Tag>
      <span v-if="updatedAt" class="text-muted-foreground">
        最近更新 {{ formatDateTime(updatedAt) }}
      </span>
    </div>
    <Spin :spinning="loading">
      <div class="flex flex-col gap-4">
        <Descriptions :column="2" bordered size="small" title="基础信息">
          <DescriptionsItem :span="1" label="节点名称">
            {{ node?.name || EMPTY_VALUE }}
          </DescriptionsItem>
          <DescriptionsItem :span="1" label="运行状态">
            <Tag v-if="node" :color="statusTag.color">{{ statusTag.label }}</Tag>
            <span v-else>{{ EMPTY_VALUE }}</span>
          </DescriptionsItem>
          <DescriptionsItem :span="1" label="主机地址">
            <span class="orp-mono">{{ node?.host || EMPTY_VALUE }}</span>
          </DescriptionsItem>
          <DescriptionsItem :span="1" label="所属中心">
            {{ node?.centerName || EMPTY_VALUE }}
          </DescriptionsItem>
          <DescriptionsItem :span="1" label="活动版本">
            <span class="orp-mono">{{ node?.activeVersion || EMPTY_VALUE }}</span>
          </DescriptionsItem>
          <DescriptionsItem :span="1" label="通信端点">
            {{ node?.controlEndpoint || EMPTY_VALUE }}
          </DescriptionsItem>
        </Descriptions>

        <Descriptions :column="2" bordered size="small" title="运行指标">
          <DescriptionsItem
            v-for="item in usageItems"
            :key="item.label"
            :label="item.label"
          >
            <Progress
              :percent="item.percent"
              :status="item.status"
              :stroke-width="10"
              class="w-36"
              size="small"
            />
          </DescriptionsItem>
          <DescriptionsItem label="QPS">
            <span class="orp-mono">{{ formatNumber(metrics?.qps) }}</span>
          </DescriptionsItem>
          <DescriptionsItem label="活动连接数">
            <span class="orp-mono">{{ formatNumber(metrics?.connections) }}</span>
          </DescriptionsItem>
          <DescriptionsItem label="入带宽 (Mbps)">
            <span class="orp-mono">
              {{ formatBandwidth(metrics?.bandwidthInMbps) }}
            </span>
          </DescriptionsItem>
          <DescriptionsItem label="出带宽 (Mbps)">
            <span class="orp-mono">
              {{ formatBandwidth(metrics?.bandwidthOutMbps) }}
            </span>
          </DescriptionsItem>
          <DescriptionsItem label="24h 请求量">
            <span class="orp-mono">
              {{ formatNumber(metrics?.requestTotal24h) }}
            </span>
          </DescriptionsItem>
          <DescriptionsItem label="错误率">
            <span class="orp-mono">
              {{ metrics ? `${metrics.errorRatePercent}%` : EMPTY_VALUE }}
            </span>
          </DescriptionsItem>
          <DescriptionsItem :span="2" label="持续运行">
            {{ formatUptime(metrics?.uptimeDays) }}
          </DescriptionsItem>
        </Descriptions>
      </div>
    </Spin>
  </Drawer>
</template>