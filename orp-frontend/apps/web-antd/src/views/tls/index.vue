<script lang="ts" setup>
import type { VbenFormProps } from '#/adapter/form';
import type { VxeGridProps } from '#/adapter/vxe-table';
import type { Certificate, CertificateStats } from '#/api';

import { onMounted, ref } from 'vue';

import { Page, useVbenModal } from '@vben/common-ui';

import { Button, Tag, Tooltip } from 'ant-design-vue';
import dayjs from 'dayjs';

import { useVbenVxeGrid } from '#/adapter/vxe-table';
import {
  deleteCertificateApi,
  getCertificateStatsApi,
  listCertificatesApi,
} from '#/api';
import { confirmRemoval, EMPTY_VALUE } from '#/utils/ui';

import TlsFormModal from './form-modal.vue';

defineOptions({ name: 'TlsCertificateManagement' });

type CertTone = 'default' | 'error' | 'warning';

/**
 * 证书剩余天数与状态：同一函数同时给出文案与语义色，列表与观察条共用。
 * 已过期 → error；≤7 天 → warning；其余 → default。
 */
function certState(notAfter?: string): { days: number; text: string; tone: CertTone } {
  const days = notAfter ? dayjs(notAfter).diff(dayjs(), 'day') : Number.NaN;
  if (Number.isNaN(days)) {
    return { days, text: EMPTY_VALUE, tone: 'default' };
  }
  if (days < 0) {
    return { days, text: `已过期 ${Math.abs(days)} 天`, tone: 'error' };
  }
  return { days, text: `剩 ${days} 天`, tone: days <= 7 ? 'warning' : 'default' };
}

/** default 档不写 color，标签保持中性 */
function toneColor(tone: CertTone): 'error' | 'warning' | undefined {
  return tone === 'default' ? undefined : tone;
}

/** 证书日期只到天：YYYY-MM-DD */
function formatDate(value?: string): string {
  const parsed = dayjs(value);
  return value && parsed.isValid() ? parsed.format('YYYY-MM-DD') : EMPTY_VALUE;
}

/** 录入时间精确到秒：YYYY-MM-DD HH:mm:ss */
function formatDateTime(value?: string): string {
  const parsed = dayjs(value);
  return value && parsed.isValid() ? parsed.format('YYYY-MM-DD HH:mm:ss') : EMPTY_VALUE;
}

/** 顶部状态预警统计 */
const certStats = ref<CertificateStats | null>(null);

async function loadStats() {
  try {
    certStats.value = await getCertificateStatsApi();
  } catch {
    // 统计加载失败不阻塞证书列表
  }
}

onMounted(loadStats);

const formOptions: VbenFormProps = {
  collapsed: false,
  schema: [
    {
      component: 'Input',
      componentProps: { allowClear: true, placeholder: '按证书名称或域名筛选' },
      fieldName: 'keyword',
      label: '关键词',
    },
  ],
  submitOnChange: true,
};

const gridOptions: VxeGridProps<Certificate> = {
  columns: [
    { title: '序号', type: 'seq', width: 60 },
    { field: 'name', minWidth: 160, title: '证书名称' },
    { field: 'domains', minWidth: 180, title: '关联域名' },
    {
      field: 'layer',
      slots: { default: 'layer' },
      title: '架构层级',
      titleHelp: {
        content:
          '架构层级体系：蓝真相源＝控制面权威元数据（唯一事实来源）；真动态＝Lua 运行时热生效；半动态＝Reload 平滑重载；静态层＝需重启节点生效。',
      },
      width: 140,
    },
    {
      field: 'validity',
      slots: { default: 'validity' },
      title: '有效期范围',
      width: 260,
    },
    {
      field: 'centerScope',
      slots: { default: 'scope' },
      title: '适用中心范围',
      width: 160,
    },
    {
      field: 'createdAt',
      slots: { default: 'createdAt' },
      title: '录入时间',
      width: 170,
    },
    {
      field: 'action',
      fixed: 'right',
      slots: { default: 'action' },
      title: '操作',
      width: 150,
    },
  ],
  emptyText: '暂无证书',
  height: 'auto',
  minHeight: 480,
  pagerConfig: {},
  proxyConfig: {
    ajax: {
      query: async ({ page }, formValues) => {
        return await listCertificatesApi({
          keyword: formValues?.keyword || undefined,
          page: page.currentPage,
          pageSize: page.pageSize,
        });
      },
    },
  },
  toolbarConfig: { custom: true, refresh: true, zoom: true },
};

const [Grid, gridApi] = useVbenVxeGrid({ formOptions, gridOptions });

const [TlsForm, tlsFormApi] = useVbenModal({
  connectedComponent: TlsFormModal,
});

function onCreate() {
  tlsFormApi.setData({ record: undefined }).open();
}

function onEdit(row: Certificate) {
  tlsFormApi.setData({ record: row }).open();
}

function onDelete(row: Certificate) {
  confirmRemoval({
    detail: '若证书仍被 HTTP 监听域名引用，将无法删除',
    label: `证书「${row.name}」`,
    onOk: () => deleteCertificate(row),
  });
}

async function deleteCertificate(row: Certificate) {
  try {
    await deleteCertificateApi(row.id);
    gridApi.query();
    loadStats();
  } catch {
    // 错误提示由请求拦截器统一处理
  }
}

function onFormSuccess() {
  gridApi.query();
  loadStats();
}
</script>

<template>
  <Page
    auto-content-height
    description="集中录入与管理 TLS 证书，绑定至对应域名。"
    title="TLS 证书管理"
  >
    <div v-if="certStats" class="mb-4 grid grid-cols-2 gap-3 lg:grid-cols-4">
      <div class="rounded-lg border border-border bg-card p-4">
        <div class="text-xs text-muted-foreground">证书总数</div>
        <div class="mt-1 text-2xl font-medium text-foreground orp-mono tabular-nums">
          {{ certStats.total }}
        </div>
      </div>
      <div class="rounded-lg border border-border bg-card p-4">
        <div class="text-xs text-muted-foreground">临期（8-30 天）</div>
        <div class="mt-1 text-2xl font-medium text-foreground orp-mono tabular-nums">
          {{ certStats.expiringCount }}
        </div>
      </div>
      <div class="rounded-lg border border-border bg-card p-4">
        <div class="text-xs text-muted-foreground">紧急临期（≤7 天）</div>
        <div class="mt-1 text-2xl font-medium text-warning orp-mono tabular-nums">
          {{ certStats.criticalCount }}
        </div>
      </div>
      <div class="rounded-lg border border-border bg-card p-4">
        <div class="text-xs text-muted-foreground">已过期</div>
        <div class="mt-1 text-2xl font-medium text-destructive orp-mono tabular-nums">
          {{ certStats.expiredCount }}
        </div>
      </div>
    </div>
    <div
      v-if="certStats?.watchlist?.length"
      class="mb-4 flex flex-wrap items-center gap-x-3 gap-y-2 rounded-lg border border-border bg-card px-4 py-3 text-xs"
    >
      <span class="font-medium text-muted-foreground">临期观察</span>
      <span
        v-for="w in certStats.watchlist.slice(0, 6)"
        :key="w.id"
        class="inline-flex items-center gap-1.5"
      >
        <Tag :color="toneColor(certState(w.notAfter).tone)">{{ certState(w.notAfter).text }}</Tag>
        <span class="text-foreground">{{ w.domains.split(',')[0]?.trim() || EMPTY_VALUE }}</span>
      </span>
      <span v-if="certStats.watchlist.length > 6" class="text-muted-foreground">
        另有 {{ certStats.watchlist.length - 6 }} 个证书
      </span>
    </div>
    <Grid>
      <template #toolbar-tools>
        <Button v-access:code="'orp:config:write'" type="primary" @click="onCreate">录入证书</Button>
      </template>
      <template #layer>
        <Tooltip
          title="真动态（Lua SSL）：证书由 Lua 运行时内存热更新，零 Reload、零闪断，变更即时生效。"
        >
          <span
            class="inline-flex cursor-help items-center rounded border border-border bg-muted px-2 py-0.5 text-xs text-muted-foreground"
          >
            真动态（Lua SSL）
          </span>
        </Tooltip>
      </template>
      <template #validity="{ row }">
        <div class="flex items-center gap-2">
          <span class="orp-mono text-xs">
            {{ formatDate(row.notBefore) }} ~ {{ formatDate(row.notAfter) }}
          </span>
          <Tag :color="toneColor(certState(row.notAfter).tone)">{{ certState(row.notAfter).text }}</Tag>
        </div>
      </template>
      <template #scope="{ row }">
        <Tag v-if="row.centerScope === 'all'">全部中心</Tag>
        <Tooltip v-else :title="`共 ${row.centerScope.length} 个中心`">
          <Tag>{{ row.centerScope.length > 0 ? `${row.centerScope.length} 个中心` : '未配置' }}</Tag>
        </Tooltip>
      </template>
      <template #createdAt="{ row }">
        <span class="orp-mono text-xs">{{ formatDateTime(row.createdAt) }}</span>
      </template>
      <template #action="{ row }">
        <Button v-access:code="'orp:config:write'" size="small" type="link" @click="onEdit(row)">编辑</Button>
        <Button v-access:code="'orp:config:write'" danger size="small" type="link" @click="onDelete(row)">删除</Button>
      </template>
    </Grid>
    <TlsForm @success="onFormSuccess" />
  </Page>
</template>