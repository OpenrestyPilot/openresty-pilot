<script lang="ts" setup>
import type { NginxInstanceItem } from '#/api';

import { computed, onMounted, ref } from 'vue';

import { Page } from '@vben/common-ui';

import {
  Alert,
  Button,
  Card,
  Checkbox,
  Empty,
  message,
  Select,
  Spin,
  Tag,
} from 'ant-design-vue';

import {
  listCentersApi,
  listNginxInstancesApi,
  takeoverNginxInstancesApi,
} from '#/api';
import { confirmAction, EMPTY_VALUE } from '#/utils/ui';

defineOptions({ name: 'NginxTakeover' });

const loading = ref(false);
const submitting = ref(false);
const instances = ref<NginxInstanceItem[]>([]);
const scannedAt = ref('');
const loadError = ref('');
const selected = ref<Set<number>>(new Set());
const centerId = ref<number | undefined>(undefined);
const centers = ref<Array<{ code?: string; id: number; name: string }>>([]);

const centerOptions = computed(() =>
  centers.value.map((center) => ({ label: center.name, value: center.id })),
);
const selectedCount = computed(() => selected.value.size);

/** 所选实例将写入的资源数量，用于接管前确认。 */
const selectedSummary = computed(() => {
  const rows = instances.value.filter((item) => selected.value.has(item.pid));
  return {
    listeners: rows.reduce((sum, item) => sum + item.listenPorts.length, 0),
    nodes: rows.length,
    unsupported: rows.reduce((sum, item) => sum + item.unsupportedCount, 0),
    upstreams: rows.reduce((sum, item) => sum + item.upstreamCount, 0),
  };
});

async function loadCenters() {
  try {
    const result = await listCentersApi({ page: 1, pageSize: 100 });
    const items = (result as any)?.items ?? (result as any) ?? [];
    centers.value = items;
    if (!centerId.value && items.length > 0) {
      centerId.value = items[0].id;
    }
  } catch {
    // 请求拦截器统一提示错误。
  }
}

async function load() {
  loading.value = true;
  loadError.value = '';
  try {
    const result = await listNginxInstancesApi();
    instances.value = result.items ?? [];
    scannedAt.value = result.scannedAt || '';
    // 接管是不可撤销的写入，默认不预选，由值班人逐个勾选。
    selected.value = new Set<number>();
  } catch (error) {
    loadError.value = (error as Error)?.message || '未知错误';
  } finally {
    loading.value = false;
  }
}

function toggle(pid: number) {
  const next = new Set(selected.value);
  if (next.has(pid)) {
    next.delete(pid);
  } else {
    next.add(pid);
  }
  selected.value = next;
}

async function submit() {
  const targetCenterId = centerId.value;
  if (!targetCenterId || selected.value.size === 0) {
    return;
  }
  const pids = [...selected.value];
  const summary = selectedSummary.value;
  confirmAction({
    detail: `将写入 ${summary.nodes} 个节点、${summary.listeners} 个监听、${summary.upstreams} 个上游组${
      summary.unsupported > 0
        ? `；${summary.unsupported} 条配置暂无法映射，会记入待人工清单`
        : ''
    }。只写平台资源，不改写或重启正在服务的实例`,
    okText: '确认接管',
    onOk: async () => {
      submitting.value = true;
      try {
        const result = await takeoverNginxInstancesApi({
          centerId: targetCenterId,
          pids,
        });
        const totals = result.totals;
        message.success(
          `已接管 ${totals.nodes} 个节点、${totals.listeners} 个监听、${totals.upstreams} 个上游组`,
        );
        const skipped = result.items.flatMap((item) => item.skipped ?? []);
        if (skipped.length > 0) {
          message.warning(`${skipped.length} 项需人工处理，详见接管明细`);
        }
        selected.value = new Set<number>();
        await load();
      } catch {
        // 请求拦截器统一提示错误，保留当前勾选以便重试。
      } finally {
        submitting.value = false;
      }
    },
    title: '接管所选 nginx 实例？',
  });
}

onMounted(async () => {
  await loadCenters();
  await load();
});
</script>

<template>
  <Page
    description="扫描本机全部 nginx 进程，把现有配置导入平台并登记为节点。接管只写平台资源，不会改写或重启正在服务的实例，运行配置的切换仍走候选校验与发布。"
    title="接管本机 Nginx"
  >
    <Card size="small">
      <div class="flex flex-wrap items-center justify-between gap-3">
        <div class="flex flex-wrap items-center gap-3">
          <Button :loading="loading" @click="load">重新扫描</Button>
          <span class="text-xs text-muted-foreground">
            最近扫描
            <span class="orp-mono">{{ scannedAt || EMPTY_VALUE }}</span>
          </span>
        </div>
        <div class="flex flex-wrap items-center gap-2">
          <span class="text-xs text-muted-foreground">接入中心</span>
          <Select
            v-model:value="centerId"
            :options="centerOptions"
            class="w-48"
            placeholder="选择中心"
          />
          <Button
            v-access:code="'orp:config:write'"
            :disabled="selectedCount === 0 || !centerId"
            :loading="submitting"
            type="primary"
            @click="submit"
          >
            接管所选（{{ selectedCount }}）
          </Button>
        </div>
      </div>

      <Alert v-if="loadError" class="mt-4" show-icon type="error">
        <template #message>扫描失败：{{ loadError }}</template>
        <template #action>
          <Button size="small" @click="load">重试</Button>
        </template>
      </Alert>

      <Spin :spinning="loading" class="mt-4 block">
        <div class="flex min-h-24 flex-col gap-3">
          <div
            v-for="item in instances"
            :key="item.pid"
            class="flex gap-3 rounded-lg border border-border p-3"
          >
            <Checkbox
              :checked="selected.has(item.pid)"
              :disabled="item.takenOver"
              @change="toggle(item.pid)"
            />
            <div class="min-w-0 flex-1">
              <div class="flex flex-wrap items-center gap-2">
                <span class="font-medium">{{ item.name }}</span>
                <Tag v-if="item.takenOver" color="success">已接管</Tag>
                <Tag v-if="item.ours">平台自身实例</Tag>
              </div>
              <div class="mt-1 break-all text-xs text-muted-foreground">
                {{ item.conf }}
              </div>
              <div class="mt-1 text-xs text-muted-foreground">
                端口 {{ item.listenPorts.join('、') || EMPTY_VALUE }} ·
                {{ item.serverCount }} 个 server ·
                {{ item.upstreamCount }} 个上游 ·
                {{ item.unsupportedCount }} 条未映射
              </div>
              <div v-if="item.loadError" class="mt-1 text-xs text-destructive">
                {{ item.loadError }}
              </div>
            </div>
          </div>
          <Empty
            v-if="!instances.length && !loading"
            :image="Empty.PRESENTED_IMAGE_SIMPLE"
            class="orp-empty"
            description="未发现 nginx 进程"
          />
        </div>
      </Spin>
    </Card>
  </Page>
</template>