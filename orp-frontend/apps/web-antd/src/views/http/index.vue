<script lang="ts" setup>
import type { VbenFormProps } from '#/adapter/form';
import type { VxeGridProps } from '#/adapter/vxe-table';
import type { HttpListener } from '#/api';

import { onMounted, ref, watch } from 'vue';
import { useRoute, useRouter } from 'vue-router';

import { Page, useVbenDrawer, useVbenModal } from '@vben/common-ui';

import {
  Button,
  Dropdown,
  Empty,
  Input,
  InputNumber,
  Menu,
  MenuItem,
  message,
  Radio,
  Spin,
  Switch,
  Tag,
  Tooltip,
} from 'ant-design-vue';

import { useVbenVxeGrid } from '#/adapter/vxe-table';
import {
  createRateProfileApi,
  deleteHttpListenerApi,
  deleteRateProfileApi,
  getDashboardTopRankingsApi,
  listCentersApi,
  listHttpListenersApi,
  listNodesApi,
  listRateProfilesApi,
  updateHttpListenerApi,
  updateRateProfileApi,
} from '#/api';
import { useViewMode } from '#/composables/use-view-mode';
import { resolveOwnershipKind } from '#/utils/home-path';
import { confirmRemoval, EMPTY_VALUE } from '#/utils/ui';

import HttpDirectivesModal from './directives-modal.vue';
import HttpFormModal from './form-modal.vue';
import HttpRoutesDrawer from './routes-drawer.vue';

defineOptions({ name: 'HttpTrafficManagement' });

const router = useRouter();
const route = useRoute();

// 站点归属按安装模式走：单机版按节点归属，其余按中心归属。
const ownership = ref<'center' | 'node'>('center');
const ownerName = ref('本机节点');

onMounted(async () => {
  ownership.value = await resolveOwnershipKind();
  if (ownership.value === 'node') {
    try {
      const result = await listNodesApi({ page: 1, pageSize: 50 });
      ownerName.value = result.items?.[0]?.name ?? '本机节点';
    } catch {
      // 节点信息取不到时保留占位文案
    }
  }
});

const { isExpert } = useViewMode();

/** 卡片视图：站点列表的另一种呈现，统计来自大盘「今日」事件 */
const viewMode = ref<'card' | 'table'>('card');
const cardLoading = ref(false);
const cardItems = ref<HttpListener[]>([]);
const siteStats = ref<Record<string, { blocked: number; requests: number }>>({});

/** 站点模式只表达服务状态：防护=正常，观察=中性，维护=待处理 */
const MODE_META: Record<string, { label: string; tag?: 'success' | 'warning' }> = {
  maintenance: { label: '维护模式', tag: 'warning' },
  observe: { label: '观察模式' },
  protect: { label: '拦截模式', tag: 'success' },
};

function modeMeta(mode?: string) {
  return MODE_META[mode ?? 'protect'] ?? MODE_META.protect!;
}

function siteInitial(site: HttpListener) {
  const source = (site.name || site.domain || '?').trim();
  return source.slice(0, 1).toUpperCase();
}

function siteStat(site: HttpListener) {
  return siteStats.value[site.domain] ?? { blocked: 0, requests: 0 };
}

function siteRestrictions(site: HttpListener) {
  const tags: string[] = [];
  if (site.tlsCertId) tags.push('TLS');
  if (site.ipPolicy?.enabled && (site.ipPolicy.allowList?.length || site.ipPolicy.denyList?.length)) {
    tags.push('IP 名单');
  }
  if (site.accessWindows?.length) tags.push('访问时间');
  if (site.rateLimit?.enabled) tags.push('限流');
  const apiEntries = site.apiInventory?.enabled ? (site.apiInventory.entries?.length ?? 0) : 0;
  if (site.geoPolicy?.enabled) tags.push(`地理位置 ${site.geoPolicy.countries?.length ?? 0} 国`);
  if (apiEntries > 0) tags.push(`API 名单 ${apiEntries} 条`);
  else if (site.strictInventory) tags.push('API 名单');
  return tags;
}

async function loadCards() {
  cardLoading.value = true;
  try {
    const [sites, rankings] = await Promise.all([
      listHttpListenersApi({ page: 1, pageSize: 200 }),
      getDashboardTopRankingsApi({ range: 'today' }).catch(() => ({ domains: [], routes: [] })),
    ]);
    cardItems.value = sites.items ?? [];
    const stats: Record<string, { blocked: number; requests: number }> = {};
    for (const row of rankings.domains ?? []) {
      stats[row.domain] = {
        blocked: row.blocked ?? 0,
        requests: row.requests ?? 0,
      };
    }
    siteStats.value = stats;
  } catch {
    // 错误提示由请求拦截器统一处理
  } finally {
    cardLoading.value = false;
  }
}

onMounted(() => {
  if (viewMode.value === 'card') loadCards();
});

watch(viewMode, (mode) => {
  if (mode === 'card') loadCards();
});

/** 点卡片/列表的模式徽标切换模式 */
const modeSite = ref<HttpListener>();
const modeDraft = ref<'maintenance' | 'observe' | 'protect'>('protect');
const modePageHtml = ref('');
const modeRetryAfter = ref(60);
const modeAllowlistText = ref('');

const MAINTENANCE_TEMPLATE = `<!doctype html>
<html lang="zh-CN">
  <head>
    <meta charset="utf-8" />
    <meta name="viewport" content="width=device-width, initial-scale=1" />
    <title>{{siteName}} 正在维护</title>
    <style>
      :root { --foreground: #18181b; --muted: #f4f4f5; --muted-foreground: #71717a; --border: #e4e4e7; --primary: #0d6e63; }
      body { margin: 0; min-height: 100vh; display: flex; align-items: center; justify-content: center; font-family: system-ui, -apple-system, "PingFang SC", sans-serif; background: var(--muted); color: var(--foreground); }
      .card { max-width: 520px; padding: 40px; text-align: center; border: 1px solid var(--border); border-radius: 12px; background: #fff; }
      h1 { margin: 0 0 12px; font-size: 26px; }
      p { margin: 8px 0; color: var(--muted-foreground); line-height: 1.7; }
      code { color: var(--primary); }
    </style>
  </head>
  <body>
    <div class="card">
      <h1>{{siteName}} 正在维护</h1>
      <p>站点 <code>{{domain}}</code> 正在进行计划内维护，预计很快恢复。</p>
      <p>请在 <code>{{retryAfterSec}}</code> 秒后重试。</p>
    </div>
  </body>
</html>`;

const MODE_CARDS = [
  {
    desc: '命中 IP 名单、API 名单或访问时段之外的请求直接拒绝，其余照常转发',
    dot: 'bg-success',
    title: '拦截模式',
    value: 'protect' as const,
  },
  {
    desc: '策略只记录不拒绝，先在响应头与访问日志里看命中情况，确认后再切拦截',
    dot: 'bg-muted-foreground/60',
    title: '观察模式',
    value: 'observe' as const,
  },
  {
    desc: '暂停对外服务，统一返回维护页，可自定义页面、Retry-After 与放行名单',
    dot: 'bg-warning',
    title: '维护模式',
    value: 'maintenance' as const,
  },
];

function openModeModal(site: HttpListener) {
  modeSite.value = site;
  modeDraft.value = (site.mode ?? 'protect') as 'maintenance' | 'observe' | 'protect';
  modePageHtml.value = site.maintenance?.pageHtml ?? '';
  modeRetryAfter.value = site.maintenance?.retryAfterSec ?? 60;
  modeAllowlistText.value = (site.maintenance?.allowlist ?? []).join('\n');
  modeModalApi.open();
}

async function saveMode() {
  const site = modeSite.value;
  if (!site) return;
  modeModalApi.lock();
  try {
    await updateHttpListenerApi(site.id, {
      accessWindows: site.accessWindows ?? [],
      centerId: site.centerId,
      directives: site.directives ?? [],
      domain: site.domain,
      errorPages: site.errorPages ?? {},
      ipPolicy: site.ipPolicy ?? {
        allowList: [],
        denyList: [],
        enabled: false,
        priority: 'allow-first',
      },
      maintenance: {
        allowlist: modeAllowlistText.value
          .split(/[\s,，]+/)
          .map((item) => item.trim())
          .filter(Boolean),
        pageHtml: modePageHtml.value,
        retryAfterSec: modeRetryAfter.value,
      },
      mode: modeDraft.value,
      nodeId: site.nodeId ?? null,
      port: site.port,
      routes: site.routes ?? [],
      tlsCertId: site.tlsCertId ?? null,
    });
    message.success(`站点模式已切换为「${MODE_CARDS.find((item) => item.value === modeDraft.value)?.title}」`);
    modeModalApi.close();
    await loadCards();
    gridApi.query();
  } catch {
    // 错误提示由请求拦截器统一处理（拦截模式缺少判断条件时会返回 409）
  } finally {
    modeModalApi.unlock();
  }
}

const formOptions: VbenFormProps = {
  collapsed: false,
  schema: [
    {
      component: 'ApiSelect',
      componentProps: {
        allowClear: true,
        showSearch: true,
        optionFilterProp: 'label',
        api: async () => {
          const res = await listCentersApi({ page: 1, pageSize: 200 });
          return [{ label: '全部中心', value: 'all' }, ...res.items.map((item) => ({
            label: item.name,
            value: item.id,
          }))];
        },
        placeholder: '按中心筛选',
      },
      defaultValue: (route.query.centerId as string) || 'all',
      fieldName: 'centerId',
      label: '所属中心',
    },
    {
      component: 'Input',
      componentProps: { allowClear: true, placeholder: '按域名筛选' },
      fieldName: 'keyword',
      label: '域名',
    },
  ],
  submitOnChange: true,
};

const gridOptions: VxeGridProps<HttpListener> = {
  columns: [
    { title: '序号', type: 'seq', width: 60 },
    { field: 'domain', minWidth: 180, slots: { default: 'domain' }, title: '站点（域名）' },
    { field: 'port', title: '监听端口', width: 100 },
    {
      field: 'layer',
      slots: { default: 'layer' },
      title: '架构层级',
      titleHelp: {
        content: '架构层级：真相源是控制面元数据，静态层改动需重启节点生效',
      },
      width: 140,
    },
    { field: 'centerName', slots: { default: 'owner' }, title: '归属', width: 160 },
    { field: 'mode', slots: { default: 'mode' }, title: '模式', width: 110 },
    {
      field: 'tlsCertId',
      slots: { default: 'tls' },
      title: 'TLS 证书',
      width: 150,
    },
    { field: 'routeCount', slots: { default: 'routes' }, title: '路由规则', width: 110 },
    { field: 'createdAt', title: '创建时间', width: 170 },
    {
      field: 'action',
      fixed: 'right',
      slots: { default: 'action' },
      title: '操作',
      width: 240,
    },
  ],
  height: 'auto',
  pagerConfig: {},
  proxyConfig: {
    ajax: {
      query: async ({ page }, formValues) => {
        return await listHttpListenersApi({
          centerId:
            formValues?.centerId && formValues.centerId !== 'all'
              ? Number(formValues.centerId)
              : undefined,
          keyword: formValues?.keyword,
          page: page.currentPage,
          pageSize: page.pageSize,
        });
      },
    },
  },
  // 刷新入口统一在页内工具栏，网格不再自带一份
  toolbarConfig: { custom: true, refresh: false, zoom: true },
};

const [Grid, gridApi] = useVbenVxeGrid({ formOptions, gridOptions });

const [HttpForm, httpFormApi] = useVbenModal({
  connectedComponent: HttpFormModal,
});
const [RoutesDrawer, routesDrawerApi] = useVbenDrawer({
  connectedComponent: HttpRoutesDrawer,
});
const [HttpDirectives, httpDirectivesApi] = useVbenModal({
  connectedComponent: HttpDirectivesModal,
});

const [ModeModal, modeModalApi] = useVbenModal({
  class: 'w-[880px]',
  confirmText: '保存',
  fullscreenButton: false,
  onConfirm: saveMode,
  onOpenChange(isOpen: boolean) {
    if (isOpen) modeModalApi.setState({ title: `切换站点模式 · ${modeSite.value?.name || modeSite.value?.domain || ''}` });
  },
});

/** 限流档位：可被多个站点复用的限流预设 */
interface RateProfileRow {
  burst: number;
  id: number;
  name: string;
  nodelay: boolean;
  ratePerSecond: number;
}

const profileLoading = ref(false);
const profileSaving = ref(false);
const profileRows = ref<RateProfileRow[]>([]);

async function loadProfiles() {
  profileLoading.value = true;
  try {
    const result = await listRateProfilesApi({ page: 1, pageSize: 200 });
    profileRows.value = (result.items ?? []).map((item) => ({
      burst: item.burst ?? 0,
      id: item.id,
      name: item.name,
      nodelay: item.nodelay ?? false,
      ratePerSecond: item.ratePerSecond ?? 20,
    }));
  } catch {
    profileRows.value = [];
  } finally {
    profileLoading.value = false;
  }
}

const [ProfileModal, profileModalApi] = useVbenModal({
  class: 'w-[680px]',
  confirmText: '完成',
  fullscreenButton: false,
  onConfirm() {
    profileModalApi.close();
  },
  onOpenChange(isOpen: boolean) {
    if (isOpen) profileModalApi.setState({ title: '限流档位' });
  },
  showCancelButton: false,
});

function openProfiles() {
  profileModalApi.open();
  void loadProfiles();
}

function addProfileRow() {
  profileRows.value.push({
    burst: 0,
    id: 0,
    name: '',
    nodelay: false,
    ratePerSecond: 20,
  });
}

async function saveProfileRow(row: RateProfileRow) {
  if (!row.name.trim()) {
    message.error('档位名称不能为空');
    return;
  }
  profileSaving.value = true;
  try {
    const payload = {
      burst: Number(row.burst),
      name: row.name.trim(),
      nodelay: row.nodelay,
      ratePerSecond: Number(row.ratePerSecond),
    };
    if (row.id) await updateRateProfileApi(row.id, payload);
    else await createRateProfileApi(payload);
    message.success('限流档位已保存');
    await loadProfiles();
  } catch {
    // 错误提示由请求拦截器统一处理
  } finally {
    profileSaving.value = false;
  }
}

async function removeProfileRow(row: RateProfileRow) {
  // 未保存的草稿直接撤掉，不产生服务端变更
  if (!row.id) {
    profileRows.value = profileRows.value.filter((item) => item !== row);
    return;
  }
  confirmRemoval({
    detail: '引用该档位的站点会回落到自定义数值，删除后不可恢复',
    label: `限流档位「${row.name}」`,
    onOk: async () => {
      profileSaving.value = true;
      try {
        await deleteRateProfileApi(row.id);
        message.success('限流档位已删除');
        await loadProfiles();
      } catch {
        // 错误提示由请求拦截器统一处理
      } finally {
        profileSaving.value = false;
      }
    },
  });
}

function onEdit(row: HttpListener) {
  httpFormApi.setData({ record: row }).open();
}

function onRoutes(row: HttpListener) {
  routesDrawerApi.setData({ record: row }).open();
}

// 下钻：站点列表 → 站点详情（路由规则挂在该站点下）
function onDetail(row: HttpListener) {
  router.push(`/site/${row.id}`);
}

function onLogs(row: HttpListener) {
  router.push({ path: '/log', query: { target: `http:${row.id}` } });
}

function onDelete(row: HttpListener) {
  confirmRemoval({
    detail: '删除监听配置会同时移除其下所有 Location 路由规则',
    label: `站点「${row.domain}:${row.port}」`,
    onOk: async () => {
      await deleteHttpListenerApi(row.id);
      gridApi.query();
      if (viewMode.value === 'card') await loadCards();
    },
  });
}

interface RowAction {
  code: string;
  danger?: boolean;
  key: string;
  label: string;
  onClick: (row: HttpListener) => void;
}

/** 卡片与列表共用同一动作集合与顺序：前 3 个平铺，其余收进「更多」 */
const ROW_ACTIONS: RowAction[] = [
  { code: 'orp:config:write', key: 'routes', label: '路由', onClick: onRoutes },
  { code: 'orp:config:write', key: 'edit', label: '编辑', onClick: onEdit },
  { code: 'orp:read', key: 'logs', label: '日志', onClick: onLogs },
  { code: 'orp:config:write', danger: true, key: 'remove', label: '删除', onClick: onDelete },
];
const PRIMARY_ACTIONS = ROW_ACTIONS.slice(0, 3);
const MORE_ACTIONS = ROW_ACTIONS.slice(3);

function onCreate() {
  httpFormApi.setData({ record: undefined }).open();
}

function onDirectives() {
  httpDirectivesApi.open();
}

/** 刷新入口只有一个：按当前视图刷新 */
function refreshAll() {
  if (viewMode.value === 'card') void loadCards();
  else gridApi.query();
}
</script>

<template>
  <Page
    auto-content-height
    description="按中心管理站点、域名与路由规则"
    title="HTTP 站点"
  >
    <div class="flex h-full min-h-0 flex-col gap-6">
      <!-- 唯一工具栏：刷新、视图切换、次操作，主操作在最右 -->
      <div class="flex flex-wrap items-center justify-end gap-2">
        <Button @click="refreshAll">刷新</Button>
        <Radio.Group
          v-model:value="viewMode"
          aria-label="站点展示方式"
          button-style="solid"
          size="small"
        >
          <Radio.Button value="card">卡片</Radio.Button>
          <Radio.Button value="table">列表</Radio.Button>
        </Radio.Group>
        <Button v-if="isExpert" v-access:code="'orp:config:write'" @click="onDirectives">
          HTTP 块指令
        </Button>
        <Button @click="openProfiles">限流档位</Button>
        <Button v-access:code="'orp:config:write'" type="primary" @click="onCreate">
          新建监听
        </Button>
      </div>

      <div v-if="viewMode === 'card'" class="flex min-h-0 flex-1 flex-col gap-3">
        <div class="text-xs text-muted-foreground">
          共 {{ cardItems.length }} 个站点，今日请求与拦截取自大盘事件统计
        </div>
        <Spin :spinning="cardLoading">
          <div class="grid grid-cols-1 gap-4 md:grid-cols-2 2xl:grid-cols-3">
            <div
              v-for="site in cardItems"
              :key="site.id"
              class="rounded-xl border border-border bg-card p-4"
            >
              <div class="flex items-start justify-between gap-3">
                <div class="flex min-w-0 items-center gap-2">
                  <span
                    class="flex size-8 shrink-0 items-center justify-center rounded bg-muted text-sm font-medium text-muted-foreground"
                  >
                    {{ siteInitial(site) }}
                  </span>
                  <span
                    class="truncate text-sm font-medium text-foreground"
                    :title="site.name || site.domain"
                  >
                    {{ site.name || site.domain || `站点 ${site.id}` }}
                  </span>
                </div>
                <Button
                  class="shrink-0 px-0"
                  size="small"
                  type="link"
                  @click="onDetail(site)"
                >
                  详情
                </Button>
              </div>

              <div class="mt-3 flex flex-wrap items-center gap-3">
                <Tag
                  :color="modeMeta(site.mode).tag"
                  class="m-0 cursor-pointer"
                  title="切换站点模式"
                  @click="openModeModal(site)"
                >
                  {{ modeMeta(site.mode).label }}
                </Tag>
                <span class="text-xs text-muted-foreground">
                  今日请求
                  <span class="orp-mono ml-1 text-foreground">{{ siteStat(site).requests }}</span>
                </span>
                <span class="text-xs text-muted-foreground">
                  今日拦截
                  <span class="orp-mono ml-1 text-foreground">{{ siteStat(site).blocked }}</span>
                </span>
              </div>

              <div class="mt-3 grid grid-cols-2 gap-3 text-sm">
                <div class="min-w-0">
                  <div class="text-xs text-muted-foreground">域名</div>
                  <div class="truncate text-foreground" :title="site.domain || '按端口聚合'">
                    {{ site.domain || EMPTY_VALUE }}
                  </div>
                </div>
                <div>
                  <div class="text-xs text-muted-foreground">端口</div>
                  <div class="orp-mono text-foreground">{{ site.port }}</div>
                </div>
              </div>

              <div class="mt-3 flex flex-wrap items-center gap-1">
                <Tag v-for="tag in siteRestrictions(site)" :key="tag" class="m-0">{{ tag }}</Tag>
                <Tag class="m-0">{{ site.routeCount ?? 0 }} 条路由</Tag>
              </div>

              <div
                class="mt-4 flex flex-wrap items-center justify-end gap-2 border-t border-border pt-3"
              >
                <Button
                  v-for="action in PRIMARY_ACTIONS"
                  :key="action.key"
                  v-access:code="action.code"
                  size="small"
                  type="link"
                  @click="action.onClick(site)"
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
                        @click="action.onClick(site)"
                      >
                        {{ action.label }}
                      </MenuItem>
                    </Menu>
                  </template>
                </Dropdown>
              </div>
            </div>
          </div>
          <Empty
            v-if="!cardLoading && cardItems.length === 0"
            :image="Empty.PRESENTED_IMAGE_SIMPLE"
            class="orp-empty"
            description="暂无站点"
          />
        </Spin>
      </div>

      <Grid v-else class="min-h-0 flex-1" table-title="监听与域名列表">
        <template #owner="{ row }">
          <Tag v-if="row.nodeName">{{ row.nodeName }}</Tag>
          <Tag v-else-if="ownership === 'node'">{{ ownerName }}</Tag>
          <span v-else>{{ row.centerName ?? EMPTY_VALUE }}</span>
        </template>
        <template #mode="{ row }">
          <Tag
            :color="modeMeta(row.mode).tag"
            class="cursor-pointer"
            title="切换站点模式"
            @click="openModeModal(row)"
          >
            {{ modeMeta(row.mode).label }}
          </Tag>
        </template>
        <template #domain="{ row }">
          <Button class="px-0" size="small" type="link" @click="onDetail(row)">
            {{ row.domain }}
          </Button>
        </template>
        <template #layer>
          <Tooltip
            title="半动态（Reload）：配置变更经 nginx -s reload 平滑重载生效，不中断现有连接"
          >
            <span
              class="inline-flex cursor-help items-center gap-1.5 rounded border border-border bg-muted px-2 py-0.5 text-xs text-muted-foreground"
            >
              <span class="size-1.5 shrink-0 rounded-full bg-muted-foreground/60"></span>
              半动态（Reload）
            </span>
          </Tooltip>
        </template>
        <template #tls="{ row }">
          <Tag v-if="row.tlsCertId" color="success">{{ row.certName }}</Tag>
          <Tag v-else>明文</Tag>
        </template>
        <template #routes="{ row }">
          <Button v-access:code="'orp:config:write'" size="small" type="link" @click="onRoutes(row)">
            {{ row.routeCount }} 条路由
          </Button>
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

    <HttpForm @success="() => gridApi.query()" />
    <RoutesDrawer @success="() => gridApi.query()" />
    <HttpDirectives />

    <ModeModal>
      <div class="grid grid-cols-1 gap-3 md:grid-cols-3">
        <div
          v-for="card in MODE_CARDS"
          :key="card.value"
          class="cursor-pointer rounded-lg border p-4 transition-colors"
          :class="
            modeDraft === card.value
              ? 'border-primary bg-muted'
              : 'border-border hover:bg-accent'
          "
          @click="modeDraft = card.value"
        >
          <div class="flex items-center gap-2 text-sm font-medium text-foreground">
            <span class="size-1.5 shrink-0 rounded-full" :class="card.dot"></span>
            {{ card.title }}
          </div>
          <div class="mt-3 text-xs leading-5 text-muted-foreground">{{ card.desc }}</div>
        </div>
      </div>

      <div
        v-if="modeDraft === 'maintenance'"
        class="mt-4 rounded-lg border border-border bg-muted p-4"
      >
        <div class="flex items-center justify-between gap-3">
          <div class="text-sm font-medium text-foreground">维护页内容</div>
          <Button size="small" type="link" @click="modePageHtml = MAINTENANCE_TEMPLATE">
            填入示例模板
          </Button>
        </div>
        <ul class="mt-2 space-y-1 pl-4 text-xs text-muted-foreground">
          <li>留空使用内置默认页</li>
          <li>
            可用占位符
            <code v-text="'{{siteName}}'"></code>、<code v-text="'{{domain}}'"></code>、<code v-text="'{{port}}'"></code>、<code v-text="'{{retryAfterSec}}'"></code>
          </li>
        </ul>
        <textarea
          v-model="modePageHtml"
          class="mt-2 h-56 w-full rounded-md border border-border bg-card p-3 font-mono text-xs leading-5 text-foreground outline-none transition-colors focus:border-primary"
          spellcheck="false"
        ></textarea>
        <div class="mt-3 grid grid-cols-1 gap-3 md:grid-cols-2">
          <div>
            <div class="text-xs text-muted-foreground">Retry-After（秒，1~86400）</div>
            <InputNumber v-model:value="modeRetryAfter" :max="86400" :min="1" class="mt-1 w-full" />
          </div>
          <div>
            <div class="text-xs text-muted-foreground">放行名单（IP / CIDR，每行一个）</div>
            <textarea
              v-model="modeAllowlistText"
              class="mt-1 h-20 w-full rounded-md border border-border bg-card p-2 font-mono text-xs text-foreground outline-none transition-colors focus:border-primary"
              placeholder="10.0.0.1&#10;192.168.1.0/24"
              spellcheck="false"
            ></textarea>
          </div>
        </div>
      </div>

      <div class="mt-4 rounded-md border border-border bg-muted px-3 py-2">
        <ul class="space-y-1 pl-4 text-xs text-muted-foreground">
          <li>拦截模式：IP 名单、API 名单、访问时段至少配一项，否则保存会被拒绝</li>
          <li>观察模式：只记录，不拒绝请求</li>
          <li>维护模式：统一返回维护页</li>
        </ul>
      </div>
    </ModeModal>

    <ProfileModal>
      <div class="mb-3 flex items-center justify-between gap-3">
        <div class="text-xs text-muted-foreground">
          档位是可复用的限流预设：站点选用档位后，改档位即对所有引用它的站点生效
        </div>
        <Button size="small" @click="addProfileRow">新增档位</Button>
      </div>
      <Spin :spinning="profileLoading">
        <div
          v-for="row in profileRows"
          :key="row.id || row.name"
          class="mb-2 flex flex-wrap items-center gap-2"
        >
          <Input v-model:value="row.name" class="min-w-0 flex-1" placeholder="档位名称，如 默认限流" size="small" />
          <InputNumber v-model:value="row.ratePerSecond" :max="100000" :min="1" class="!w-24" size="small" addon-after="次/秒" />
          <InputNumber v-model:value="row.burst" :max="1000000" :min="0" class="!w-24" size="small" addon-before="突发" />
          <span class="flex items-center gap-1 text-xs text-muted-foreground">
            <Switch v-model:checked="row.nodelay" size="small" />
            直接拒绝
          </span>
          <Button :loading="profileSaving" size="small" type="primary" @click="saveProfileRow(row)">保存</Button>
          <Button danger size="small" type="link" @click="removeProfileRow(row)">删除</Button>
        </div>
        <Empty
          v-if="profileRows.length === 0"
          :image="Empty.PRESENTED_IMAGE_SIMPLE"
          class="orp-empty"
          description="暂无档位"
        />
      </Spin>
    </ProfileModal>
  </Page>
</template>