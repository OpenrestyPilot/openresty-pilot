<script lang="ts" setup>
import type { HttpListener, LocationRule } from '#/api';
import type { HttpListenerPreview } from '#/api';

import { computed, onMounted, ref } from 'vue';
import { RouterLink, useRoute } from 'vue-router';

import { Page, useVbenDrawer } from '@vben/common-ui';

import {
  Button,
  Card,
  Descriptions,
  DescriptionsItem,
  Empty,
  Input,
  message,
  Modal,
  Spin,
  Switch,
  Table,
  Tag,
} from 'ant-design-vue';

import {
  getHttpListenerPreviewApi,
  listHttpListenersApi,
  listNodesApi,
  updateHttpListenerExpertApi,
} from '#/api';
import { useViewMode } from '#/composables/use-view-mode';
import { resolveOwnershipKind } from '#/utils/home-path';
import { confirmRemoval, EMPTY_VALUE, MODAL_WIDTH } from '#/utils/ui';
import HttpRoutesDrawer from '#/views/http/routes-drawer.vue';

defineOptions({ name: 'SiteDetail' });

const { isExpert } = useViewMode();
const route = useRoute();

const loading = ref(false);
const site = ref<HttpListener>();

// 归属维度随安装模式：单机版按节点，其余按中心。
const ownership = ref<'center' | 'node'>('center');
const ownerName = ref('');
const ownerLabel = computed(() =>
  ownership.value === 'node' ? '所属节点' : '所属中心',
);
const ownerValue = computed(() => {
  if (site.value?.nodeName) {
    return site.value.nodeName;
  }
  return ownership.value === 'node'
    ? ownerName.value || '本机节点'
    : (site.value?.centerName ?? EMPTY_VALUE);
});

const [RoutesDrawer, routesDrawerApi] = useVbenDrawer({
  connectedComponent: HttpRoutesDrawer,
});

const pageTitle = computed(() =>
  site.value ? `${site.value.domain}:${site.value.port}` : '站点详情',
);
const pageDescription = computed(() =>
  site.value
    ? `${ownerLabel.value}：${ownerValue.value} · 路由规则 ${site.value.routeCount ?? 0} 条`
    : '站点是「域名 + 端口 + 路由规则」的对外服务单元，路由规则挂在该站点下',
);

async function load() {
  loading.value = true;
  try {
    ownership.value = await resolveOwnershipKind();
    if (ownership.value === 'node') {
      try {
        const nodes = await listNodesApi({ page: 1, pageSize: 50 });
        ownerName.value = nodes.items?.[0]?.name ?? '';
      } catch {
        ownerName.value = '';
      }
    }
    const result = await listHttpListenersApi({ page: 1, pageSize: 500 });
    const id = Number(route.params.id);
    site.value = result.items?.find((item) => item.id === id);
    if (!site.value) {
      message.warning('未找到该站点，可能已被删除');
    }
  } catch {
    // 请求异常由全局拦截器提示
  } finally {
    loading.value = false;
  }
}

function openRoutes() {
  if (site.value) {
    routesDrawerApi.setData({ record: site.value }).open();
  }
}

function routeTarget(row: LocationRule) {
  if (row.upstream) return row.upstream;
  if (row.rootPath) return row.rootPath;
  if (row.returnCode) return `${row.returnCode}`;
  return EMPTY_VALUE;
}

function routeTypeLabel(row: LocationRule) {
  if (row.upstream) return '反向代理';
  if (row.rootPath) return '静态文件';
  if (row.returnCode) return '直接返回';
  return '未配置';
}

/** 专家接管：直接维护 server 级指令，并可把站点标记为"已接管" */
const expertOpen = ref(false);
const expertSaving = ref(false);
const expertManaged = ref(false);
const expertRows = ref<Array<{ name: string; value: string }>>([]);

function openExpert() {
  if (!site.value) return;
  expertManaged.value = site.value.expertManaged ?? false;
  expertRows.value = (site.value.directives ?? []).map((item) => ({
    name: item.name,
    value: item.value,
  }));
  expertOpen.value = true;
}

function addExpertRow() {
  expertRows.value.push({ name: '', value: '' });
}

function removeExpertRow(index: number) {
  const row = expertRows.value[index];
  confirmRemoval({
    detail: '仅从本次表单移除，保存后才会写入站点配置',
    label: `指令「${row?.name?.trim() || '未命名'}」`,
    onOk: () => {
      expertRows.value.splice(index, 1);
    },
  });
}

async function saveExpert() {
  if (!site.value) return;
  const rows = expertRows.value.filter((row) => row.name.trim() || row.value.trim());
  for (const row of rows) {
    if (!row.name.trim() || !row.value.trim()) {
      message.error('每条指令的指令名与取值都要填写');
      return;
    }
    if (!/^[A-Za-z_][A-Za-z0-9_-]*$/.test(row.name.trim())) {
      message.error(`指令名「${row.name}」不合法：只能以字母或下划线开头`);
      return;
    }
  }
  expertSaving.value = true;
  try {
    await updateHttpListenerExpertApi(site.value.id, {
      directives: rows.map((row) => ({ name: row.name.trim(), value: row.value.trim() })),
      expertManaged: expertManaged.value,
    });
    message.success('专家配置已保存');
    expertOpen.value = false;
    await load();
  } catch {
    // 错误提示由请求拦截器统一处理
  } finally {
    expertSaving.value = false;
  }
}

/** 专家视图：同一份配置的另一视角，看平台最终生成成什么样（只读） */
const previewOpen = ref(false);
const previewLoading = ref(false);
const preview = ref<HttpListenerPreview | null>(null);

async function openPreview() {
  if (!site.value) return;
  previewOpen.value = true;
  previewLoading.value = true;
  preview.value = null;
  try {
    preview.value = await getHttpListenerPreviewApi(site.value.id);
  } finally {
    previewLoading.value = false;
  }
}

async function copyPreview() {
  const text = preview.value?.config ?? '';
  if (!text) return;
  try {
    await navigator.clipboard.writeText(text);
    message.success('配置片段已复制');
  } catch {
    message.error('复制失败，请手动选择文本复制');
  }
}

const columns = [
  { dataIndex: 'path', key: 'path', title: '匹配路径', width: 220 },
  { dataIndex: 'matchType', key: 'matchType', title: '匹配方式', width: 120 },
  { key: 'type', title: '处理方式', width: 120 },
  { key: 'target', title: '目标', minWidth: 200 },
  { dataIndex: 'allowedMethods', key: 'allowedMethods', title: '允许方法', minWidth: 160 },
];

onMounted(load);
</script>

<template>
  <Page :description="pageDescription">
    <template #title>
      <div class="mb-1 flex flex-wrap items-center gap-1 text-xs">
        <RouterLink
          class="text-muted-foreground transition-colors hover:text-foreground"
          to="/http"
        >
          HTTP 站点
        </RouterLink>
        <span class="text-muted-foreground">/</span>
        <span class="text-muted-foreground">站点详情</span>
      </div>
      <div class="text-lg font-semibold">{{ pageTitle }}</div>
    </template>
    <template #extra>
      <div class="flex items-center gap-2">
        <Button v-if="isExpert" :disabled="!site" @click="openExpert">专家编辑</Button>
        <Button v-if="isExpert" :disabled="!site" @click="openPreview">配置预览</Button>
        <Button
          v-access:code="'orp:config:write'"
          :disabled="!site"
          type="primary"
          @click="openRoutes"
        >
          编辑路由
        </Button>
      </div>
    </template>

    <Modal
      v-model:open="expertOpen"
      :confirm-loading="expertSaving"
      :width="MODAL_WIDTH.lg"
      ok-text="保存"
      title="专家编辑 · 站点级配置"
      @ok="saveExpert"
    >
      <div class="flex flex-col gap-3 text-sm">
        <div class="flex items-center justify-between rounded-md border border-border bg-muted px-3 py-2">
          <div class="pr-3">
            <div class="text-sm font-medium">标记为「已由专家接管」</div>
            <div class="mt-1 text-xs text-muted-foreground">
              打开后，标准视图会提示该站点由专家维护，保存时不会改动这里的指令
            </div>
          </div>
          <Switch v-model:checked="expertManaged" />
        </div>
        <div class="flex items-center justify-between gap-3">
          <div class="text-xs text-muted-foreground">
            server 块内指令（如 client_max_body_size、ssl_protocols），仅对当前站点生效
          </div>
          <Button size="small" type="dashed" @click="addExpertRow">添加指令</Button>
        </div>
        <div v-if="expertRows.length === 0" class="text-xs text-muted-foreground">
          暂无指令。直接写指令前建议先在「配置预览」里核对平台生成的内容
        </div>
        <div
          v-for="(row, index) in expertRows"
          :key="index"
          class="flex flex-wrap items-center gap-2"
        >
          <Input v-model:value="row.name" class="!w-56" placeholder="指令名，如 client_max_body_size" size="small" />
          <Input v-model:value="row.value" class="min-w-0 flex-1" placeholder="取值，如 20m" size="small" />
          <Button danger size="small" type="link" @click="removeExpertRow(index)">删除</Button>
        </div>
      </div>
    </Modal>

    <Modal
      v-model:open="previewOpen"
      :footer="null"
      :width="MODAL_WIDTH.xl"
      title="专家视图 · 平台为该站点生成的配置"
    >
      <Spin :spinning="previewLoading">
        <div v-if="preview" class="flex flex-col gap-3 text-sm">
          <div class="rounded-md border border-border bg-muted px-3 py-2 text-xs text-muted-foreground">
            标准视图改表单，专家视图看到的是同一份配置最终渲染出来的 nginx 片段（只读）。需要改指令时，回到「编辑配置」里的指令区块修改，发布前仍会走预检与比对
          </div>
          <div class="flex flex-wrap items-center gap-2">
            <Tag>模式 {{ preview.mode }}</Tag>
            <Tag>{{ preview.routeCount }} 条路由</Tag>
            <Tag v-if="preview.files.length">{{ preview.files.length }} 个附带文件</Tag>
            <Button class="ml-auto" size="small" @click="copyPreview">复制配置</Button>
          </div>
          <pre class="orp-code max-h-96 overflow-auto">{{ preview.config }}</pre>
        </div>
        <Empty
          v-else-if="!previewLoading"
          :image="Empty.PRESENTED_IMAGE_SIMPLE"
          class="orp-empty"
          description="暂无预览"
        />
      </Spin>
    </Modal>

    <Spin :spinning="loading">
      <div v-if="site" class="flex flex-col gap-6">
        <Card size="small" title="站点配置">
          <Descriptions :column="3" size="small">
            <DescriptionsItem label="绑定域名">{{ site.domain || EMPTY_VALUE }}</DescriptionsItem>
            <DescriptionsItem label="监听端口">
              <span class="orp-mono">{{ site.port }}</span>
            </DescriptionsItem>
            <DescriptionsItem :label="ownerLabel">{{ ownerValue }}</DescriptionsItem>
            <DescriptionsItem label="TLS 证书">
              <Tag v-if="site.tlsCertId" color="success">{{ site.certName }}</Tag>
              <Tag v-else>明文</Tag>
            </DescriptionsItem>
            <DescriptionsItem label="路由规则">{{ site.routeCount ?? 0 }} 条</DescriptionsItem>
            <DescriptionsItem label="站点模式">
              <Tag v-if="site.mode === 'observe'">观察（只记录不阻断）</Tag>
              <Tag v-else-if="site.mode === 'maintenance'" color="warning">维护（统一维护页）</Tag>
              <Tag v-else color="success">拦截（命中策略即拒绝）</Tag>
            </DescriptionsItem>
            <DescriptionsItem label="站点限流">
              <span v-if="!site.rateLimit?.enabled">未开启</span>
              <Tag v-else>
                {{ site.rateLimit.ratePerSecond }} 次/秒 · 突发 {{ site.rateLimit.burst ?? 0 }}
              </Tag>
            </DescriptionsItem>
            <DescriptionsItem label="API 名单">
              <Tag v-if="site.apiInventory?.enabled">
                开启 · {{ site.apiInventory.entries?.length ?? 0 }} 条接口
              </Tag>
              <Tag v-else>未开启</Tag>
            </DescriptionsItem>
            <DescriptionsItem label="地理位置">
              <Tag v-if="site.geoPolicy?.enabled">
                {{ site.geoPolicy.mode === 'allow' ? '只放行' : '名单内拒绝' }} · {{ site.geoPolicy.countries?.length ?? 0 }} 个国家
              </Tag>
              <Tag v-else>未开启</Tag>
            </DescriptionsItem>
            <DescriptionsItem label="访问时间">
              <span v-if="!site.accessWindows?.length">全天</span>
              <span v-else class="text-xs">
                {{ site.accessWindows.map((w) => `${(w.days?.length ? w.days.join(',') : '每天')} ${w.start}-${w.end}`).join('；') }}
              </span>
            </DescriptionsItem>
          </Descriptions>
        </Card>

        <Card size="small" title="路由规则">
          <template #extra>
            <span class="text-xs text-muted-foreground">
              路由挂在站点下：路径匹配 → 上游 / 静态目录 / 直接返回
            </span>
          </template>
          <Empty
            v-if="!site.routes?.length"
            :image="Empty.PRESENTED_IMAGE_SIMPLE"
            class="orp-empty"
            description="暂无路由规则"
          />
          <Table
            v-else
            :columns="columns"
            :data-source="site.routes"
            :pagination="false"
            row-key="id"
            size="small"
          >
            <template #bodyCell="{ column, record }">
              <template v-if="column.key === 'matchType'">
                <Tag>{{ record.matchType ?? '前缀匹配' }}</Tag>
              </template>
              <template v-else-if="column.key === 'type'">
                <Tag>{{ routeTypeLabel(record) }}</Tag>
              </template>
              <template v-else-if="column.key === 'target'">
                <span class="orp-mono text-xs">{{ routeTarget(record) }}</span>
              </template>
              <template v-else-if="column.key === 'allowedMethods'">
                <span class="orp-mono text-xs">
                  {{ record.allowedMethods?.length ? record.allowedMethods.join(', ') : '全部' }}
                </span>
              </template>
            </template>
          </Table>
        </Card>
      </div>
      <Empty
        v-else-if="!loading"
        :image="Empty.PRESENTED_IMAGE_SIMPLE"
        class="orp-empty"
        description="未找到站点"
      />
    </Spin>

    <RoutesDrawer @success="load" />
  </Page>
</template>