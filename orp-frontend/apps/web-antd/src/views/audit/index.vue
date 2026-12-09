<script lang="ts" setup>
import type { VbenFormProps } from '#/adapter/form';
import type { VxeGridProps } from '#/adapter/vxe-table';
import type { AuditLog } from '#/api';

import { Page, useVbenDrawer } from '@vben/common-ui';

import { Button, Tag } from 'ant-design-vue';

import { useVbenVxeGrid } from '#/adapter/vxe-table';
import { listAuditLogsApi } from '#/api';
import { TONE_TAG } from '#/utils/status';

import AuditDetailDrawer from './detail-drawer.vue';
import {
  AUDIT_ACTION_OPTIONS,
  AUDIT_MODULE_OPTIONS,
  auditActionMeta,
  auditModuleText,
} from './meta';

defineOptions({ name: 'AuditLogManagement' });

const formOptions: VbenFormProps = {
  collapsed: false,
  fieldMappingTime: [['timeRange', ['startTime', 'endTime']]],
  schema: [
    {
      component: 'Select',
      componentProps: {
        allowClear: true,
        showSearch: true,
        optionFilterProp: 'label',
        options: [
          { label: '全部模块', value: 'all' },
          ...AUDIT_MODULE_OPTIONS,
        ],
        placeholder: '按模块筛选',
      },
      fieldName: 'module',
      label: '变更模块',
    },
    {
      component: 'Select',
      componentProps: {
        allowClear: true,
        showSearch: true,
        optionFilterProp: 'label',
        options: [
          { label: '全部类型', value: 'all' },
          ...AUDIT_ACTION_OPTIONS,
        ],
        placeholder: '按类型筛选',
      },
      fieldName: 'action',
      label: '操作类型',
    },
    {
      component: 'Input',
      componentProps: { allowClear: true, placeholder: '操作人关键字' },
      fieldName: 'operator',
      label: '操作人',
    },
    {
      component: 'RangePicker',
      componentProps: {
        valueFormat: 'YYYY-MM-DD',
      },
      fieldName: 'timeRange',
      label: '时间范围',
    },
  ],
  // 本页即改即查：筛选条件变更即重新查询，不再保留单独的「搜索」按钮。
  submitOnChange: true,
};

const gridOptions: VxeGridProps<AuditLog> = {
  columns: [
    { title: '序号', type: 'seq', width: 60 },
    { field: 'createdAt', minWidth: 170, title: '操作时间' },
    { field: 'operator', minWidth: 110, title: '操作人' },
    {
      field: 'module',
      slots: { default: 'module' },
      title: '变更模块',
      minWidth: 120,
    },
    {
      field: 'action',
      slots: { default: 'action' },
      title: '操作类型',
      minWidth: 100,
    },
    { field: 'target', minWidth: 180, showOverflow: true, title: '目标资源' },
    { field: 'detail', minWidth: 260, showOverflow: true, title: '变更详情' },
    {
      field: 'actionBtn',
      fixed: 'right',
      slots: { default: 'actionBtn' },
      title: '操作',
      width: 100,
    },
  ],
  height: 'auto',
  pagerConfig: {},
  proxyConfig: {
    ajax: {
      query: async ({ page }, formValues) => {
        return await listAuditLogsApi({
          action: formValues?.action,
          endTime: formValues?.endTime,
          module: formValues?.module,
          operator: formValues?.operator,
          page: page.currentPage,
          pageSize: page.pageSize,
          startTime: formValues?.startTime,
        });
      },
    },
  },
  toolbarConfig: { custom: true, refresh: true, zoom: true },
};

const [Grid] = useVbenVxeGrid({ formOptions, gridOptions });

const [AuditDrawer, auditDrawerApi] = useVbenDrawer({
  connectedComponent: AuditDetailDrawer,
});

function onDetail(row: AuditLog) {
  auditDrawerApi.setData({ record: row }).open();
}
</script>

<template>
  <Page
    auto-content-height
    description="平台内所有资源变更操作的审计流水，不可篡改。"
    title="审计日志"
  >
    <Grid table-title="审计记录">
      <template #module="{ row }">
        <Tag>{{ auditModuleText(row.module) }}</Tag>
      </template>
      <template #action="{ row }">
        <Tag :color="TONE_TAG[auditActionMeta(row.action).tone]">
          {{ auditActionMeta(row.action).label }}
        </Tag>
      </template>
      <template #actionBtn="{ row }">
        <Button size="small" type="link" @click="onDetail(row)">详情</Button>
      </template>
    </Grid>
    <AuditDrawer />
  </Page>
</template>
