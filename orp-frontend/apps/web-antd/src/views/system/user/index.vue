<script lang="ts" setup>
import type { RbacUserItem } from '#/api';
import type { VbenFormProps } from '#/adapter/form';
import type { VxeGridProps } from '#/adapter/vxe-table';

import { onMounted, onUnmounted, ref } from 'vue';

import { Page, useVbenModal } from '@vben/common-ui';

import { Button, Empty, message, Table, Tabs, Tag, Tooltip } from 'ant-design-vue';

import { useVbenVxeGrid } from '#/adapter/vxe-table';
import { deleteRbacUserApi, getUserInfoApi, kickOnlineUserApi, listOnlineUsersApi, listRbacRolesApi, listRbacUsersApi, resetRbacUserPasswordApi } from '#/api';
import type { OnlineUserSession } from '#/api';

import { confirmAction, confirmRemoval } from '#/utils/ui';

import UserFormModal from './user-form-modal.vue';

defineOptions({ name: 'SystemUserManagement' });

/** 账号状态只有启用/停用两种语义：用语义 Tag 表达，不再叠彩色底与状态圆点 */
const STATUS_META: Record<string, { color: 'error' | 'success'; label: string }> = {
  enabled: { color: 'success', label: '启用' },
  disabled: { color: 'error', label: '停用' },
};

/** 当前登录账号（不可停用或删除自身） */
const currentUsername = ref('');
const activeTab = ref('accounts');
const onlineUsers = ref<OnlineUserSession[]>([]);
const onlineLoading = ref(false);
let onlineTimer: ReturnType<typeof setInterval> | undefined;

async function refreshOnlineUsers() {
  onlineLoading.value = true;
  try {
    onlineUsers.value = (await listOnlineUsersApi()).items;
  } catch {
    // 错误提示由请求拦截器统一处理
  } finally {
    onlineLoading.value = false;
  }
}

function onKick(session: OnlineUserSession) {
  confirmAction({
    danger: true,
    detail: '该会话立即失效，账号需重新登录',
    okText: '确认踢出',
    onOk: async () => {
      try {
        await kickOnlineUserApi(session.sessionId);
        message.success(`已踢出 ${session.realName}（${session.username}）`);
        await refreshOnlineUsers();
      } catch {
        // 错误提示由请求拦截器统一处理
      }
    },
    title: `踢出 ${session.realName}（${session.username}）？`,
  });
}

const formOptions: VbenFormProps = {
  collapsed: false,
  schema: [
    {
      component: 'Input',
      componentProps: { allowClear: true, placeholder: '用户名 / 姓名 / 邮箱 / 手机号' },
      fieldName: 'keyword',
      label: '关键字',
    },
    {
      component: 'ApiSelect',
      componentProps: {
        allowClear: true,
        api: async () => {
          const res = await listRbacRolesApi({ page: 1, pageSize: 100 });
          return [{ label: '全部角色', value: 'all' }, ...res.items.map((r) => ({ label: r.name, value: r.id }))];
        },
        placeholder: '按角色筛选',
      },
      defaultValue: 'all',
      fieldName: 'roleId',
      label: '所属角色',
    },
    {
      component: 'Select',
      componentProps: {
        allowClear: true,
        options: [
          { label: '启用', value: 'enabled' },
          { label: '停用', value: 'disabled' },
        ],
        placeholder: '按状态筛选',
      },
      fieldName: 'status',
      label: '账号状态',
    },
  ],
  submitOnChange: true,
};

const gridOptions: VxeGridProps<RbacUserItem> = {
  columns: [
    { title: '序号', type: 'seq', width: 60 },
    { field: 'username', minWidth: 130, title: '用户名' },
    { field: 'realName', title: '姓名', width: 110 },
    {
      field: 'roleNames',
      minWidth: 180,
      slots: { default: 'roles' },
      title: '所属角色',
    },
    {
      field: 'status',
      slots: { default: 'status' },
      title: '状态',
      width: 90,
    },
    { field: 'email', minWidth: 190, showOverflow: true, title: '邮箱' },
    { field: 'phone', title: '手机号', width: 130 },
    { field: 'lastLoginAt', slots: { default: 'lastLogin' }, title: '最近登录', width: 170 },
    { field: 'createdAt', title: '创建时间', width: 170 },
    {
      field: 'action',
      fixed: 'right',
      slots: { default: 'action' },
      title: '操作',
      width: 260,
    },
  ],
  height: 'auto',
  pagerConfig: {},
  proxyConfig: {
    ajax: {
      query: async ({ page }, formValues) => {
        const res = await listRbacUsersApi({
          ...formValues,
          page: page.currentPage,
          pageSize: page.pageSize,
        });
        return { items: res.items, total: res.total };
      },
    },
  },
};

const [BasicGrid, gridApi] = useVbenVxeGrid({ formOptions, gridOptions });

const [UserFormView, userFormApi] = useVbenModal({
  connectedComponent: UserFormModal,
});

function onAdd() {
  userFormApi.setData({ record: null }).open();
}

function onEdit(record: RbacUserItem) {
  userFormApi.setData({ record }).open();
}

function onDelete(record: RbacUserItem) {
  confirmRemoval({
    detail: '删除后该账号立即失去登录权限，且不可恢复',
    label: `用户 ${record.realName}（${record.username}）`,
    onOk: async () => {
      try {
        await deleteRbacUserApi(record.id);
        message.success(`用户 ${record.username} 已删除`);
        gridApi.query();
      } catch {
        // 错误提示由请求拦截器统一处理
      }
    },
  });
}

function onResetPassword(record: RbacUserItem) {
  confirmAction({
    danger: true,
    detail: '重置后原密码立即失效，账号需使用初始密码重新登录',
    okText: '确认重置',
    onOk: async () => {
      try {
        await resetRbacUserPasswordApi(record.id);
        message.success(
          `已重置 ${record.realName}（${record.username}）的密码为初始密码`,
        );
      } catch {
        // 错误提示由请求拦截器统一处理
      }
    },
    title: `重置 ${record.realName}（${record.username}）的密码？`,
  });
}

function onFormSuccess() {
  gridApi.query();
}

/** 页面进入时记录当前登录账号 */
void getUserInfoApi()
  .then((user) => {
    currentUsername.value = user.username ?? '';
  })
  .catch(() => {});

onMounted(() => { void refreshOnlineUsers(); onlineTimer = setInterval(() => void refreshOnlineUsers(), 30_000); });
onUnmounted(() => { if (onlineTimer) clearInterval(onlineTimer); });
</script>

<template>
  <Page
    title="用户管理"
    description="维护平台登录账号、角色绑定与账号状态；角色决定账号可访问的菜单与可执行的操作。"
  >
    <Tabs v-model:active-key="activeTab" class="mb-6">
      <Tabs.TabPane key="accounts" tab="账号列表">
    <BasicGrid table-title="账号列表">
      <template #toolbar-actions>
        <Button v-access:code="'orp:system:manage'" type="primary" @click="onAdd">新增用户</Button>
      </template>
      <template #roles="{ row }">
        <Tag
          v-for="name in row.roleNames"
          :key="name"
          class="!m-0"
        >
          {{ name }}
        </Tag>
      </template>
      <template #status="{ row }">
        <Tag :color="STATUS_META[row.status]?.color ?? 'default'">
          {{ STATUS_META[row.status]?.label ?? row.status }}
        </Tag>
      </template>
      <template #lastLogin="{ row }">
        <span v-if="row.lastLoginAt">{{ row.lastLoginAt }}</span>
        <span v-else class="text-muted-foreground">从未登录</span>
      </template>
      <template #action="{ row }">
        <Button v-access:code="'orp:system:manage'" size="small" type="link" @click="onEdit(row)">编辑</Button>
        <Tooltip v-if="row.username === currentUsername" title="当前登录账号不可停用或删除">
          <Button disabled size="small" type="link">重置密码</Button>
          <Button disabled size="small" type="link">删除</Button>
        </Tooltip>
        <template v-else>
          <Button v-access:code="'orp:system:manage'" size="small" type="link" @click="onResetPassword(row)">重置密码</Button>
          <Button v-access:code="'orp:system:manage'" danger size="small" type="link" @click="onDelete(row)">删除</Button>
        </template>
      </template>
    </BasicGrid>
      </Tabs.TabPane>
      <Tabs.TabPane key="online" tab="在线用户">
        <Table :data-source="onlineUsers" :loading="onlineLoading" :pagination="false" :row-key="(row: OnlineUserSession) => row.sessionId" size="middle">
          <template #emptyText>
            <Empty
              :image="Empty.PRESENTED_IMAGE_SIMPLE"
              class="orp-empty"
              description="暂无在线会话"
            />
          </template>
          <Table.Column title="用户名" data-index="username" />
          <Table.Column title="姓名" data-index="realName" />
          <Table.Column title="登录 IP" data-index="ip" />
          <Table.Column title="登录时间" data-index="createdAt" />
          <Table.Column title="最近活动" data-index="lastSeenAt" />
          <Table.Column title="操作" key="action" width="120">
            <template #default="{ record }">
              <Button v-access:code="'orp:system:manage'" danger size="small" type="link" @click="onKick(record)">踢出</Button>
            </template>
          </Table.Column>
        </Table>
        <div class="mt-3 flex justify-end"><Button @click="refreshOnlineUsers">刷新</Button></div>
      </Tabs.TabPane>
    </Tabs>
    <UserFormView @success="onFormSuccess" />
  </Page>
</template>
