<script lang="ts" setup>
import type { VbenFormProps } from '#/adapter/form';
import type { VxeGridProps } from '#/adapter/vxe-table';
import type { UpstreamGroup } from '#/api';

import { Page, useVbenModal } from '@vben/common-ui';

import { Button, Tag, Tooltip } from 'ant-design-vue';

import { useVbenVxeGrid } from '#/adapter/vxe-table';
import {
  deleteUpstreamGroupApi,
  listCentersApi,
  listUpstreamGroupsApi,
} from '#/api';
import { useViewMode } from '#/composables/use-view-mode';
import { confirmRemoval } from '#/utils/ui';

import UpstreamFormModal from './form-modal.vue';

defineOptions({ name: 'UpstreamGroupManagement' });

const { isExpert } = useViewMode();
const LB_TEXT: Record<string, string> = {
  consistent_hash: '一致性哈希',
  hash: '通用哈希',
  ip_hash: 'IP 哈希',
  least_conn: '最少连接',
  round_robin: '轮询',
};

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
      defaultValue: 'all',
      fieldName: 'centerId',
      label: '所属中心',
    },
    {
      component: 'Input',
      componentProps: { allowClear: true, placeholder: '名称 / 描述 / 标签' },
      fieldName: 'keyword',
      label: '关键词',
    },
  ],
  submitOnChange: true,
};

const gridOptions: VxeGridProps<UpstreamGroup> = {
  columns: [
    { title: '序号', type: 'seq', width: 60 },
    { field: 'centerName', title: '所属中心', width: 120 },
    {
      field: 'name',
      slots: { default: 'name' },
      title: '上游组名称',
      width: 160,
    },
    {
      field: 'lbPolicy',
      slots: { default: 'lb' },
      title: '负载均衡策略',
      width: 120,
    },
    {
      field: 'nodes',
      slots: { default: 'nodes' },
      title: '后端节点',
      minWidth: 320,
    },
    {
      field: 'healthCheck',
      slots: { default: 'health' },
      title: '健康检查',
      width: 160,
    },
    {
      field: 'layer',
      slots: { default: 'layer' },
      title: '架构层级',
      titleHelp: {
        content:
          '架构层级体系：蓝真相源＝控制面权威元数据；真动态＝Lua 运行时热生效；半动态＝Reload 平滑重载；静态层＝需重启节点生效。',
      },
      minWidth: 200,
    },
    {
      field: 'action',
      fixed: 'right',
      slots: { default: 'action' },
      title: '操作',
      width: 150,
    },
  ],
  emptyText: '暂无上游组',
  height: 'auto',
  minHeight: 480,
  pagerConfig: {},
  proxyConfig: {
    ajax: {
      query: async ({ page }, formValues) => {
        return await listUpstreamGroupsApi({
          centerId:
            formValues?.centerId && formValues.centerId !== 'all'
              ? Number(formValues.centerId)
              : undefined,
          keyword: formValues?.keyword || undefined,
          page: page.currentPage,
          pageSize: page.pageSize,
        });
      },
    },
  },
  showOverflow: true,
  toolbarConfig: { custom: true, refresh: true, zoom: true },
};

const [Grid, gridApi] = useVbenVxeGrid({ formOptions, gridOptions });

const [UpstreamForm, upstreamFormApi] = useVbenModal({
  connectedComponent: UpstreamFormModal,
});

function onCreate() {
  upstreamFormApi.setData({ record: undefined }).open();
}

function onEdit(row: UpstreamGroup) {
  upstreamFormApi.setData({ record: row }).open();
}

function onDelete(row: UpstreamGroup) {
  const referenced = row.referenced ?? [];
  confirmRemoval({
    detail: referenced.length > 0
      ? `该上游组正被引用：${referenced.join('、')}，需先在对应监听/服务中解除引用`
      : '删除后该上游组不再参与流量转发',
    label: `上游组「${row.name}」`,
    onOk: async () => {
      await deleteUpstreamGroupApi(row.id);
      gridApi.query();
    },
  });
}
</script>

<template>
  <Page
    auto-content-height
    description="按中心维护上游服务器组：负载均衡策略、后端节点与健康检查。"
    title="上游服务器组管理"
  >
    <Grid table-title="Upstream 列表">
      <template #toolbar-tools>
        <div class="flex items-center gap-2">
          <Button v-access:code="'orp:config:write'" type="primary" @click="onCreate">
            新增上游组
          </Button>
        </div>
      </template>
      <template #layer>
        <Tooltip
          title="蓝真相源：上游组拓扑以控制面 CMDB 为唯一权威数据源，数据面据此同步。"
        >
          <span class="cursor-help text-xs text-muted-foreground">蓝真相源</span>
        </Tooltip>
      </template>
      <template #name="{ row }">
        <div class="flex flex-col gap-1">
          <span class="font-medium">{{ row.name }}</span>
          <span v-if="row.description" class="text-xs text-muted-foreground break-words">{{ row.description }}</span>
          <Tooltip
            v-if="isExpert && row.directives && row.directives.length > 0"
            :title="row.directives.map((d: any) => `${d.name} ${d.value}`).join('; ')"
          >
            <span class="cursor-help text-xs text-muted-foreground">
              块指令 {{ row.directives.length }}
            </span>
          </Tooltip>
        </div>
      </template>
      <template #lb="{ row }">
        <Tag>{{ LB_TEXT[row.lbPolicy] ?? row.lbPolicy }}</Tag>
      </template>
      <template #nodes="{ row }">
        <div class="flex flex-wrap gap-1">
          <Tooltip
            v-for="node in row.nodes"
            :key="`${node.host}:${node.port}`"
            :title="`权重 w${node.weight} · max_fails ${node.maxFails} · fail_timeout ${node.failTimeoutSec}s${node.slowStartSec ? ` · 慢启动 ${node.slowStartSec}s` : ''}`"
          >
            <Tag>
              <span class="orp-mono">{{ node.host }}:{{ node.port }}</span>
              <span class="text-xs text-muted-foreground">
                w{{ node.weight }}{{ node.backup ? ' · 备' : '' }}
              </span>
            </Tag>
          </Tooltip>
        </div>
      </template>
      <template #health="{ row }">
        <div class="flex flex-col items-start gap-1 text-xs">
          <Tag v-if="row.healthCheck.type === 'none'">被动检查</Tag>
          <template v-else>
            <Tag>主动 {{ row.healthCheck.type === 'http' ? 'HTTP' : 'TCP' }}</Tag>
            <span class="text-xs text-muted-foreground">
              间隔 {{ row.healthCheck.intervalSec }}s
              <template v-if="row.healthCheck.type === 'http'">
                · {{ row.healthCheck.path }} · {{ row.healthCheck.expectedStatus.join('/') }}
              </template>
            </span>
          </template>
        </div>
      </template>
      <template #action="{ row }">
        <Button v-access:code="'orp:config:write'" size="small" type="link" @click="onEdit(row)">编辑</Button>
        <Button v-access:code="'orp:config:write'" danger size="small" type="link" @click="onDelete(row)">删除</Button>
      </template>
    </Grid>
    <UpstreamForm @success="() => gridApi.query()" />
  </Page>
</template>
