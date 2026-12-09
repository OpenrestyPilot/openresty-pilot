<script lang="ts" setup>
import type { CandidateDetail, CandidateJob, ConfigurationCandidate } from '#/api/orp/candidates';
import type { PublishStrategy } from '#/api/orp/publish';
import type { Center, NodeItem } from '#/api/orp/types';

import { computed, onMounted, ref, watch } from 'vue';
import { useRouter } from 'vue-router';

import { Page } from '@vben/common-ui';
import { useAccessStore } from '@vben/stores';

import { Alert, Button, Card, Checkbox, Descriptions, DescriptionsItem, Drawer, Empty, InputNumber, message, Modal, Select, Spin, Tag } from 'ant-design-vue';

import { listCentersApi, listNodesApi } from '#/api';
import {
  actOnConfigurationCandidateApi, createConfigurationCandidateApi, getConfigurationCandidateApi,
  getValidationCenterPolicyApi, listConfigurationCandidatesApi, publishConfigurationCandidateApi, updateValidationCenterPolicyApi,
} from '#/api/orp/candidates';
import { confirmAction, DRAWER_WIDTH, MODAL_WIDTH } from '#/utils/ui';

const centers = ref<Center[]>([]);
const nodes = ref<NodeItem[]>([]);
const centerId = ref<number>();
const records = ref<ConfigurationCandidate[]>([]);
const total = ref(0);
const archived = ref(false);
const loading = ref(false);
const policy = ref<number>();
const policyDefault = ref(false);
const policyLoading = ref(false);
const policySaving = ref(false);
const createOpen = ref(false);
const createBusy = ref(false);
const newCenterId = ref<number>();
const nodeIds = ref<number[]>([]);
const concurrency = ref(1);
const maxInflight = ref(1);
const createPolicyDefault = ref(false);
const detailOpen = ref(false);
const detailBusy = ref(false);
const detail = ref<CandidateDetail>();
const retryOpen = ref(false);
const retryNode = ref<number>();
const retryCandidate = ref<Pick<CandidateDetail, 'id' | 'publishOnValidationSuccess'>>();
const actionBusy = ref(false);
const router = useRouter();
const accessStore = useAccessStore();
const canWriteConfig = computed(() => accessStore.accessCodes.includes('*') || accessStore.accessCodes.includes('orp:config:write'));
const canPublish = computed(() => accessStore.accessCodes.includes('*') || accessStore.accessCodes.includes('orp:publish'));
const autoPublish = ref(false);
const autoPublishMode = ref<'all' | 'weighted'>('all');
const autoPublishBatches = ref(2);
const autoPublishCanary = ref(false);
const autoPublishWait = ref(60);
const centerOptions = computed(() => centers.value.map(({ id, name }) => ({ label: name, value: id })));
const nodeOptions = computed(() => nodes.value.map(({ id, name, host }) => ({ label: `${name} · ${host}`, value: id })));
const latestAttempt = computed(() => detail.value?.attempts.at(-1));
const centerName = computed(() => centers.value.find((c) => c.id === centerId.value)?.name ?? '—');
/** 重试会新建一次尝试，序号取已有最大尝试号 +1 */
const nextAttemptNo = computed(() => {
  const numbers = detail.value?.attempts.map((a) => a.attemptNo) ?? [];
  return numbers.length ? Math.max(...numbers) + 1 : 1;
});

const labels: Record<string, string> = {
  adapter_required: '缺少校验适配器', cancelled: '已取消', completed: '已完成', failed: '失败', paused: '已暂停',
  passed: '通过', queued: '排队中', running: '运行中', stopped: '已停止', unknown: '结果未知',
};
function stateLabel(value?: null | string) { return value ? labels[value] ?? value : '暂无尝试'; }
/** 校验状态只承担语义：通过=成功，失败/停止/取消=失败，需人工=待处理，运行中=进行中 */
function stateColor(value?: null | string) {
  if (value === 'passed' || value === 'completed') return 'success';
  if (['cancelled', 'failed', 'stopped'].includes(value ?? '')) return 'error';
  if (['adapter_required', 'unknown'].includes(value ?? '')) return 'warning';
  if (value === 'running' || value === 'queued') return 'processing';
  return 'default';
}
function publishStateLabel(value: string) {
  const labels: Record<string, string> = {
    aborted: '发布批次已中止', failed: '发布失败或未启动', not_requested: '未请求自动发布', preparing: '正在创建发布批次', recovery_required: '批次需要人工核对',
    started: '发布批次已创建或执行中', succeeded: '发布成功', waiting_validation: '等待校验全部通过',
  };
  return labels[value] ?? value;
}
function publishStateColor(value: string) {
  if (value === 'succeeded') return 'success';
  if (value === 'failed' || value === 'aborted' || value === 'recovery_required') return 'error';
  if (value === 'preparing' || value === 'started') return 'processing';
  if (value === 'waiting_validation') return 'warning';
  return 'default';
}
function canManuallyPublish(row: Pick<ConfigurationCandidate, 'attemptState' | 'publishBatchId' | 'publishState'>) {
  return row.attemptState === 'completed' && row.publishBatchId === null && row.publishState !== 'preparing' && row.publishState !== 'waiting_validation';
}
function openPublishBatch(batchId: number) {
  void router.push({ name: 'ConfigPublish', query: { batchId: String(batchId) } });
}
async function loadList() {
  loading.value = true;
  try {
    const result = await listConfigurationCandidatesApi({ archived: archived.value || undefined, centerId: centerId.value, page: 1, pageSize: 100 });
    records.value = result.items;
    total.value = result.total;
  } catch { records.value = []; total.value = 0; }
  finally { loading.value = false; }
}
async function loadPolicy(id: number, forCreate = false) {
  if (!forCreate) policyLoading.value = true;
  try {
    const result = await getValidationCenterPolicyApi(id);
    if (forCreate) {
      maxInflight.value = result.maxInflight;
      concurrency.value = Math.min(concurrency.value, result.maxInflight);
      createPolicyDefault.value = Boolean(result.default);
    } else {
      policy.value = result.maxInflight;
      policyDefault.value = Boolean(result.default);
    }
  } catch { if (!forCreate) policy.value = undefined; }
  finally { if (!forCreate) policyLoading.value = false; }
}
async function loadNodes(id: number) {
  try { nodes.value = (await listNodesApi({ centerId: id, page: 1, pageSize: 200 })).items; }
  catch { nodes.value = []; }
}
watch(centerId, (id) => { void loadList(); if (id) void loadPolicy(id); else policy.value = undefined; });
watch(newCenterId, (id) => { nodeIds.value = []; nodes.value = []; if (id) void Promise.all([loadNodes(id), loadPolicy(id, true)]); });
watch(nodeIds, (ids) => {
  if (ids.length > 0 && autoPublishBatches.value > ids.length) autoPublishBatches.value = Math.min(5, ids.length);
}, { deep: true });
async function init() {
  try {
    centers.value = (await listCentersApi({ page: 1, pageSize: 200 })).items;
    centerId.value = centers.value[0]?.id;
  } catch { centers.value = []; }
}
async function savePolicy() {
  if (!centerId.value || policy.value === undefined) return;
  policySaving.value = true;
  try {
    const saved = await updateValidationCenterPolicyApi(centerId.value, policy.value);
    policy.value = saved.maxInflight;
    policyDefault.value = Boolean(saved.default);
    message.success('中心校验并发上限已保存');
  } catch { /* 统一请求拦截器负责展示 4xx/RBAC 错误。 */ }
  finally { policySaving.value = false; }
}
async function openCreate() {
  newCenterId.value = centerId.value;
  concurrency.value = 1;
  nodeIds.value = [];
  autoPublish.value = false;
  autoPublishMode.value = 'all';
  autoPublishBatches.value = 2;
  autoPublishCanary.value = false;
  autoPublishWait.value = 60;
  createOpen.value = true;
  if (centerId.value) await Promise.all([loadNodes(centerId.value), loadPolicy(centerId.value, true)]);
}
async function createCandidate() {
  if (!newCenterId.value || nodeIds.value.length === 0) { message.warning('请选择中心和至少一个目标节点'); return; }
  createBusy.value = true;
  try {
    const publishStrategy: PublishStrategy | undefined = autoPublish.value
      ? {
          mode: autoPublishMode.value,
          ...(autoPublishMode.value === 'weighted' ? { batchCount: autoPublishBatches.value } : {}),
          canary: { enabled: autoPublishMode.value === 'weighted' && autoPublishCanary.value, waitSeconds: autoPublishWait.value },
        }
      : undefined;
    const created = await createConfigurationCandidateApi({
      centerId: newCenterId.value,
      nodeIds: nodeIds.value,
      concurrency: concurrency.value,
      publishOnValidationSuccess: autoPublish.value,
      publishStrategy,
    });
    message.success(`候选 ${created.id} 已创建，状态：${stateLabel(created.status)}`);
    createOpen.value = false;
    centerId.value = newCenterId.value;
    await loadList();
    await openDetail(created.id);
  } catch { /* 保留表单；统一请求拦截器展示权限或状态冲突。 */ }
  finally { createBusy.value = false; }
}
function confirmManualPublish(row: Pick<ConfigurationCandidate, 'attemptState' | 'id' | 'publishBatchId' | 'publishState'>) {
  if (!canManuallyPublish(row)) return;
  confirmAction({
    detail: '将使用当前冻结快照创建发布批次，向目标节点发布配置并可能触发 reload；服务端会再次核验全部节点校验结果、候选快照、目标节点、发布基线与当前发布权限',
    okText: '确认创建发布批次',
    onOk: () => manualPublish(row.id),
    title: `发布已通过校验的候选 ${row.id}？`,
  });
}
async function manualPublish(id: number) {
  actionBusy.value = true;
  try {
    const result = await publishConfigurationCandidateApi(id);
    message.success(`发布批次 ${result.batchId} 已创建，共 ${result.total} 个目标节点`);
    await loadList();
    if (detail.value?.id === id) await refreshDetail();
  } catch { /* 统一请求拦截器显示权限、校验或基线冲突。 */ }
  finally { actionBusy.value = false; }
}
async function openDetail(id: number) {
  detailOpen.value = true;
  detailBusy.value = true;
  detail.value = undefined;
  try { detail.value = await getConfigurationCandidateApi(id); }
  catch { detailOpen.value = false; }
  finally { detailBusy.value = false; }
}
async function refreshDetail() {
  if (!detail.value) return;
  detailBusy.value = true;
  try { detail.value = await getConfigurationCandidateApi(detail.value.id); }
  catch { /* 统一拦截器展示错误。 */ }
  finally { detailBusy.value = false; }
}
async function candidateAction(row: Pick<ConfigurationCandidate, 'id'>, action: 'archive' | 'continue' | 'restore' | 'stop') {
  actionBusy.value = true;
  try {
    await actOnConfigurationCandidateApi(row.id, action);
    await loadList();
    if (detail.value?.id === row.id) await refreshDetail();
  } catch { /* 服务端负责最终状态与 RBAC 校验。 */ }
  finally { actionBusy.value = false; }
}
function startRetry(row: Pick<CandidateDetail, 'id' | 'publishOnValidationSuccess'>, job: CandidateJob) {
  retryCandidate.value = row;
  retryNode.value = job.nodeId;
  retryOpen.value = true;
}
async function retry() {
  if (!retryCandidate.value || !retryNode.value) return;
  actionBusy.value = true;
  try {
    await actOnConfigurationCandidateApi(retryCandidate.value.id, 'retry', { nodeId: retryNode.value });
    retryOpen.value = false;
    await loadList();
    await refreshDetail();
  } catch { /* 仅失败/未知任务可重试，服务端响应为准。 */ }
  finally { actionBusy.value = false; }
}
onMounted(init);
</script>

<template>
  <Page auto-content-height title="配置候选与校验" description="冻结配置快照并查看目标节点校验证据。校验只检查冻结候选本身、不会激活配置：发布需显式授权并确认。">
    <div class="flex h-full min-h-0 flex-col gap-6 overflow-auto">
      <Card size="small" title="不可变候选">
        <template #extra>
          <div class="flex items-center gap-2">
            <Checkbox v-model:checked="archived" @change="loadList">仅看已归档</Checkbox>
            <Button @click="loadList">刷新</Button>
            <Button v-access:code="'orp:config:write'" type="primary" :disabled="!centerId" @click="openCreate">创建候选</Button>
          </div>
        </template>
        <div class="mb-4 flex flex-wrap items-center gap-2">
          <Select v-model:value="centerId" :options="centerOptions" allow-clear class="w-56" placeholder="按中心筛选" show-search option-filter-prop="label" />
          <span class="text-xs text-muted-foreground">共 {{ total }} 条</span>
          <span v-if="records.length < total" class="text-xs text-muted-foreground">当前展示前 {{ records.length }} 条</span>
        </div>
        <Spin :spinning="loading">
          <div v-if="records.length" class="grid grid-cols-1 gap-4 xl:grid-cols-2">
            <Card v-for="row in records" :key="row.id" size="small">
              <div class="flex flex-col gap-3">
                <div class="flex flex-wrap items-center justify-between gap-2">
                  <div class="flex items-center gap-2">
                    <span class="text-sm font-medium">候选 {{ row.id }}</span>
                    <Tag :color="stateColor(row.attemptState)">{{ stateLabel(row.attemptState) }}</Tag>
                    <Tag v-if="row.publishOnValidationSuccess">校验通过后自动发布</Tag>
                    <Tag v-if="row.archived">已归档</Tag>
                    <Tag v-if="row.blocked" color="warning">阻塞</Tag>
                  </div>
                  <span class="orp-mono text-xs text-muted-foreground">{{ row.createdAt }}</span>
                </div>
                <div class="break-all text-xs text-muted-foreground">{{ row.candidateUuid }} · 中心 {{ row.centerId }} · {{ row.creator }}</div>
                <div class="break-all orp-mono text-xs">SHA-256 {{ row.digest }}</div>
                <div class="flex justify-between gap-3 text-sm"><span>目标节点：{{ row.targetIds.join(', ') }}</span><span>尝试 {{ row.attemptNo ?? '—' }} · 并发 {{ row.concurrency ?? '—' }}</span></div>
                <div class="flex flex-wrap items-center gap-2 text-xs"><span class="text-muted-foreground">发布状态：</span><Tag :color="publishStateColor(row.publishState)">{{ publishStateLabel(row.publishState) }}</Tag><span v-if="row.publishError" class="text-destructive">{{ row.publishError }}</span><Button v-if="row.publishBatchId" type="link" size="small" @click="openPublishBatch(row.publishBatchId)">打开批次 {{ row.publishBatchId }}</Button></div>
                <div v-if="row.publishOnValidationSuccess && row.publishState === 'waiting_validation'" class="text-xs text-muted-foreground">只有全部冻结目标校验通过才会启动自动发布；失败或结果未知不会自动发布。</div>
                <Alert v-if="row.blocker" :message="row.blocker" show-icon type="warning" />
                <div class="flex justify-end gap-2 border-t pt-2"><Button v-if="canManuallyPublish(row)" v-access:code="'orp:publish'" type="primary" ghost :loading="actionBusy" @click="confirmManualPublish(row)">手动发布</Button><Button type="link" @click="openDetail(row.id)">详情 / Diff</Button><Button v-if="row.archived" v-access:code="'orp:config:write'" type="link" :loading="actionBusy" @click="candidateAction(row, 'restore')">恢复</Button><Button v-else v-access:code="'orp:config:write'" type="link" :loading="actionBusy" @click="candidateAction(row, 'archive')">归档</Button></div>
              </div>
            </Card>
          </div>
          <Empty
            v-else-if="!loading"
            :image="Empty.PRESENTED_IMAGE_SIMPLE"
            class="orp-empty"
            description="此筛选条件下没有候选"
          />
        </Spin>
      </Card>

      <Card size="small" title="中心校验策略">
        <div v-if="centerId" class="flex flex-wrap items-center gap-3">
          <span class="text-sm font-medium">{{ centerName }}</span>
          <Spin :spinning="policyLoading">
            <div class="flex flex-wrap items-center gap-3">
              <span class="text-sm">每中心最大并发</span>
              <InputNumber v-model:value="policy" :min="1" :max="32" :disabled="!canWriteConfig" />
              <Tag v-if="policyDefault">当前使用默认值</Tag>
              <Button v-access:code="'orp:config:write'" type="primary" :loading="policySaving" @click="savePolicy">保存策略</Button>
            </div>
          </Spin>
          <span class="text-xs text-muted-foreground">范围 1–32；降低上限只影响后续调度，不中断已运行任务。</span>
        </div>
        <div v-else class="text-sm text-muted-foreground">选择中心后可编辑该校验并发上限</div>
      </Card>
    </div>

    <Modal v-model:open="createOpen" title="创建不可变配置候选" :confirm-loading="createBusy" ok-text="冻结并排队校验" :width="MODAL_WIDTH.lg" @ok="createCandidate">
      <div class="space-y-4 py-2">
        <div class="flex items-center gap-3"><span class="w-24 shrink-0">中心</span><Select v-model:value="newCenterId" :options="centerOptions" placeholder="选择所属中心" show-search option-filter-prop="label" class="w-full" /></div>
        <div class="flex items-start gap-3"><span class="w-24 shrink-0 pt-1">目标节点</span><Select v-model:value="nodeIds" :options="nodeOptions" :disabled="!newCenterId" mode="multiple" placeholder="选择冻结目标节点" show-search option-filter-prop="label" class="w-full" /></div>
        <div class="flex items-center gap-3"><span class="w-24 shrink-0">尝试并发</span><InputNumber v-model:value="concurrency" :min="1" :max="maxInflight" /><span class="text-xs text-muted-foreground">中心上限 {{ maxInflight }}<template v-if="createPolicyDefault">（默认值）</template></span></div>
        <div class="rounded-md border border-border p-3">
          <Checkbox v-model:checked="autoPublish" :disabled="!canPublish">校验全部通过后自动创建发布批次</Checkbox>
          <div class="mt-1 text-xs text-muted-foreground">默认关闭。启用后必须最新一次校验完成且所有冻结目标均通过；失败或结果未知不会触发。自动发布仍受当前权限、快照、目标及基线复核约束。<template v-if="!canPublish">当前账号没有发布权限，无法启用此选项。</template></div>
          <div v-if="autoPublish" class="mt-3 flex flex-wrap items-center gap-3">
            <span>发布方式</span><Select v-model:value="autoPublishMode" :options="[{ label: '全量', value: 'all' }, { label: '权重分批', value: 'weighted' }]" class="w-36" />
            <template v-if="autoPublishMode === 'weighted'"><span>批次数</span><InputNumber v-model:value="autoPublishBatches" :min="1" :max="Math.max(1, Math.min(5, nodeIds.length))" /><Checkbox v-model:checked="autoPublishCanary">启用金丝雀观察</Checkbox><template v-if="autoPublishCanary"><span>观察秒数</span><InputNumber v-model:value="autoPublishWait" :min="1" :max="300" /></template></template>
            <span v-else class="text-xs text-muted-foreground">金丝雀观察仅适用于权重分批。</span>
          </div>
        </div>
      </div>
    </Modal>

    <Drawer v-model:open="detailOpen" :width="DRAWER_WIDTH.xl" destroy-on-close title="候选详情与校验证据">
      <Spin :spinning="detailBusy">
        <template v-if="detail">
          <div class="mb-4 flex flex-wrap items-center justify-between gap-2">
            <div class="flex items-center gap-2"><span class="text-sm font-medium">候选 {{ detail.id }}</span><Tag :color="stateColor(latestAttempt?.state)">{{ stateLabel(latestAttempt?.state) }}</Tag><Tag v-if="detail.archived">已归档</Tag></div>
            <div class="flex gap-2">
              <Button @click="refreshDetail">刷新状态</Button>
              <Button v-if="latestAttempt?.state === 'completed' && canManuallyPublish({ attemptState: latestAttempt.state, publishState: detail.publishState, publishBatchId: detail.publishBatchId })" v-access:code="'orp:publish'" type="primary" ghost :loading="actionBusy" @click="confirmManualPublish({ id: detail.id, attemptState: latestAttempt.state, publishState: detail.publishState, publishBatchId: detail.publishBatchId })">手动发布</Button>
              <Button v-if="latestAttempt?.state === 'paused'" v-access:code="'orp:config:write'" @click="candidateAction(detail, 'continue')">继续校验</Button>
              <Button v-if="latestAttempt?.state === 'paused'" v-access:code="'orp:config:write'" danger @click="candidateAction(detail, 'stop')">停止校验</Button>
            </div>
          </div>
          <Descriptions bordered size="small" :column="2">
            <DescriptionsItem label="候选 UUID"><span class="orp-mono">{{ detail.candidateUuid }}</span></DescriptionsItem>
            <DescriptionsItem label="中心">{{ detail.centerId }}</DescriptionsItem>
            <DescriptionsItem label="创建人">{{ detail.creator }}</DescriptionsItem>
            <DescriptionsItem label="创建时间"><span class="orp-mono">{{ detail.createdAt }}</span></DescriptionsItem>
            <DescriptionsItem label="摘要" :span="2"><span class="break-all orp-mono">{{ detail.digest }}</span></DescriptionsItem>
            <DescriptionsItem label="冻结目标节点" :span="2">{{ detail.targetIds.join(', ') }}</DescriptionsItem>
          </Descriptions>

          <Card class="mt-4" size="small" title="发布意图与批次">
            <div class="flex flex-wrap items-center gap-2">
              <Tag :color="detail.publishOnValidationSuccess ? 'success' : 'default'">{{ detail.publishOnValidationSuccess ? '校验通过后自动发布：已启用' : '校验通过后自动发布：未启用' }}</Tag>
              <Tag :color="publishStateColor(detail.publishState)">{{ publishStateLabel(detail.publishState) }}</Tag>
              <Button v-if="detail.publishBatchId" type="link" @click="openPublishBatch(detail.publishBatchId)">打开发布批次 {{ detail.publishBatchId }}</Button>
            </div>
            <div v-if="detail.publishError" class="mt-2 text-sm text-destructive">{{ detail.publishError }}</div>
            <div class="mt-2 text-xs text-muted-foreground">显式发布前服务端会重新校验权限、快照、目标节点与发布基线。</div>
          </Card>

          <Card class="mt-4" size="small" title="校验尝试与节点任务">
            <Empty v-if="detail.attempts.length === 0" :image="Empty.PRESENTED_IMAGE_SIMPLE" class="orp-empty" description="服务端未返回校验尝试" />
            <Card v-for="attempt in detail.attempts" :key="attempt.id" class="mb-3 last:mb-0" size="small">
              <template #title>
                <div class="flex flex-wrap items-center gap-2">
                  <span>尝试 {{ attempt.attemptNo }}</span>
                  <Tag :color="stateColor(attempt.state)">{{ stateLabel(attempt.state) }}</Tag>
                  <span class="text-xs text-muted-foreground">并发 {{ attempt.concurrency }}</span>
                </div>
              </template>
              <template #extra><span class="orp-mono text-xs text-muted-foreground">{{ attempt.createdAt }}<span v-if="attempt.finishedAt"> → {{ attempt.finishedAt }}</span></span></template>
              <Alert v-if="attempt.blocker" class="mb-3" :message="attempt.blocker" show-icon type="warning" />
              <div v-for="job in attempt.jobs" :key="`${attempt.id}-${job.nodeId}`" class="mb-3 rounded-md border border-border p-3 last:mb-0">
                <div class="flex flex-wrap items-center justify-between gap-2">
                  <div class="flex items-center gap-2">
                    <span class="text-sm font-medium">节点 {{ job.nodeId }}</span>
                    <Tag :color="stateColor(job.state)">{{ stateLabel(job.state) }}</Tag>
                  </div>
                  <Button v-if="attempt.id === latestAttempt?.id && (job.state === 'failed' || job.state === 'unknown')" v-access:code="'orp:config:write'" size="small" type="link" @click="startRetry(detail, job)">重试该节点</Button>
                </div>
                <div v-if="job.blocker" class="mt-2 text-xs text-warning">{{ job.blocker }}</div>
                <div v-if="job.command" class="mt-2 break-all orp-mono text-xs text-muted-foreground">命令：{{ job.command }}</div>
                <pre v-if="job.output" class="mt-2 max-h-56 overflow-auto whitespace-pre-wrap rounded-md bg-muted p-3 orp-mono text-xs">{{ job.output }}</pre>
                <div class="mt-2 orp-mono text-xs text-muted-foreground">开始：{{ job.startedAt || '—' }} · 完成：{{ job.finishedAt || '—' }}</div>
              </div>
            </Card>
          </Card>

          <Card class="mt-4" size="small" title="冻结基线 Diff">
            <Alert v-if="detail.diffs === undefined" message="API 未返回 Diff，需要该中心配置写入权限才能查看冻结文本 Diff" show-icon type="warning" />
            <Empty v-else-if="detail.diffs.length === 0" :image="Empty.PRESENTED_IMAGE_SIMPLE" class="orp-empty" description="服务端未返回基线 Diff 条目" />
            <Card v-for="diff in detail.diffs" :key="diff.nodeId" class="mb-3 last:mb-0" size="small">
              <template #title>节点 {{ diff.nodeId }} · +{{ diff.addedLines }} / −{{ diff.deletedLines }}</template>
              <template #extra><span class="text-xs text-muted-foreground">基线 {{ diff.baselineVersion || '无已发布版本' }}</span></template>
              <div class="mb-3 break-all orp-mono text-xs text-muted-foreground">基线摘要 {{ diff.baselineDigest || '—' }} → 候选摘要 {{ diff.candidateDigest }}</div>
              <details v-if="diff.semanticDiff.length" class="mb-3 text-xs">
                <summary class="cursor-pointer">语义变化 {{ diff.semanticDiff.length }} 项</summary>
                <pre class="mt-2 overflow-auto rounded-md bg-muted p-3 orp-mono">{{ JSON.stringify(diff.semanticDiff, null, 2) }}</pre>
              </details>
              <pre class="max-h-96 overflow-auto rounded-md bg-muted p-3 orp-mono text-xs leading-5"><span v-for="(line, index) in diff.textDiff" :key="index" :class="line.t === 1 ? 'bg-success/10 text-success' : line.t === -1 ? 'bg-destructive/10 text-destructive' : 'text-muted-foreground'">{{ line.t === 1 ? '+ ' : line.t === -1 ? '− ' : '  ' }}{{ line.s }}
</span></pre>
            </Card>
          </Card>
        </template>
      </Spin>
      <template #footer>
        <div class="flex justify-end">
          <Button @click="detailOpen = false">关闭</Button>
        </div>
      </template>
    </Drawer>

    <Modal v-model:open="retryOpen" title="创建校验重试尝试" :confirm-loading="actionBusy" ok-text="重试" :width="MODAL_WIDTH.md" @ok="retry">
      <div class="space-y-3 py-2">
        <Alert
          v-if="retryCandidate?.publishOnValidationSuccess"
          description="重试会新建一次尝试，包含全部冻结目标的校验任务，避免复用旧通过结果触发发布。"
          message="该候选启用了校验通过后自动发布"
          show-icon
          type="warning"
        />
        <Alert
          v-else
          description="重试会新建一次尝试，仅包含该节点的校验任务；服务端会再次确认该节点仍处于可重试状态。"
          :message="`将为节点 ${retryNode} 追加校验任务`"
          show-icon
          type="info"
        />
        <div class="text-xs text-muted-foreground">当前候选已有 {{ detail?.attempts.length ?? 0 }} 次校验尝试，本次为第 {{ nextAttemptNo }} 次。</div>
      </div>
    </Modal>
  </Page>
</template>