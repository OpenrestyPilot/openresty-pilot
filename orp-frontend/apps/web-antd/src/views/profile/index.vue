<script lang="ts" setup>
/**
 * 个人中心：账户概览 / 个人信息 / 安全设置 / 操作记录
 */
import type { ProfileApi } from '#/api';

import { computed, nextTick, onMounted, reactive, ref } from 'vue';

import { Page } from '@vben/common-ui';
import { useUserStore } from '@vben/stores';

import {
  Button,
  Empty,
  Form,
  FormItem,
  Input,
  InputPassword,
  message,
  Pagination,
  RadioButton,
  RadioGroup,
  Spin,
  Table,
  Tag,
  Tooltip,
} from 'ant-design-vue';

import {
  getProfileApi,
  getProfileAuditApi,
  getPublishSummaryApi,
  listCentersApi,
  listNodesApi,
  updatePasswordApi,
  updateProfileApi,
} from '#/api';
import { EMPTY_VALUE } from '#/utils/ui';

import OtpBindModal from './otp-bind-modal.vue';

defineOptions({ name: 'Profile' });

const userStore = useUserStore();
const otpBindModal = ref<InstanceType<typeof OtpBindModal>>();

/** 当前个人信息 */
const profile = ref<ProfileApi.ProfileInfo>({});
/** 页面级加载态 */
const pageLoading = ref(true);
/** 信息表单保存中 */
const savingProfile = ref(false);
/** 密码表单保存中 */
const savingPassword = ref(false);

/** 统计卡 */
const stats = reactive({
  centers: 0,
  changes7d: 0,
  nodes: 0,
  pending: 0,
});

const ROLE_LABEL: Record<string, string> = {
  admin: '管理员',
  super: '超级管理员',
  user: '普通用户',
};

/** 角色徽章文案 */
const roleLabel = computed(() => {
  const role = profile.value.roles?.[0];
  if (!role) return EMPTY_VALUE;
  return ROLE_LABEL[role] ?? role;
});

const avatarText = computed(
  () =>
    profile.value.avatarText ||
    profile.value.username?.slice(0, 2).toUpperCase() ||
    'U',
);

/** 掩码：服务端已返回掩码时原样展示，避免二次处理 */
function maskPhone(value?: string) {
  if (!value) return EMPTY_VALUE;
  if (value.includes('*')) return value;
  return value.length > 7
    ? `${value.slice(0, 3)}****${value.slice(-4)}`
    : value;
}

function maskEmail(value?: string) {
  if (!value) return EMPTY_VALUE;
  if (value.includes('*')) return value;
  const at = value.indexOf('@');
  if (at <= 0) return value;
  return `${value.slice(0, 1)}***${value.slice(at)}`;
}

/** 字段下方提示：当前值以掩码展示 */
const phoneExtra = computed(() =>
  profile.value.phone ? `当前 ${maskPhone(profile.value.phone)}` : '当前未设置',
);
const emailExtra = computed(() =>
  profile.value.email ? `当前 ${maskEmail(profile.value.email)}` : '当前未设置',
);

/** 个人中心内容页签 */
const tabs = [
  { id: 'overview', label: '账户概览' },
  { id: 'info', label: '个人信息' },
  { id: 'security', label: '安全设置' },
  { id: 'activity', label: '操作记录' },
];
const activeTab = ref('overview');

/** 页签键盘导航：左右移动、Home/End 跳到首尾 */
function tabIndexForKey(event: KeyboardEvent, index: number) {
  switch (event.key) {
    case 'ArrowLeft': {
      return (index - 1 + tabs.length) % tabs.length;
    }
    case 'ArrowRight': {
      return (index + 1) % tabs.length;
    }
    case 'End': {
      return tabs.length - 1;
    }
    case 'Home': {
      return 0;
    }
    default: {
      return undefined;
    }
  }
}

function handleTabKeydown(event: KeyboardEvent, index: number) {
  const nextIndex = tabIndexForKey(event, index);
  if (nextIndex === undefined) return;

  event.preventDefault();
  const nextTab = tabs[nextIndex];
  if (!nextTab) return;
  activeTab.value = nextTab.id;
  nextTick(() => document.getElementById(`pf-tab-${nextTab.id}`)?.focus());
}

/** 个人信息表单（手机/邮箱留空 = 保持不变，当前值以掩码展示在字段下方） */
const infoFormRef = ref();
const infoForm = reactive({
  email: '',
  gender: '男',
  nickname: '',
  phone: '',
});

const infoRules = {
  email: [{ message: '邮箱格式不正确', pattern: /^[\w.+-]+@[\w-]+\.[\w.]+$/ }],
  nickname: [
    { message: '昵称为 2-20 位字符', min: 2, required: true },
    { max: 20, message: '昵称为 2-20 位字符' },
  ],
  phone: [{ message: '手机号格式不正确', pattern: /^1[3-9]\d{9}$/ }],
};

/** 密码表单 */
const pwdFormRef = ref();
const pwdForm = reactive({
  confirmPassword: '',
  newPassword: '',
  oldPassword: '',
});

function validateConfirm(_rule: unknown, value: string) {
  if (value && value !== pwdForm.newPassword) {
    return Promise.reject(new Error('两次输入的新密码不一致'));
  }
  return Promise.resolve();
}

const pwdRules = {
  confirmPassword: [
    { required: true, message: '请再次输入新密码' },
    { validator: validateConfirm },
  ],
  newPassword: [
    { min: 8, message: '新密码长度必须是 8-32 位', required: true },
    { max: 32, message: '新密码长度必须是 8-32 位' },
    {
      message: '新密码必须同时包含大写字母、小写字母与数字',
      pattern: /^(?=.*[a-z])(?=.*[A-Z])(?=.*\d).{8,32}$/,
      required: true,
    },
  ],
  oldPassword: [{ message: '请输入原密码', required: true }],
};

/** 操作审计 */
const auditItems = ref<ProfileApi.ProfileAuditItem[]>([]);
const auditTotal = ref(0);
const auditPage = ref(1);
const auditPageSize = 10;
const auditLoading = ref(false);

const auditColumns = [
  { dataIndex: 'createdAt', title: '时间', width: 170 },
  { dataIndex: 'action', title: '动作', width: 90 },
  { dataIndex: 'module', title: '模块', width: 100 },
  { dataIndex: 'target', ellipsis: true, title: '目标资源', width: 180 },
  { dataIndex: 'detail', ellipsis: true, title: '操作内容', width: 260 },
  { dataIndex: 'ip', ellipsis: true, title: '来源 IP', width: 140 },
];

const ACTION_LABEL: Record<string, string> = {
  create: '创建',
  delete: '删除',
  update: '更新',
};

async function loadProfile() {
  profile.value = await getProfileApi();
  userStore.setUserInfo({
    ...userStore.userInfo,
    avatar: userStore.userInfo?.avatar,
    realName: profile.value.realName,
  } as any);
}

async function loadStats() {
  const [centers, nodes, summary, audit] = await Promise.all([
    listCentersApi({ page: 1, pageSize: 1 }),
    listNodesApi({ page: 1, pageSize: 1 }),
    getPublishSummaryApi(),
    getProfileAuditApi({ page: 1, pageSize: 200 }),
  ]);
  stats.centers = centers.total;
  stats.nodes = nodes.total;
  stats.pending = summary.pendingCount;
  const weekAgo = Date.now() - 7 * 24 * 3600 * 1000;
  stats.changes7d = audit.items.filter((item) => {
    const ts = Date.parse(item.createdAt.replaceAll('-', '/'));
    return Number.isFinite(ts) && ts >= weekAgo;
  }).length;
}

async function loadAudit() {
  auditLoading.value = true;
  try {
    const result = await getProfileAuditApi({
      page: auditPage.value,
      pageSize: auditPageSize,
    });
    auditItems.value = result.items;
    auditTotal.value = result.total;
  } finally {
    auditLoading.value = false;
  }
}

function fillInfoForm() {
  infoForm.nickname = profile.value.nickname ?? profile.value.realName ?? '';
  infoForm.gender = profile.value.gender || '男';
  infoForm.phone = '';
  infoForm.email = '';
}

/** 校验通过才发起请求；校验失败不提交 */
async function validateForm(formRef: { value?: any }) {
  try {
    await formRef.value?.validate();
    return true;
  } catch {
    return false;
  }
}

async function handleSaveProfile() {
  if (!(await validateForm(infoFormRef))) return;
  savingProfile.value = true;
  try {
    // 留空字段不提交（服务端语义：字段缺省 = 保持原值）
    const payload: Record<string, string> = {
      gender: infoForm.gender,
      nickname: infoForm.nickname.trim(),
    };
    if (infoForm.phone.trim()) payload.phone = infoForm.phone.trim();
    if (infoForm.email.trim()) payload.email = infoForm.email.trim();
    await updateProfileApi(payload);
    message.success('个人信息已更新');
    await loadProfile();
    fillInfoForm();
  } catch {
    // 请求失败由响应拦截器统一提示
  } finally {
    savingProfile.value = false;
  }
}

async function handleChangePassword() {
  if (!(await validateForm(pwdFormRef))) return;
  savingPassword.value = true;
  try {
    await updatePasswordApi({
      newPassword: pwdForm.newPassword,
      oldPassword: pwdForm.oldPassword,
    });
    message.success('密码已修改，下次登录请使用新密码');
    pwdFormRef.value?.resetFields();
  } catch {
    // 请求失败由响应拦截器统一提示
  } finally {
    savingPassword.value = false;
  }
}

function handleOtpToggle() {
  const target: 'bind' | 'disable' = profile.value.otpEnabled
    ? 'disable'
    : 'bind';
  otpBindModal.value?.open(target);
}

async function handleOtpSuccess() {
  await loadProfile();
  await loadAudit();
}

function handleAuditPageChange(page: number) {
  auditPage.value = page;
  loadAudit();
}

onMounted(async () => {
  try {
    await Promise.all([loadProfile(), loadStats()]);
    fillInfoForm();
    await loadAudit();
  } finally {
    pageLoading.value = false;
  }
});
</script>

<template>
  <Page title="个人中心">
    <Spin :spinning="pageLoading">
      <div class="flex flex-col gap-6" data-profile-page>
        <nav
          class="flex gap-1 overflow-x-auto rounded-xl border border-border bg-card p-1"
          aria-label="个人中心内容"
          role="tablist"
          data-pf-tabs
        >
          <button
            v-for="(item, index) in tabs"
            :id="`pf-tab-${item.id}`"
            :key="item.id"
            :aria-controls="`pf-panel-${item.id}`"
            :aria-selected="activeTab === item.id"
            :class="
              activeTab === item.id
                ? 'bg-muted font-medium text-foreground'
                : 'bg-transparent text-muted-foreground hover:bg-accent hover:text-foreground'
            "
            :tabindex="activeTab === item.id ? 0 : -1"
            class="h-9 flex-1 cursor-pointer rounded-lg border-0 px-3 text-sm whitespace-nowrap transition-colors"
            role="tab"
            type="button"
            @click="activeTab = item.id"
            @keydown="handleTabKeydown($event, index)"
          >
            {{ item.label }}
          </button>
        </nav>

        <!-- 账户概览 -->
        <section
          id="pf-panel-overview"
          v-show="activeTab === 'overview'"
          aria-labelledby="pf-tab-overview"
          class="rounded-xl border border-border bg-card p-6"
          data-pf-overview
          role="tabpanel"
          tabindex="0"
        >
          <div class="flex flex-wrap items-center justify-between gap-4">
            <div class="flex items-center gap-4">
              <div
                class="orp-mono flex size-16 shrink-0 items-center justify-center rounded-lg border border-border bg-muted text-2xl font-medium text-foreground"
                data-pf-avatar
              >
                {{ avatarText }}
              </div>
              <div class="flex min-w-0 flex-col gap-2">
                <div class="flex flex-wrap items-center gap-2">
                  <h1 class="text-2xl font-semibold">
                    {{ profile.realName || profile.username }}
                  </h1>
                  <Tag data-pf-role>{{ roleLabel }}</Tag>
                  <Tag
                    :color="profile.otpEnabled ? 'success' : undefined"
                    data-pf-otp-badge
                  >
                    {{
                      profile.otpEnabled ? '两步验证已开启' : '两步验证未开启'
                    }}
                  </Tag>
                </div>
                <p class="text-xs text-muted-foreground">
                  账号
                  <span class="orp-mono text-foreground">
                    {{ profile.username || EMPTY_VALUE }}
                  </span>
                  · 手机 {{ profile.phone || EMPTY_VALUE }} · 邮箱
                  {{ profile.email || EMPTY_VALUE }}
                </p>
                <p class="text-xs text-muted-foreground">
                  最近登录 {{ profile.lastLoginAt || EMPTY_VALUE }} · 创建于
                  {{ profile.createdAt || EMPTY_VALUE }}
                </p>
              </div>
            </div>
            <p class="max-w-80 text-sm text-muted-foreground">
              账户信息与安全凭据在此维护，变更写入操作记录
            </p>
          </div>

          <dl
            class="mt-6 grid grid-cols-2 gap-px overflow-hidden rounded-lg border border-border bg-border md:grid-cols-4"
            data-pf-stats
          >
            <div class="bg-card p-4">
              <dt class="text-xs text-muted-foreground">负责中心</dt>
              <dd
                class="orp-mono mt-2 text-2xl font-medium"
                data-pf-stat-centers
              >
                {{ stats.centers }}
              </dd>
            </div>
            <div class="bg-card p-4">
              <dt class="text-xs text-muted-foreground">纳管节点</dt>
              <dd class="orp-mono mt-2 text-2xl font-medium" data-pf-stat-nodes>
                {{ stats.nodes }}
              </dd>
            </div>
            <div class="bg-card p-4">
              <dt class="text-xs text-muted-foreground">近 7 日变更</dt>
              <dd
                class="orp-mono mt-2 text-2xl font-medium"
                data-pf-stat-changes
              >
                {{ stats.changes7d }}
              </dd>
            </div>
            <div class="bg-card p-4">
              <dt class="text-xs text-muted-foreground">待下发变更</dt>
              <dd
                class="orp-mono mt-2 text-2xl font-medium"
                data-pf-stat-pending
              >
                {{ stats.pending }}
              </dd>
            </div>
          </dl>
        </section>

        <!-- 个人信息 -->
        <section
          id="pf-panel-info"
          v-show="activeTab === 'info'"
          aria-labelledby="pf-tab-info"
          class="rounded-xl border border-border bg-card p-6"
          data-pf-info
          role="tabpanel"
          tabindex="0"
        >
          <h2 class="text-base font-semibold">个人信息</h2>
          <Form
            ref="infoFormRef"
            :model="infoForm"
            :rules="infoRules"
            class="mt-4"
            layout="vertical"
          >
            <div class="grid grid-cols-1 gap-x-6 md:grid-cols-2">
              <FormItem label="昵称" name="nickname">
                <Input
                  v-model:value="infoForm.nickname"
                  :maxlength="20"
                  data-pf-input-nickname
                />
              </FormItem>
              <FormItem label="性别" name="gender">
                <RadioGroup v-model:value="infoForm.gender" data-pf-gender>
                  <RadioButton value="男">男</RadioButton>
                  <RadioButton value="女">女</RadioButton>
                  <RadioButton value="保密">保密</RadioButton>
                </RadioGroup>
              </FormItem>
              <FormItem :extra="phoneExtra" label="手机号" name="phone">
                <Input
                  v-model:value="infoForm.phone"
                  data-pf-input-phone
                  placeholder="例如：13800001111"
                />
              </FormItem>
              <FormItem :extra="emailExtra" label="邮箱" name="email">
                <Input
                  v-model:value="infoForm.email"
                  data-pf-input-email
                  placeholder="例如：ops@example.com"
                />
              </FormItem>
            </div>
            <div class="flex flex-wrap items-center gap-3">
              <Button
                :loading="savingProfile"
                data-pf-save-info
                type="primary"
                @click="handleSaveProfile"
              >
                保存修改
              </Button>
              <span class="text-xs text-muted-foreground">留空项保持原值不变</span>
            </div>
          </Form>
        </section>

        <!-- 安全设置 -->
        <section
          id="pf-panel-security"
          v-show="activeTab === 'security'"
          aria-labelledby="pf-tab-security"
          class="rounded-xl border border-border bg-card p-6"
          data-pf-security
          role="tabpanel"
          tabindex="0"
        >
          <h2 class="text-base font-semibold">安全设置</h2>

          <div class="mt-4 grid grid-cols-1 gap-4 md:grid-cols-2">
            <!-- 密码修改 -->
            <div
              class="rounded-lg border border-border p-4"
              data-pf-password-card
            >
              <div class="text-sm font-medium">登录密码</div>
              <p class="mt-2 mb-4 text-xs text-muted-foreground">
                密码 8-32
                位且同时包含大写字母、小写字母与数字；修改后下次登录生效
              </p>
              <Form
                ref="pwdFormRef"
                :model="pwdForm"
                :rules="pwdRules"
                layout="vertical"
              >
                <FormItem label="原密码" name="oldPassword">
                  <InputPassword
                    v-model:value="pwdForm.oldPassword"
                    autocomplete="current-password"
                    data-pf-input-oldpwd
                  />
                </FormItem>
                <FormItem label="新密码" name="newPassword">
                  <InputPassword
                    v-model:value="pwdForm.newPassword"
                    autocomplete="new-password"
                    data-pf-input-newpwd
                    placeholder="8-32 位，含大小写字母与数字"
                  />
                </FormItem>
                <FormItem label="确认新密码" name="confirmPassword">
                  <InputPassword
                    v-model:value="pwdForm.confirmPassword"
                    autocomplete="new-password"
                    data-pf-input-confirmpwd
                  />
                </FormItem>
                <Button
                  :loading="savingPassword"
                  data-pf-save-password
                  type="primary"
                  @click="handleChangePassword"
                >
                  修改密码
                </Button>
              </Form>
            </div>

            <!-- 两步验证 -->
            <div class="rounded-lg border border-border p-4" data-pf-otp-card>
              <div class="flex items-center justify-between gap-2">
                <span class="text-sm font-medium">两步验证</span>
                <span class="flex items-center gap-1.5">
                  <span
                    :class="
                      profile.otpEnabled ? 'bg-success' : 'bg-muted-foreground'
                    "
                    class="size-1.5 rounded-full"
                    data-pf-otp-dot
                  ></span>
                  <span
                    class="text-xs text-muted-foreground"
                    data-pf-otp-state-text
                  >
                    {{ profile.otpEnabled ? '已开启' : '未开启' }}
                  </span>
                </span>
              </div>
              <p class="mt-2 mb-4 text-xs text-muted-foreground">
                开启后登录需输入验证器应用生成的 6
                位动态口令，为账户增加第二道校验
              </p>
              <ul
                class="mb-4 list-disc pl-4 text-xs leading-6 text-muted-foreground"
              >
                <li>口令 30 秒轮换，单次有效</li>
                <li>绑定需在验证器中录入密钥或打开 otpauth 链接</li>
                <li>关闭需要当前动态口令确认</li>
              </ul>
              <Button
                :danger="profile.otpEnabled"
                :type="profile.otpEnabled ? 'default' : 'primary'"
                data-pf-otp-toggle
                @click="handleOtpToggle"
              >
                {{ profile.otpEnabled ? '关闭两步验证' : '开启两步验证' }}
              </Button>
            </div>
          </div>
        </section>

        <!-- 操作记录 -->
        <section
          id="pf-panel-activity"
          v-show="activeTab === 'activity'"
          aria-labelledby="pf-tab-activity"
          class="rounded-xl border border-border bg-card p-6"
          data-pf-activity
          role="tabpanel"
          tabindex="0"
        >
          <div class="flex flex-wrap items-baseline justify-between gap-2">
            <h2 class="text-base font-semibold">操作记录</h2>
            <span class="text-xs text-muted-foreground">
              共 {{ auditTotal }} 条
            </span>
          </div>
          <div class="mt-4 overflow-x-auto">
            <Table
              :columns="auditColumns"
              :data-source="auditItems"
              :loading="auditLoading"
              :pagination="false"
              :row-key="(record: any) => record.id"
              :scroll="{ x: 940 }"
              data-pf-audit-table
              size="small"
            >
              <template #bodyCell="{ column, record }">
                <template v-if="column.dataIndex === 'action'">
                  <Tag>{{ ACTION_LABEL[record.action] ?? record.action }}</Tag>
                </template>
                <template v-else-if="column.dataIndex === 'createdAt'">
                  <span class="orp-mono">{{ record.createdAt }}</span>
                </template>
                <template v-else-if="column.dataIndex === 'detail'">
                  <Tooltip :title="record.detail">
                    <span class="text-xs text-muted-foreground">
                      {{ record.detail }}
                    </span>
                  </Tooltip>
                </template>
                <template v-else-if="column.dataIndex === 'target'">
                  <Tooltip :title="record.target">
                    <span class="text-xs text-muted-foreground">
                      {{ record.target }}
                    </span>
                  </Tooltip>
                </template>
              </template>
              <template #emptyText>
                <Empty
                  :image="Empty.PRESENTED_IMAGE_SIMPLE"
                  class="orp-empty"
                  description="暂无操作记录"
                />
              </template>
            </Table>
          </div>
          <div class="mt-4 flex justify-end">
            <Pagination
              :current="auditPage"
              :page-size="auditPageSize"
              :show-size-changer="false"
              :total="auditTotal"
              data-pf-audit-pagination
              @change="handleAuditPageChange"
            />
          </div>
        </section>

        <!-- OTP 绑定 / 关闭弹窗 -->
        <OtpBindModal ref="otpBindModal" @success="handleOtpSuccess" />
      </div>
    </Spin>
  </Page>
</template>
