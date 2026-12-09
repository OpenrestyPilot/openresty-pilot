<script lang="ts" setup>
import type { VbenFormProps } from '#/adapter/form';
import type { VxeGridProps } from '#/adapter/vxe-table';
import type { OrpIpGroup } from '#/api';

import { Page, useVbenModal } from '@vben/common-ui';

import { Button, Tag, Tooltip } from 'ant-design-vue';
import dayjs from 'dayjs';

import { useVbenVxeGrid } from '#/adapter/vxe-table';
import { deleteIpGroupApi, listIpGroupsApi } from '#/api';
import { confirmRemoval, EMPTY_VALUE } from '#/utils/ui';

import IpGroupFormModal from './form-modal.vue';

defineOptions({ name: 'IpGroupManagement' });

/** 时间精确到秒：YYYY-MM-DD HH:mm:ss */
function formatDateTime(value?: string): string {
  const parsed = dayjs(value);
  return value && parsed.isValid() ? parsed.format('YYYY-MM-DD HH:mm:ss') : EMPTY_VALUE;
}

const formOptions: VbenFormProps = {
  collapsed: false,
  schema: [
    {
      component: 'Input',
      componentProps: {
        allowClear: true,
        placeholder: '按组名称筛选',
      },
      fieldName: 'keyword',
      label: '关键词',
    },
  ],
  submitOnChange: true,
};

const gridOptions: VxeGridProps<OrpIpGroup> = {
  columns: [
    { title: '序号', type: 'seq', width: 60 },
    { field: 'name', minWidth: 180, title: '组名称' },
    { field: 'description', minWidth: 220, title: '描述' },
    {
      field: 'members',
      slots: { default: 'count' },
      title: '成员数量',
      width: 100,
    },
    {
      field: 'members',
      minWidth: 340,
      slots: { default: 'members' },
      title: '成员 IP / CIDR',
    },
    {
      field: 'updatedAt',
      slots: { default: 'updatedAt' },
      title: '更新时间',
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
  emptyText: '暂无 IP 组',
  height: 'auto',
  minHeight: 480,
  pagerConfig: {},
  proxyConfig: {
    ajax: {
      query: async ({ page }, formValues) => {
        return await listIpGroupsApi({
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

const [IpGroupForm, ipGroupFormApi] = useVbenModal({
  connectedComponent: IpGroupFormModal,
});

function onCreate() {
  ipGroupFormApi.setData({ record: undefined }).open();
}

function onEdit(row: OrpIpGroup) {
  ipGroupFormApi.setData({ record: row }).open();
}

function onDelete(row: OrpIpGroup) {
  confirmRemoval({
    detail: '删除后已有策略中导入过的 IP 项不受影响，仅无法再从该组继续导入',
    label: `IP 组「${row.name}」`,
    onOk: async () => {
      try {
        await deleteIpGroupApi(row.id);
        gridApi.query();
      } catch {
        // 错误提示由请求拦截器统一处理
      }
    },
  });
}
</script>

<template>
  <Page
    auto-content-height
    description="统一维护常用 IP / CIDR 网段分组，供 HTTP Server、Stream Server 与 Location 路由的 IP 访问控制策略快捷导入复用。"
    title="IP 组管理"
  >
    <Grid>
      <template #toolbar-tools>
        <Button v-access:code="'orp:config:write'" type="primary" @click="onCreate">新增 IP 组</Button>
      </template>
      <template #count="{ row }">
        <span class="orp-mono text-xs">{{ row.members.length }} 条</span>
      </template>
      <template #members="{ row }">
        <Tooltip v-if="row.members.length > 4" :title="row.members.join('、')">
          <div class="flex flex-wrap items-center gap-1">
            <Tag v-for="item in row.members.slice(0, 4)" :key="item" class="text-xs">
              {{ item }}
            </Tag>
            <Tag class="text-xs">还有 {{ row.members.length - 4 }} 条</Tag>
          </div>
        </Tooltip>
        <div v-else class="flex flex-wrap items-center gap-1">
          <Tag v-for="item in row.members" :key="item" class="text-xs">
            {{ item }}
          </Tag>
        </div>
      </template>
      <template #updatedAt="{ row }">
        <span class="orp-mono text-xs">{{ formatDateTime(row.updatedAt) }}</span>
      </template>
      <template #action="{ row }">
        <Button v-access:code="'orp:config:write'" size="small" type="link" @click="onEdit(row)">编辑</Button>
        <Button v-access:code="'orp:config:write'" danger size="small" type="link" @click="onDelete(row)">
          删除
        </Button>
      </template>
    </Grid>
    <IpGroupForm @success="() => gridApi.query()" />
  </Page>
</template>