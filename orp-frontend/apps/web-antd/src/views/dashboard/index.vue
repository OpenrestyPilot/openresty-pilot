<script lang="ts" setup>
import type { EChartsOption } from 'echarts';

import type {
  DashboardMetrics,
  DashboardRange,
  DashboardTopRankings,
  DashboardTrends,
} from '#/api/orp/types';

import { computed, nextTick, onActivated, onBeforeUnmount, onDeactivated, onMounted, ref, watch } from 'vue';

import { Page } from '@vben/common-ui';
import { usePreferences } from '@vben/preferences';

import { InfoCircleOutlined } from '@ant-design/icons-vue';
import {
  Alert,
  Button,
  Card,
  Col,
  Empty,
  Progress,
  Row,
  Select,
  Spin,
  Table,
  Tooltip,
} from 'ant-design-vue';

import { listCentersApi } from '#/api/orp/centers';
import { consumeDashboardEvents } from '#/api/orp/dashboard';

import EChart from './echart.vue';

defineOptions({ name: 'OrpDashboard' });

/* ----------------------------- 筛选状态 ----------------------------- */
const centers = ref<{ id: number; name: string }[]>([]);
const centerId = ref<number>(0); // 0 = 全部中心
const range = ref<DashboardRange>('today');
const loading = ref(false);
const loadError = ref(false);
const streamError = ref('实时数据连接失败');
const lastUpdated = ref('');
const streamConnected = ref(false);
const streamPending = ref(false);

const RANGE_OPTIONS: { label: string; value: DashboardRange }[] = [
  { label: '今日', value: 'today' },
  { label: '近 30 分钟', value: '30m' },
  { label: '近 1 小时', value: '1h' },
  { label: '近 6 小时', value: '6h' },
  { label: '近 24 小时', value: '24h' },
  { label: '近 7 天', value: '7d' },
];

const streamDotClass = computed(() => {
  if (streamPending.value) return 'bg-warning';
  return streamConnected.value ? 'bg-success' : 'bg-muted-foreground';
});

/* ----------------------------- 数据 ----------------------------- */
const metrics = ref<DashboardMetrics | null>(null);
const trends = ref<DashboardTrends | null>(null);
const rankings = ref<DashboardTopRankings | null>(null);

let streamController: AbortController | null = null;
let streamGeneration = 0;
let streamActive = false;
/** 连续鉴权失败次数：单次瞬时失效不直接停流，避免一次抖动就把大盘钉在错误态。 */
let authFailures = 0;

async function runStream(controller: AbortController, generation: number) {
  const signal = controller.signal;
  const params = {
    centerId: centerId.value || undefined,
    range: range.value,
  };
  const pause = () => new Promise<void>((resolve) => {
    const onAbort = () => {
      clearTimeout(timer);
      resolve();
    };
    const timer = setTimeout(() => {
      signal.removeEventListener('abort', onAbort);
      resolve();
    }, 3000);
    signal.addEventListener('abort', onAbort, { once: true });
  });
  while (!signal.aborted && generation === streamGeneration) {
    try {
      await consumeDashboardEvents(params, signal, (snapshot) => {
        metrics.value = snapshot.metrics;
        trends.value = snapshot.trends;
        rankings.value = snapshot.rankings;
        lastUpdated.value = new Date(snapshot.updatedAt).toLocaleTimeString('zh-CN', { hour12: false });
        loading.value = false;
        loadError.value = false;
        streamError.value = '';
        streamConnected.value = true;
        streamPending.value = Boolean(snapshot.partial);
        authFailures = 0;
      }, (message) => {
        loadError.value = true;
        streamError.value = message;
      }, () => {
        streamPending.value = true;
        streamConnected.value = true;
        loading.value = true;
        loadError.value = false;
      });
    } catch (error) {
      if (signal.aborted) break;
      streamConnected.value = false;
      streamPending.value = false;
      loading.value = false;
      loadError.value = true;
      const message = error instanceof Error ? error.message : '';
      if (message.includes('登录状态')) {
        authFailures += 1;
        streamError.value = `${message}（第 ${authFailures} 次）`;
        if (authFailures >= 3) break;
      } else {
        authFailures = 0;
        streamError.value = message;
      }
      await pause();
    }
  }
}

function startStream(force = false) {
  if (streamActive && !force) return;
  streamController?.abort();
  streamActive = true;
  streamGeneration += 1;
  streamController = new AbortController();
  loading.value = true;
  loadError.value = false;
  streamConnected.value = false;
  streamPending.value = false;
  authFailures = 0;
  void runStream(streamController, streamGeneration);
}

function load() {
  startStream(true);
}

function stopStream() {
  streamActive = false;
  streamController?.abort();
  streamController = null;
  if (debounceTimer) {
    clearTimeout(debounceTimer);
    debounceTimer = null;
  }
}

/* 筛选变更 → 300ms 防抖后重连，以新条件订阅 */
let debounceTimer: null | ReturnType<typeof setTimeout> = null;
function debouncedLoad() {
  if (debounceTimer) clearTimeout(debounceTimer);
  debounceTimer = setTimeout(() => startStream(true), 300);
}

onBeforeUnmount(() => {
  stopStream();
});

onMounted(async () => {
  // Establish the data stream immediately; center options can load in parallel.
  startStream();
  try {
    const page = await listCentersApi({ page: 1, pageSize: 50 });
    centers.value = (page?.items ?? []).map((c) => ({ id: c.id, name: c.name }));
  } catch {
    /* 保留空列表 */
  }
});

onActivated(startStream);
onDeactivated(stopStream);

/* ----------------------------- 格式化 ----------------------------- */
function fmtNum(n: number | undefined): string {
  if (n === undefined) return '-';
  if (n >= 1000_000_000) return `${(n / 1000_000_000).toFixed(2)}B`;
  if (n >= 1000_000) return `${(n / 1000_000).toFixed(2)}M`;
  if (n >= 1000) return `${(n / 1000).toFixed(1)}K`;
  return String(n);
}

function fmtQps(n: number | undefined): string {
  return n === undefined ? '-' : String(Number(n.toFixed(2)));
}

function fmtMbps(n: number | undefined): string {
  return n === undefined ? '-' : `${(n / 1000).toFixed(2)} Gbps`;
}

/* 状态码总请求数（用于环形图空态判断） */
const totalStatus = computed(() => {
  const sc = metrics.value?.statusCodes;
  return (sc?.c2xx ?? 0) + (sc?.c3xx ?? 0) + (sc?.c4xx ?? 0) + (sc?.c5xx ?? 0);
});

/* ----------------------------- 图表配色（唯一来源） ----------------------------- */
const { isDark } = usePreferences();

/** canvas 不认 CSS 变量，绘制前把主题变量解析成实际颜色。 */
function tokenColor(name: string): string {
  // 变量是 HSL 三元组（如 `240 3.8% 46.1%`），缺省时退到中性灰。
  const value = getComputedStyle(document.documentElement).getPropertyValue(name).trim() || '0 0% 50%';
  return `hsl(${value})`;
}

/** 主题切换后类名先在 DOM 上生效，再让图表按新变量重算。 */
const themeTick = ref(0);
watch(isDark, async () => {
  await nextTick();
  themeTick.value += 1;
});

/** 图表唯一调色口：语义色 + 中性灰阶，亮暗主题都读得清。 */
const CHART = computed(() => {
  void themeTick.value;
  return {
    primary: tokenColor('--primary'),
    success: tokenColor('--success'),
    warning: tokenColor('--warning'),
    destructive: tokenColor('--destructive'),
    foreground: tokenColor('--foreground'),
    muted: tokenColor('--muted-foreground'),
    border: tokenColor('--border'),
  };
});

/** 三张图共用一套内边距；趋势图只额外给 dataZoom 滑轨留出底部。 */
const CHART_GRID = { left: 56, right: 32, top: 32, bottom: 24 };

/* ----------------------------- 指标卡 ----------------------------- */
const cards = computed<Array<{ label: string; tone?: 'accent' | 'negative'; tooltip?: string; value: string }>>(() => {
  const s = metrics.value?.summary;
  const errRate = Number(s?.errorRate ?? 0);
  return [
    { label: '请求总量', value: fmtNum(s?.totalRequests) },
    { label: 'QPS 峰值 / 均值', value: `${fmtQps(s?.qpsPeak)} / ${fmtQps(s?.qpsAvg)}`, tone: 'accent' },
    { label: '流入 / 流出带宽', value: `${fmtMbps(s?.bandwidthInMbps)} / ${fmtMbps(s?.bandwidthOutMbps)}` },
    { label: '活跃连接数', value: fmtNum(s?.activeConns) },
    { label: '错误率（4xx+5xx）', value: `${s?.errorRate ?? '-'}%`, tone: errRate > 0 ? 'negative' : undefined },
    {
      label: '服务可用率',
      value: s?.availability == null ? '暂无数据' : `${s.availability.toFixed(2)}%`,
      tooltip: '按所选时间范围内节点探活成功次数 ÷ 总探测次数计算；没有探活样本时显示暂无数据。',
    },
  ];
});

function kpiClass(tone?: 'accent' | 'negative') {
  if (tone === 'accent') return 'text-primary';
  if (tone === 'negative') return 'text-destructive';
  return 'text-foreground';
}

/* ----------------------------- 趋势图：QPS（左轴）+ 带宽（右轴）双 Y 轴 ----------------------------- */
const trendOption = computed<EChartsOption>(() => {
  const c = CHART.value;
  const points = trends.value?.points ?? [];
  return {
    textStyle: { color: c.muted },
    tooltip: {
      trigger: 'axis',
      axisPointer: { type: 'cross' },
    },
    legend: { data: ['QPS', '流入带宽', '流出带宽', '平均延迟'], top: 0, textStyle: { color: c.muted } },
    grid: { ...CHART_GRID, bottom: 44 },
    xAxis: {
      type: 'category',
      data: points.map((p) => p.time),
      boundaryGap: false,
      axisLabel: { color: c.muted },
      axisLine: { lineStyle: { color: c.border } },
    },
    yAxis: [
      {
        type: 'value',
        name: 'QPS (req/s)',
        nameTextStyle: { color: c.muted },
        axisLabel: { color: c.muted, formatter: (v: number) => fmtNum(v) },
        splitLine: { lineStyle: { color: c.border } },
      },
      {
        type: 'value',
        name: '带宽 (Mbps)',
        nameTextStyle: { color: c.muted },
        splitLine: { show: false },
        axisLabel: { color: c.muted, formatter: (v: number) => (v >= 1000 ? `${(v / 1000).toFixed(1)}G` : `${v}M`) },
      },
    ],
    dataZoom: [
      { type: 'inside', start: 0, end: 100 },
      { type: 'slider', height: 16, bottom: 6 },
    ],
    series: [
      {
        name: 'QPS',
        type: 'line',
        smooth: true,
        symbol: 'none',
        yAxisIndex: 0,
        data: points.map((p) => p.qps),
        itemStyle: { color: c.primary },
        lineStyle: { width: 2 },
        areaStyle: { opacity: 0.1 },
      },
      {
        name: '流入带宽',
        type: 'line',
        smooth: true,
        symbol: 'none',
        yAxisIndex: 1,
        data: points.map((p) => p.inMbps),
        itemStyle: { color: c.foreground },
      },
      {
        name: '流出带宽',
        type: 'line',
        smooth: true,
        symbol: 'none',
        yAxisIndex: 1,
        data: points.map((p) => p.outMbps),
        itemStyle: { color: c.muted },
      },
      {
        name: '平均延迟',
        type: 'line',
        smooth: true,
        symbol: 'none',
        yAxisIndex: 1,
        data: points.map((p) => p.avgLatencyMs),
        // 与「流入带宽」同色，靠虚线区分：四条线不新增色相，靠线型。
        itemStyle: { color: c.foreground },
        lineStyle: { type: 'dashed', width: 1 },
      },
    ],
  };
});

/* ----------------------------- 状态码分布环形图 ----------------------------- */
/** 按大类聚合细分状态码明细，供 Tooltip 下钻展示 */
function detailTextOf(category: string): string {
  const details = metrics.value?.statusCodes?.details ?? [];
  const prefix = category.slice(0, 1);
  const matched = details.filter((d) => String(d.code).startsWith(prefix));
  if (matched.length === 0) return '';
  return matched.map((d) => `${d.code}: ${fmtNum(d.count)}`).join(' / ');
}

const statusOption = computed<EChartsOption>(() => {
  const c = CHART.value;
  const sc = metrics.value?.statusCodes;
  const data = [
    { name: '2xx 成功', value: sc?.c2xx ?? 0, itemStyle: { color: c.success } },
    { name: '3xx 重定向', value: sc?.c3xx ?? 0, itemStyle: { color: c.muted } },
    { name: '4xx 客户端错误', value: sc?.c4xx ?? 0, itemStyle: { color: c.warning } },
    { name: '5xx 服务端错误', value: sc?.c5xx ?? 0, itemStyle: { color: c.destructive } },
  ];
  const total = data.reduce((sum, d) => sum + d.value, 0) || 1;
  return {
    textStyle: { color: c.muted },
    tooltip: {
      trigger: 'item',
      formatter: (p: any) => {
        const details = detailTextOf(String(p.name));
        const lines = [
          `${p.marker}${p.name}`,
          `${fmtNum(p.value as number)}（${((p.value / total) * 100).toFixed(2)}%）`,
        ];
        if (details) lines.push(`细分：${details}`);
        return lines.join('<br/>');
      },
    },
    legend: {
      bottom: 0,
      textStyle: { color: c.muted },
      formatter: (name: string) => {
        const item = data.find((d) => d.name === name);
        if (!item) return name;
        return `${name}  ${fmtNum(item.value)}（${((item.value / total) * 100).toFixed(1)}%）`;
      },
    },
    graphic: [
      {
        type: 'text',
        left: 'center',
        top: '40%',
        style: {
          text: fmtNum(total),
          textAlign: 'center',
          fill: c.foreground,
          fontSize: 16,
          fontWeight: 500,
        },
      },
      {
        type: 'text',
        left: 'center',
        top: '52%',
        style: {
          text: '总请求数',
          textAlign: 'center',
          fill: c.muted,
          fontSize: 12,
        },
      },
    ],
    series: [
      {
        type: 'pie',
        radius: ['52%', '72%'],
        center: ['50%', '46%'],
        avoidLabelOverlap: true,
        itemStyle: { borderRadius: 4, borderColor: 'transparent', borderWidth: 2 },
        label: { show: false },
        data,
      },
    ],
  };
});

/* ----------------------------- 延迟分布 ----------------------------- */
const latencyBuckets = computed(() => metrics.value?.latency?.buckets ?? []);

const latencyOption = computed<EChartsOption>(() => {
  const c = CHART.value;
  return {
    textStyle: { color: c.muted },
    tooltip: { trigger: 'axis' },
    grid: CHART_GRID,
    xAxis: {
      type: 'category',
      data: latencyBuckets.value.map((b) => b.label),
      axisLabel: { color: c.muted },
      axisLine: { lineStyle: { color: c.border } },
    },
    yAxis: {
      type: 'value',
      axisLabel: { color: c.muted, formatter: (v: number) => fmtNum(v) },
      splitLine: { lineStyle: { color: c.border } },
    },
    series: [
      {
        name: '请求数',
        type: 'bar',
        barWidth: '52%',
        data: latencyBuckets.value.map((b) => b.count),
        itemStyle: { color: c.primary, borderRadius: [4, 4, 0, 0] },
      },
    ],
  };
});

/* ----------------------------- 表格列 ----------------------------- */
const domainColumns = [
  { title: '域名', dataIndex: 'domain', key: 'domain', ellipsis: true },
  { title: '请求数', dataIndex: 'requests', key: 'requests', width: 100, sorter: (a: any, b: any) => a.requests - b.requests },
  { title: '占比', dataIndex: 'percent', key: 'percent', width: 96 },
  { title: '平均延迟', dataIndex: 'avgLatencyMs', key: 'avgLatencyMs', width: 92 },
];

const routeColumns = [
  { title: '域名 / 路由', key: 'route', ellipsis: true },
  { title: '请求数', dataIndex: 'requests', key: 'requests', width: 96, sorter: (a: any, b: any) => a.requests - b.requests },
  { title: '占比', dataIndex: 'percent', key: 'percent', width: 96 },
  { title: '平均延迟', dataIndex: 'avgLatencyMs', key: 'avgLatencyMs', width: 92 },
];

const upstreamColumns = [
  { title: '上游组', dataIndex: 'name', key: 'name', ellipsis: true },
  { title: '中心', dataIndex: 'centerName', key: 'centerName', width: 120, ellipsis: true },
  { title: '策略', dataIndex: 'lbPolicy', key: 'lbPolicy', width: 118 },
  { title: '健康节点', key: 'healthy', width: 96 },
  { title: '在线率', dataIndex: 'onlineRate', key: 'onlineRate', width: 90 },
  { title: '状态', key: 'status', width: 84 },
];

const nodeColumns = [
  { title: '节点', dataIndex: 'name', key: 'name', ellipsis: true },
  { title: '中心', dataIndex: 'centerName', key: 'centerName', width: 120, ellipsis: true },
  { title: '状态', key: 'status', width: 88 },
  { title: 'CPU', key: 'cpu', width: 130 },
  { title: '内存', key: 'mem', width: 130 },
  { title: '连接数', dataIndex: 'conns', key: 'conns', width: 90, sorter: (a: any, b: any) => a.conns - b.conns },
];

const STATUS_TEXT: Record<string, { color: string; text: string }> = {
  degraded: { color: 'warning', text: '降级' },
  down: { color: 'error', text: '异常' },
  healthy: { color: 'success', text: '健康' },
  maintenance: { color: 'processing', text: '维护' },
  offline: { color: 'default', text: '离线' },
  online: { color: 'success', text: '在线' },
};

function statusOf(s: string) {
  return STATUS_TEXT[s] ?? { color: 'default', text: s };
}

const LB_TEXT: Record<string, string> = {
  consistent_hash: '一致性哈希',
  hash: '通用哈希',
  ip_hash: 'IP 哈希',
  least_conn: '最少连接',
  round_robin: '轮询',
};
</script>

<template>
  <Page title="控制面大盘" description="访问日志与节点遥测实时推送">
    <div class="flex flex-col gap-6">
      <!-- 联动筛选栏 -->
      <div class="flex flex-wrap items-center justify-between gap-4">
        <div class="flex flex-wrap items-center gap-4 text-xs text-muted-foreground">
          <span v-if="lastUpdated" class="orp-mono">更新于 {{ lastUpdated }}</span>
          <span class="inline-flex items-center gap-2">
            <span class="size-1.5 rounded-full" :class="streamDotClass"></span>
            <template v-if="streamPending">补齐中</template>
            <template v-else>{{ streamConnected ? '实时推送中' : '正在连接' }}</template>
          </span>
        </div>
        <div class="flex flex-wrap items-center gap-2">
          <Select
            v-model:value="centerId"
            :options="[{ id: 0, name: '全部中心' }, ...centers].map((c) => ({ label: c.name, value: c.id }))"
            class="w-40"
            show-search
            option-filter-prop="label"
            placeholder="全部中心"
            @change="debouncedLoad"
          />
          <Select
            v-model:value="range"
            :options="RANGE_OPTIONS"
            class="w-32"
            @change="debouncedLoad"
          />
          <Button size="small" :loading="loading" @click="load">重新连接</Button>
        </div>
      </div>

      <!-- 加载失败：入口只在筛选栏，这里只报状态 -->
      <Alert v-if="loadError" type="error" show-icon :message="streamError || '实时数据连接失败'" />

      <Spin :spinning="loading">
        <div class="flex flex-col gap-6">
          <!-- 指标卡 -->
          <div class="grid grid-cols-2 gap-4 lg:grid-cols-4">
            <Card
              v-for="(card, index) in cards"
              :key="card.label"
              size="small"
              :class="index >= 4 ? 'lg:col-span-2' : ''"
            >
              <Tooltip v-if="card.tooltip" :title="card.tooltip">
                <span class="inline-flex items-center gap-1 text-xs text-muted-foreground">
                  {{ card.label }}
                  <InfoCircleOutlined class="size-4" />
                </span>
              </Tooltip>
              <div v-else class="truncate text-xs text-muted-foreground">{{ card.label }}</div>
              <div
                v-if="card.value === '暂无数据'"
                class="mt-2 text-sm text-muted-foreground"
              >
                暂无探活样本
              </div>
              <div
                v-else
                class="orp-mono mt-2 text-2xl leading-none font-medium"
                :class="kpiClass(card.tone)"
              >
                {{ card.value }}
              </div>
            </Card>
          </div>

          <!-- 趋势图：QPS（左轴）与带宽（右轴）双 Y 轴 + DataZoom -->
          <Card size="small" title="QPS 与带宽趋势">
            <Empty
              v-if="!loading && (trends?.points ?? []).length === 0"
              :image="Empty.PRESENTED_IMAGE_SIMPLE"
              class="orp-empty"
              description="暂无监控数据"
            />
            <EChart v-else :option="trendOption" height="300px" />
          </Card>

          <!-- 状态码 + 延迟分布 + 延迟指标 -->
          <Row :gutter="[16, 16]">
            <Col :md="8" :xs="24">
              <Card size="small" title="HTTP 状态码分布" class="h-full">
                <Empty
                  v-if="!loading && totalStatus === 0"
                  :image="Empty.PRESENTED_IMAGE_SIMPLE"
                  class="orp-empty"
                  description="暂无监控数据"
                />
                <EChart v-else :option="statusOption" height="240px" />
              </Card>
            </Col>
            <Col :md="8" :xs="24">
              <Card size="small" title="响应延迟分布" class="h-full">
                <Empty
                  v-if="!loading && latencyBuckets.length === 0"
                  :image="Empty.PRESENTED_IMAGE_SIMPLE"
                  class="orp-empty"
                  description="暂无监控数据"
                />
                <EChart v-else :option="latencyOption" height="240px" />
              </Card>
            </Col>
            <Col :md="8" :xs="24">
              <Card size="small" title="延迟分位指标" class="h-full">
                <div class="flex h-full flex-col justify-center gap-4">
                  <div class="flex items-baseline justify-between gap-4">
                    <span class="text-sm text-muted-foreground">P50 平均延迟</span>
                    <span class="orp-mono text-base font-medium text-foreground">
                      {{ metrics?.latency?.p50Ms ?? '-' }} ms
                    </span>
                  </div>
                  <div class="flex items-baseline justify-between gap-4">
                    <span class="text-sm text-muted-foreground">P95 延迟</span>
                    <span class="orp-mono text-base font-medium text-foreground">
                      {{ metrics?.latency?.p95Ms ?? '-' }} ms
                    </span>
                  </div>
                  <div class="flex items-baseline justify-between gap-4">
                    <span class="text-sm text-muted-foreground">P99 延迟</span>
                    <span class="orp-mono text-base font-medium text-foreground">
                      {{ metrics?.latency?.p99Ms ?? '-' }} ms
                    </span>
                  </div>
                </div>
              </Card>
            </Col>
          </Row>

          <!-- Top 排行 -->
          <Row :gutter="[16, 16]">
            <Col :md="12" :xs="24">
              <Card size="small" title="Top 域名请求排行">
                <Table
                  :columns="domainColumns"
                  :data-source="rankings?.domains ?? []"
                  :pagination="false"
                  size="small"
                  row-key="domain"
                >
                  <template #bodyCell="{ column, record }">
                    <template v-if="column.key === 'requests'">
                      <span class="orp-mono">{{ fmtNum(record.requests) }}</span>
                    </template>
                    <template v-else-if="column.key === 'avgLatencyMs'">
                      <span class="orp-mono">{{ record.avgLatencyMs }} ms</span>
                    </template>
                    <template v-else-if="column.key === 'percent'">
                      <div class="flex items-center gap-2">
                        <Progress
                          :percent="record.percent"
                          :show-info="false"
                          :stroke-width="4"
                          class="flex-1"
                          size="small"
                        />
                        <span class="orp-mono text-right text-xs text-muted-foreground">{{ record.percent }}%</span>
                      </div>
                    </template>
                  </template>
                  <template #emptyText>
                    <Empty
                      :image="Empty.PRESENTED_IMAGE_SIMPLE"
                      class="orp-empty"
                      description="暂无监控数据"
                    />
                  </template>
                </Table>
              </Card>
            </Col>
            <Col :md="12" :xs="24">
              <Card size="small" title="Top 路由请求排行">
                <Table
                  :columns="routeColumns"
                  :data-source="rankings?.routes ?? []"
                  :pagination="false"
                  size="small"
                  row-key="path"
                >
                  <template #bodyCell="{ column, record }">
                    <template v-if="column.key === 'route'">
                      <div class="truncate">
                        <div class="text-xs text-muted-foreground">{{ record.domain }}</div>
                        <span class="font-medium">{{ record.path }}</span>
                      </div>
                    </template>
                    <template v-else-if="column.key === 'requests'">
                      <span class="orp-mono">{{ fmtNum(record.requests) }}</span>
                    </template>
                    <template v-else-if="column.key === 'avgLatencyMs'">
                      <span class="orp-mono">{{ record.avgLatencyMs }} ms</span>
                    </template>
                    <template v-else-if="column.key === 'percent'">
                      <div class="flex items-center gap-2">
                        <Progress
                          :percent="record.percent"
                          :show-info="false"
                          :stroke-width="4"
                          class="flex-1"
                          size="small"
                        />
                        <span class="orp-mono text-right text-xs text-muted-foreground">{{ record.percent }}%</span>
                      </div>
                    </template>
                  </template>
                  <template #emptyText>
                    <Empty
                      :image="Empty.PRESENTED_IMAGE_SIMPLE"
                      class="orp-empty"
                      description="暂无监控数据"
                    />
                  </template>
                </Table>
              </Card>
            </Col>
          </Row>

          <!-- Upstream 健康 + 节点负载 -->
          <Row :gutter="[16, 16]">
            <Col :md="12" :xs="24">
              <Card size="small" title="上游服务器组健康状态">
                <template #extra>
                  <span class="text-xs text-muted-foreground">
                    健康 <span class="orp-mono">{{ metrics?.upstreamHealth?.healthy ?? 0 }}</span>
                    · 降级 <span class="orp-mono">{{ metrics?.upstreamHealth?.degraded ?? 0 }}</span>
                    · 异常 <span class="orp-mono">{{ metrics?.upstreamHealth?.down ?? 0 }}</span>
                  </span>
                </template>
                <Table
                  :columns="upstreamColumns"
                  :data-source="metrics?.upstreamHealth?.groups ?? []"
                  :pagination="false"
                  :scroll="{ y: 260 }"
                  size="small"
                  row-key="name"
                >
                  <template #bodyCell="{ column, record }">
                    <template v-if="column.key === 'lbPolicy'">
                      {{ LB_TEXT[record.lbPolicy] ?? record.lbPolicy }}
                    </template>
                    <template v-else-if="column.key === 'healthy'">
                      <span class="orp-mono">{{ record.healthyCount }} / {{ record.total }}</span>
                    </template>
                    <template v-else-if="column.key === 'onlineRate'">
                      <span class="orp-mono">{{ record.onlineRate }}%</span>
                    </template>
                    <template v-else-if="column.key === 'status'">
                      <Tag :color="statusOf(record.status).color">
                        {{ statusOf(record.status).text }}
                      </Tag>
                    </template>
                  </template>
                  <template #emptyText>
                    <Empty
                      :image="Empty.PRESENTED_IMAGE_SIMPLE"
                      class="orp-empty"
                      description="暂无监控数据"
                    />
                  </template>
                </Table>
              </Card>
            </Col>
            <Col :md="12" :xs="24">
              <Card size="small" title="节点实例负载概览">
                <Table
                  :columns="nodeColumns"
                  :data-source="metrics?.nodeLoad ?? []"
                  :pagination="false"
                  :scroll="{ y: 260 }"
                  size="small"
                  row-key="name"
                >
                  <template #bodyCell="{ column, record }">
                    <template v-if="column.key === 'status'">
                      <Tag :color="statusOf(record.status).color">
                        {{ statusOf(record.status).text }}
                      </Tag>
                    </template>
                    <template v-else-if="column.key === 'cpu'">
                      <Progress
                        :percent="record.cpuPercent"
                        :status="record.cpuPercent > 80 ? 'exception' : 'normal'"
                        size="small"
                      />
                    </template>
                    <template v-else-if="column.key === 'mem'">
                      <Progress
                        :percent="record.memPercent"
                        :status="record.memPercent > 85 ? 'exception' : 'normal'"
                        size="small"
                      />
                    </template>
                    <template v-else-if="column.key === 'conns'">
                      <span class="orp-mono">{{ fmtNum(record.conns) }}</span>
                    </template>
                  </template>
                  <template #emptyText>
                    <Empty
                      :image="Empty.PRESENTED_IMAGE_SIMPLE"
                      class="orp-empty"
                      description="暂无监控数据"
                    />
                  </template>
                </Table>
              </Card>
            </Col>
          </Row>
        </div>
      </Spin>
    </div>
  </Page>
</template>