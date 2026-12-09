<script lang="ts" setup>
import type { VxeGridProps } from '#/adapter/vxe-table';
import type { NodeItem, NodeStatus } from '#/api';
import type { Tone } from '#/utils/status';

import { onMounted, ref, watch } from 'vue';
import { useRouter } from 'vue-router';

import { Page, useVbenDrawer, useVbenModal } from '@vben/common-ui';

import {
  Button,
  Card,
  Dropdown,
  Empty,
  Input,
  Menu,
  MenuItem,
  Pagination,
  Radio,
  Select,
  Spin,
  Tooltip,
} from 'ant-design-vue';
import dayjs from 'dayjs';

import { useVbenVxeGrid } from '#/adapter/vxe-table';
import { deleteNodeApi, listCentersApi, listNodesApi } from '#/api';
import { resolveOwnershipKind } from '#/utils/home-path';
import {
  healthMeta,
  NODE_STATUS_OPTIONS,
  nodeStatusMeta,
  TONE_DOT,
  TONE_TEXT,
} from '#/utils/status';
import { confirmRemoval, EMPTY_VALUE } from '#/utils/ui';
import ChannelGuide from '#/views/config-publish/channel-guide.vue';

import AgentBootstrapModal from './agent-bootstrap-modal.vue';
import NodeFormModal from './form-modal.vue';
import NodeLatencyDrawer from './latency-drawer.vue';
import NodeMetricsDrawer from './metrics-drawer.vue';
import NodeStatusModal from './status-modal.vue';

defineOptions({ name: 'NodeManagement' });

const router = useRouter();

const viewMode = ref<'card' | 'table'>('card');
const centerId = ref<'all' | number>('all');
const status = ref<NodeStatus | undefined>();
const searchKeyword = ref('');
const keyword = ref('');
const centerOptions = ref<Array<{ label: string; value: 'all' | number }>>([
  { label: '全部中心', value: 'all' },
]);
const cardItems = ref<NodeItem[]>([]);
const cardTotal = ref(0);
const cardPage = ref(1);
const cardPageSize = ref(20);
const cardLoading = ref(false);
let cardRequestId = 0;
const quickBootstrapAfterCreate = ref(false);

/** 响应延迟分级阈值（ms）：高于预警值转黄，高于告警值转红 */
const LATENCY_WARN_MS = 300;
const LATENCY_CRITICAL_MS = 500;

/** 时间统一按本地时区呈现，空值给占位符 */
function formatDateTime(value?: null | string): string {
  if (!value) return EMPTY_VALUE;
  const parsed = dayjs(value);
  return parsed.isValid() ? parsed.format('YYYY-MM-DD HH:mm:ss') : EMPTY_VALUE;
}

function latencyTone(ms?: null | number): Tone {
  if (ms == null) return 'neutral';
  if (ms > LATENCY_CRITICAL_MS) return 'danger';
  if (ms > LATENCY_WARN_MS) return 'warning';
  return 'success';
}

function formatLatency(ms?: null | number): string {
  return ms == null ? EMPTY_VALUE : `${ms} ms`;
}

function displayWeight(weight?: null | number): number {
  return weight ?? 10;
}

/** 架构层级由节点元数据下发，缺省时统一显示占位符 */
function layerValue(row: NodeItem): string {
  const value = (row as NodeItem & { layer?: string }).layer;
  return value ? value : EMPTY_VALUE;
}

function hasLayer(row: NodeItem): boolean {
  return layerValue(row) !== EMPTY_VALUE;
}

async function loadCenters() {
  try {
    const result = await listCentersApi({ page: 1, pageSize: 200 });
    centerOptions.value = [
      { label: '全部中心', value: 'all' },
      ...result.items.map((item) => ({ label: item.name, value: item.id })),
    ];
  } catch {
    // 错误提示由请求拦截器统一处理
  }
}

async function loadCards() {
  const requestId = ++cardRequestId;
  cardLoading.value = true;
  try {
    const result = await listNodesApi({
      centerId: centerId.value === 'all' ? undefined : centerId.value,
      keyword: keyword.value || undefined,
      page: cardPage.value,
      pageSize: cardPageSize.value,
      status: status.value,
    });
    if (requestId !== cardRequestId) return;
    if (result.items.length === 0 && result.total > 0 && cardPage.value > 1) {
      cardPage.value -= 1;
      await loadCards();
      return;
    }
    cardItems.value = result.items;
    cardTotal.value = result.total;
  } catch {
    if (requestId !== cardRequestId) return;
    cardItems.value = [];
    cardTotal.value = 0;
  } finally {
    if (requestId === cardRequestId) cardLoading.value = false;
  }
}

function refresh() {
  if (viewMode.value === 'card') void loadCards();
  else gridApi.query();
}

function onFilterChange() {
  cardPage.value = 1;
  refresh();
}

function onSearch() {
  keyword.value = searchKeyword.value.trim();
  onFilterChange();
}

function onReset() {
  centerId.value = 'all';
  status.value = undefined;
  searchKeyword.value = '';
  keyword.value = '';
  onFilterChange();
}

function onCardPageChange(page: number, pageSize: number) {
  cardPage.value = page;
  cardPageSize.value = pageSize;
  void loadCards();
}

onMounted(() => {
  void loadCenters();
  void loadCards();
});
watch(viewMode, (mode) => {
  if (mode === 'card') void loadCards();
});

const gridOptions: VxeGridProps<NodeItem> = {
  columns: [
    { title: '序号', type: 'seq', width: 60 },
    { field: 'name', minWidth: 130, title: '节点名称' },
    { field: 'host', title: '主机地址', width: 120 },
    {
      field: 'status',
      slots: { default: 'status' },
      title: '运行状态',
      width: 110,
    },
    {
      field: 'healthStatus',
      slots: { default: 'health' },
      title: '健康状态',
      titleHelp: {
        content:
          '已接入 Node Agent 的节点依据最近 2 分钟心跳和 OpenResty 进程状态显示；其他节点每 10 秒主动探测，最近 3 次全部成功为在线、部分失败为不稳定、全部失败为离线。',
      },
      width: 100,
    },
    {
      field: 'lastLatencyMs',
      slots: { default: 'latency' },
      title: '响应延迟',
      titleHelp: {
        content: `最近一次成功探活的往返延迟（RTT）。高于 ${LATENCY_WARN_MS}ms 预警，高于 ${LATENCY_CRITICAL_MS}ms 告警；探活超时不可达时展示 ${EMPTY_VALUE}。`,
      },
      width: 100,
    },
    {
      field: 'lastCheckedAt',
      slots: { default: 'lastCheckedAt' },
      title: '最近检查',
      width: 160,
    },
    {
      field: 'weight',
      slots: { default: 'weight' },
      title: '下发权重',
      titleHelp: {
        content:
          '权重分批下发时的排序依据：低权重实例优先金丝雀灰度验证（1-100，默认 10）。',
      },
      width: 100,
    },
    {
      field: 'layer',
      slots: { default: 'layer' },
      title: '架构层级',
      titleHelp: {
        content:
          '架构层级体系：蓝真相源＝控制面权威元数据（唯一事实来源）；真动态＝Lua 运行时热生效；半动态＝Reload 平滑重载；静态层＝需重启节点生效。',
      },
      minWidth: 120,
    },
    { field: 'centerName', title: '所属中心', width: 130 },
    { field: 'activeVersion', title: '活动版本', width: 100 },
    { field: 'osInfo', minWidth: 200, showOverflow: true, title: '系统信息' },
    {
      field: 'controlEndpoint',
      minWidth: 200,
      showOverflow: true,
      title: '通信端点',
    },
    {
      field: 'action',
      fixed: 'right',
      slots: { default: 'action' },
      title: '操作',
      width: 240,
    },
  ],
  emptyText: '暂无节点',
  height: 'auto',
  minHeight: 480,
  pagerConfig: {},
  proxyConfig: {
    ajax: {
      query: async ({ page }) => {
        return await listNodesApi({
          centerId: centerId.value === 'all' ? undefined : centerId.value,
          keyword: keyword.value || undefined,
          page: page.currentPage,
          pageSize: page.pageSize,
          status: status.value,
        });
      },
    },
  },
  toolbarConfig: { custom: true, refresh: false, zoom: true },
};

const [Grid, gridApi] = useVbenVxeGrid({ gridOptions });

const [NodeForm, nodeFormApi] = useVbenModal({
  connectedComponent: NodeFormModal,
});
const [StatusModal, statusApi] = useVbenModal({
  connectedComponent: NodeStatusModal,
});
const [AgentBootstrap, agentBootstrapApi] = useVbenModal({
  connectedComponent: AgentBootstrapModal,
});
const [MetricsDrawer, metricsDrawerApi] = useVbenDrawer({
  connectedComponent: NodeMetricsDrawer,
});
const [LatencyDrawer, latencyDrawerApi] = useVbenDrawer({
  connectedComponent: NodeLatencyDrawer,
});

function onCreate() {
  quickBootstrapAfterCreate.value = false;
  nodeFormApi.setData({ record: undefined }).open();
}

function onQuickBootstrap() {
  quickBootstrapAfterCreate.value = true;
  nodeFormApi.setData({ record: undefined }).open();
}

function onNodeFormSuccess(record?: NodeItem) {
  refresh();
  if (quickBootstrapAfterCreate.value && record) {
    agentBootstrapApi.setData({ record }).open();
  }
  quickBootstrapAfterCreate.value = false;
}

function onEdit(row: NodeItem) {
  nodeFormApi.setData({ record: row }).open();
}

function onAgentBootstrap(row: NodeItem) {
  agentBootstrapApi.setData({ record: row }).open();
}

function onMetrics(row: NodeItem) {
  metricsDrawerApi.setData({ record: row }).open();
}

function onLatency(row: NodeItem) {
  latencyDrawerApi.setData({ record: row }).open();
}

function onLogs(row: NodeItem) {
  router.push({ path: '/log', query: { target: `node:${row.id}` } });
}

// 下钻：节点 → 站点。单机版站点按节点归属，直接进站点列表；
// 集群/多中心仍按中心归属，带中心筛选进入。
async function onSites(row: NodeItem) {
  const kind = await resolveOwnershipKind();
  if (kind === 'node') {
    router.push('/http');
    return;
  }
  router.push({ path: '/http', query: { centerId: String(row.centerId) } });
}

function onStatusClick(row: NodeItem) {
  statusApi.setData({ record: row }).open();
}

function onDelete(row: NodeItem) {
  confirmRemoval({
    detail: '删除前请确认节点已下线，删除后不可恢复',
    label: `节点「${row.name}」`,
    onOk: async () => {
      await deleteNodeApi(row.id);
      refresh();
    },
  });
}

interface RowAction {
  key: string;
  label: string;
  code: string;
  danger?: boolean;
  onClick: (row: NodeItem) => void;
}

/** 卡片与列表共用同一动作集合与顺序，避免两套入口漂移 */
const ROW_ACTIONS: RowAction[] = [
  { code: 'orp:read', key: 'metrics', label: '指标', onClick: onMetrics },
  { code: 'orp:read', key: 'latency', label: '延迟趋势', onClick: onLatency },
  { code: 'orp:read', key: 'logs', label: '日志', onClick: onLogs },
  { code: 'orp:read', key: 'sites', label: '站点', onClick: onSites },
  {
    code: 'orp:node:operate',
    key: 'bootstrap',
    label: '快速接入',
    onClick: onAgentBootstrap,
  },
  { code: 'orp:config:write', key: 'edit', label: '编辑', onClick: onEdit },
  {
    code: 'orp:config:write',
    danger: true,
    key: 'remove',
    label: '删除',
    onClick: onDelete,
  },
];
const PRIMARY_ACTIONS = ROW_ACTIONS.slice(0, 3);
const MORE_ACTIONS = ROW_ACTIONS.slice(3);
</script>

<template>
  <Page
    auto-content-height
    description="按中心登记与管理网关数据面节点实例。"
    title="节点实例管理"
  >
    <div class="flex h-full min-h-0 flex-col gap-6">
      <div
        class="flex flex-col gap-3 2xl:flex-row 2xl:items-center 2xl:justify-between"
      >
        <div class="flex flex-wrap items-center gap-2">
          <Select
            v-model:value="centerId"
            :options="centerOptions"
            class="w-40"
            option-filter-prop="label"
            show-search
            @change="onFilterChange"
          />
          <Select
            v-model:value="status"
            :options="NODE_STATUS_OPTIONS"
            allow-clear
            class="w-36"
            placeholder="按运行状态筛选"
            @change="onFilterChange"
          />
          <Input
            v-model:value="searchKeyword"
            allow-clear
            class="w-56"
            placeholder="按节点名称或主机地址筛选"
            @press-enter="onSearch"
          />
          <Button type="primary" @click="onSearch">搜索</Button>
          <Button @click="onReset">重置</Button>
        </div>
        <div class="flex flex-wrap items-center justify-end gap-2">
          <Button @click="refresh">刷新</Button>
          <Radio.Group
            v-model:value="viewMode"
            aria-label="节点展示方式"
            button-style="solid"
          >
            <Radio.Button value="card">卡片视图</Radio.Button>
            <Radio.Button value="table">列表视图</Radio.Button>
          </Radio.Group>
          <Button
            v-access:code="'orp:config:write'"
            type="primary"
            @click="onCreate"
          >
            注册节点
          </Button>
          <Button v-access:code="'orp:node:operate'" @click="onQuickBootstrap">
            快速接入
          </Button>
        </div>
      </div>
      <ChannelGuide compact />

      <div v-if="viewMode === 'card'" class="flex min-h-0 flex-1 flex-col gap-4">
        <Spin :spinning="cardLoading" class="min-h-0 flex-1 overflow-y-auto">
          <div
            v-if="cardItems.length"
            class="grid grid-cols-1 gap-4 md:grid-cols-2 xl:grid-cols-3"
          >
            <Card
              v-for="node in cardItems"
              :key="node.id"
              class="h-full"
              size="small"
            >
              <template #title>
                <span class="block truncate" :title="node.name">
                  {{ node.name }}
                </span>
              </template>
              <template #extra>
                <Tooltip title="点击修改运行状态">
                  <button
                    v-access:code="'orp:node:operate'"
                    class="inline-flex cursor-pointer items-center gap-1.5 rounded px-1 text-xs transition-colors hover:bg-accent"
                    :data-status="node.status"
                    data-status-pill
                    type="button"
                    @click="onStatusClick(node)"
                  >
                    <span
                      class="size-1.5 shrink-0 rounded-full"
                      :class="TONE_DOT[nodeStatusMeta(node.status).tone]"
                    ></span>
                    <span class="text-foreground">
                      {{ nodeStatusMeta(node.status).label }}
                    </span>
                  </button>
                </Tooltip>
              </template>
              <div class="space-y-3 text-sm">
                <div class="flex justify-between gap-3">
                  <span class="shrink-0 text-muted-foreground">主机地址</span>
                  <span class="orp-mono break-all text-right">
                    {{ node.host }}
                  </span>
                </div>
                <div class="flex justify-between gap-3">
                  <span class="shrink-0 text-muted-foreground">所属中心</span>
                  <span class="text-right">
                    {{ node.centerName || EMPTY_VALUE }}
                  </span>
                </div>
                <div class="flex items-center justify-between gap-3">
                  <span class="shrink-0 text-muted-foreground">健康状态</span>
                  <Tooltip
                    :title="
                      node.healthRule ??
                      '最近 3 次探测：全部成功为在线，部分失败为不稳定，全部失败为离线'
                    "
                  >
                    <span
                      class="inline-flex cursor-help items-center gap-1.5 text-xs"
                    >
                      <span
                        class="size-1.5 shrink-0 rounded-full"
                        :class="
                          TONE_DOT[healthMeta(node.healthStatus).tone]
                        "
                      ></span>
                      <span class="text-foreground">
                        {{ healthMeta(node.healthStatus).label }}
                      </span>
                    </span>
                  </Tooltip>
                </div>
                <div class="flex items-baseline justify-between gap-3">
                  <span class="shrink-0 text-muted-foreground">响应延迟</span>
                  <span
                    class="orp-mono text-xs"
                    :class="TONE_TEXT[latencyTone(node.lastLatencyMs)]"
                  >
                    {{ formatLatency(node.lastLatencyMs) }}
                  </span>
                </div>
                <div class="flex justify-between gap-3">
                  <span class="shrink-0 text-muted-foreground">活动版本</span>
                  <span class="orp-mono text-right">
                    {{ node.activeVersion || EMPTY_VALUE }}
                  </span>
                </div>
                <div class="flex items-baseline justify-between gap-3">
                  <span class="shrink-0 text-muted-foreground">下发权重</span>
                  <span class="inline-flex items-baseline gap-1">
                    <span class="orp-mono">W{{ displayWeight(node.weight) }}</span>
                    <span class="text-xs text-muted-foreground">倍</span>
                  </span>
                </div>
                <div class="flex justify-between gap-3">
                  <span class="shrink-0 text-muted-foreground">最近检查</span>
                  <span class="orp-mono text-xs text-right">
                    {{ formatDateTime(node.lastCheckedAt) }}
                  </span>
                </div>
                <div class="flex justify-between gap-3">
                  <span class="shrink-0 text-muted-foreground">系统信息</span>
                  <span class="line-clamp-1 text-right" :title="node.osInfo">
                    {{ node.osInfo || EMPTY_VALUE }}
                  </span>
                </div>
                <div class="flex justify-between gap-3">
                  <span class="shrink-0 text-muted-foreground">通信端点</span>
                  <span class="truncate text-right" :title="node.controlEndpoint">
                    {{ node.controlEndpoint || EMPTY_VALUE }}
                  </span>
                </div>
                <div
                  class="flex flex-wrap items-center justify-end gap-1 border-t border-border pt-2"
                >
                  <Button
                    v-for="action in PRIMARY_ACTIONS"
                    :key="action.key"
                    v-access:code="action.code"
                    size="small"
                    type="link"
                    @click="action.onClick(node)"
                  >
                    {{ action.label }}
                  </Button>
                  <Dropdown :trigger="['click']">
                    <Button size="small" type="link">更多</Button>
                    <template #overlay>
                      <Menu>
                        <MenuItem
                          v-for="action in MORE_ACTIONS"
                          :key="action.key"
                          v-access:code="action.code"
                          :danger="action.danger"
                          @click="action.onClick(node)"
                        >
                          {{ action.label }}
                        </MenuItem>
                      </Menu>
                    </template>
                  </Dropdown>
                </div>
              </div>
            </Card>
          </div>
          <Empty
            v-else-if="!cardLoading"
            :image="Empty.PRESENTED_IMAGE_SIMPLE"
            class="orp-empty"
            description="暂无节点"
          />
        </Spin>
        <div v-if="cardTotal > 0" class="flex justify-end">
          <Pagination
            :current="cardPage"
            :page-size="cardPageSize"
            :total="cardTotal"
            :show-total="(total: number) => `共 ${total} 个`"
            show-size-changer
            @change="onCardPageChange"
          />
        </div>
      </div>
      <Grid v-else class="min-h-0 flex-1" table-title="节点列表">
        <template #status="{ row }">
          <Tooltip title="点击修改运行状态">
            <button
              v-access:code="'orp:node:operate'"
              class="inline-flex cursor-pointer items-center gap-1.5 rounded px-1 text-xs transition-colors hover:bg-accent"
              :data-status="row.status"
              data-status-pill
              type="button"
              @click="onStatusClick(row)"
            >
              <span
                class="size-1.5 shrink-0 rounded-full"
                :class="TONE_DOT[nodeStatusMeta(row.status).tone]"
              ></span>
              <span class="text-foreground">
                {{ nodeStatusMeta(row.status).label }}
              </span>
            </button>
          </Tooltip>
        </template>
        <template #health="{ row }">
          <Tooltip
            :title="
              row.healthRule ??
              '已接入 Agent 时依据心跳和 OpenResty 进程状态；其他节点依据最近 3 次主动探测结果'
            "
          >
            <span class="inline-flex cursor-help items-center gap-1.5 text-xs">
              <span
                class="size-1.5 shrink-0 rounded-full"
                :class="TONE_DOT[healthMeta(row.healthStatus).tone]"
              ></span>
              <span class="text-foreground">
                {{ healthMeta(row.healthStatus).label }}
              </span>
            </span>
          </Tooltip>
        </template>
        <template #latency="{ row }">
          <span
            class="orp-mono text-xs"
            :class="TONE_TEXT[latencyTone(row.lastLatencyMs)]"
          >
            {{ formatLatency(row.lastLatencyMs) }}
          </span>
        </template>
        <template #lastCheckedAt="{ row }">
          <span class="orp-mono text-xs">{{ formatDateTime(row.lastCheckedAt) }}</span>
        </template>
        <template #weight="{ row }">
          <span class="inline-flex items-baseline gap-1">
            <span class="orp-mono">W{{ displayWeight(row.weight) }}</span>
            <span class="text-xs text-muted-foreground">倍</span>
          </span>
        </template>
        <template #layer="{ row }">
          <Tooltip
            v-if="hasLayer(row)"
            title="架构层级体系：蓝真相源＝控制面权威元数据；真动态＝Lua 运行时热生效；半动态＝Reload 平滑重载；静态层＝需重启节点生效。"
          >
            <span class="cursor-help text-xs text-muted-foreground">
              {{ layerValue(row) }}
            </span>
          </Tooltip>
          <span v-else class="text-xs text-muted-foreground">
            {{ EMPTY_VALUE }}
          </span>
        </template>
        <template #action="{ row }">
          <Button
            v-for="action in PRIMARY_ACTIONS"
            :key="action.key"
            v-access:code="action.code"
            size="small"
            type="link"
            @click="action.onClick(row)"
          >
            {{ action.label }}
          </Button>
          <Dropdown :trigger="['click']">
            <Button size="small" type="link">更多</Button>
            <template #overlay>
              <Menu>
                <MenuItem
                  v-for="action in MORE_ACTIONS"
                  :key="action.key"
                  v-access:code="action.code"
                  :danger="action.danger"
                  @click="action.onClick(row)"
                >
                  {{ action.label }}
                </MenuItem>
              </Menu>
            </template>
          </Dropdown>
        </template>
      </Grid>
    </div>
    <NodeForm @success="onNodeFormSuccess" />
    <AgentBootstrap />
    <StatusModal @success="refresh" />
    <MetricsDrawer />
    <LatencyDrawer @refresh="refresh" />
  </Page>
</template>