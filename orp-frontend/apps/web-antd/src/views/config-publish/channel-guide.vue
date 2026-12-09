<script lang="ts" setup>
import type { PublishChannelNode, PublishChannelState } from '#/api';

import { computed, onBeforeUnmount, onMounted, reactive, ref } from 'vue';
import { useRouter } from 'vue-router';

import { Button, Input, message, Radio, Spin, Steps, Tag } from 'ant-design-vue';

import { bootstrapNodeAgentApi, getPublishChannelApi } from '#/api';

const props = withDefaults(defineProps<{ compact?: boolean }>(), {
  compact: false,
});

const router = useRouter();
const loading = ref(false);
const state = ref<null | PublishChannelState>(null);
const commands = reactive<Record<number, { curl: string; docker: string }>>({});
const issuing = reactive<Record<number, boolean>>({});
const commandKind = reactive<Record<number, 'curl' | 'docker'>>({});
let timer: ReturnType<typeof setTimeout> | undefined;

const nodes = computed<PublishChannelNode[]>(() => state.value?.nodes ?? []);
const totals = computed(
  () =>
    state.value?.totals ?? {
      agentCount: 0,
      demoCount: 0,
      nodeTotal: 0,
      readyCount: 0,
      unreadyCount: 0,
    },
);
const unreadyNodes = computed(() => nodes.value.filter((n) => !n.ready));
const ready = computed(() => totals.value.readyCount > 0);
const agentUrlReady = computed(() => state.value?.agentPublicUrlConfigured ?? false);

/** 步骤 1 登记节点、步骤 2 配置 Agent 地址、步骤 3 接入并等待心跳、步骤 4 预检下发 */
const currentStep = computed(() => {
  if (totals.value.nodeTotal === 0) return 0;
  if (!agentUrlReady.value) return 1;
  if (!ready.value) return 2;
  if (totals.value.unreadyCount > 0) return 2;
  return 4;
});

const stepStatus = computed(() =>
  ready.value && agentUrlReady.value && totals.value.unreadyCount === 0
    ? 'finish'
    : 'process',
);

const stepItems = computed(() => [
  {
    description:
      totals.value.nodeTotal > 0
        ? `已登记 ${totals.value.nodeTotal} 个节点`
        : '还没有登记任何节点，先告诉平台要纳管哪台 OpenResty 主机',
    title: '登记节点',
  },
  {
    description: agentUrlReady.value
      ? 'Agent 对外地址已配置'
      : '生成接入命令前，需要告诉平台节点能访问的控制面地址',
    title: '配置 Agent 地址',
  },
  {
    description:
      totals.value.readyCount > 0
        ? `${totals.value.readyCount} 个节点已接入通道`
        : '生成接入命令，在目标主机执行并等待心跳',
    title: '接入通道',
  },
  {
    description: ready.value ? '选择节点执行预检并下发' : '通道就绪后即可下发配置',
    title: '预检并下发',
  },
]);

async function load(silent = false) {
  if (!silent) loading.value = true;
  try {
    state.value = await getPublishChannelApi();
  } catch {
    // 错误提示由请求拦截器统一处理
  } finally {
    loading.value = false;
    schedule();
  }
}

/** 通道未全部就绪时每 15 秒自动复查一次，就绪后停止轮询 */
function schedule() {
  if (timer) clearTimeout(timer);
  if (totals.value.unreadyCount > 0 || totals.value.nodeTotal === 0) {
    timer = setTimeout(() => void load(true), 15_000);
  }
}

onMounted(() => {
  void load();
});
onBeforeUnmount(() => {
  if (timer) clearTimeout(timer);
});

async function issue(node: PublishChannelNode) {
  issuing[node.id] = true;
  try {
    const result = await bootstrapNodeAgentApi(node.id);
    commands[node.id] = { curl: result.commands.curl, docker: result.commands.docker };
    commandKind[node.id] = 'curl';
    message.success('接入命令已生成，请在目标主机执行');
  } catch {
    // 错误提示由请求拦截器统一处理
  } finally {
    issuing[node.id] = false;
  }
}

async function copy(nodeId: number) {
  const value = commands[nodeId]?.[commandKind[nodeId] ?? 'curl'];
  if (!value) return;
  try {
    await navigator.clipboard.writeText(value);
    message.success('接入命令已复制');
  } catch {
    message.error('复制失败，请手动选择命令复制');
  }
}

function go(path: string) {
  void router.push(path);
}
</script>

<template>
  <Spin :spinning="loading">
    <!-- 通道就绪：只占一行，避免长期占用页面空间 -->
    <div
      v-if="ready && totals.unreadyCount === 0 && props.compact"
      class="flex flex-wrap items-center gap-2 rounded-lg border border-success/30 bg-success/10 px-4 py-3 text-sm text-success"
    >
      <span class="font-medium">发布通道已就绪</span>
      <span class="text-success/80">
        {{ totals.readyCount }} 个节点可下发（Agent {{ totals.agentCount }} · 演示容器
        {{ totals.demoCount }}）
      </span>
      <Button size="small" type="link" @click="load()">重新检测</Button>
    </div>

    <div
      v-else
      class="rounded-xl border border-border bg-card p-4"
    >
      <div class="flex flex-wrap items-center justify-between gap-2">
        <div>
          <div class="text-sm font-medium text-foreground">
            {{ ready ? '补充接入剩余节点' : '还没有可用的发布通道' }}
          </div>
          <div class="mt-1 text-xs text-muted-foreground">
            配置要真正上线，需要至少一个节点接入通道：由 Node Agent 心跳上报，或本机演示容器。
            按下面四步操作，平台会自动检测进度。
          </div>
        </div>
        <div class="flex items-center gap-2">
          <Tag v-if="ready" class="!m-0" color="success">
            可下发 {{ totals.readyCount }} 个
          </Tag>
          <Tag v-if="totals.unreadyCount > 0" class="!m-0" color="warning">
            待接入 {{ totals.unreadyCount }} 个
          </Tag>
          <Button size="small" @click="load()">重新检测</Button>
        </div>
      </div>

      <Steps
        class="mt-4"
        :current="currentStep"
        :items="stepItems"
        :status="stepStatus"
        size="small"
      />

      <div class="mt-4 flex flex-col gap-3">
        <div
          v-if="totals.nodeTotal === 0"
          class="rounded-lg border border-dashed border-border p-4 text-sm"
        >
          <div class="font-medium text-foreground">
            登记要纳管的 OpenResty 主机
          </div>
          <p class="mt-1 text-xs text-muted-foreground">
            登记后平台才会为该主机签发 Agent 接入命令。纳管本机时，主机地址填
            <code class="orp-mono">127.0.0.1</code> 即可。
          </p>
          <div class="mt-2 flex gap-2">
            <Button size="small" type="primary" @click="go('/nodes')">
              去注册节点
            </Button>
            <Button size="small" @click="load()">我已登记，重新检测</Button>
          </div>
        </div>

        <div
          v-if="totals.nodeTotal > 0 && !agentUrlReady"
          class="rounded-lg border border-dashed border-warning/40 bg-warning/10 p-4 text-sm"
        >
          <div class="font-medium text-foreground">
            配置节点可访问的 Agent 地址
          </div>
          <p class="mt-1 text-xs text-muted-foreground">
            快速接入命令里包含控制面的 Agent 接入地址，生成前必须先配置。到
            「设置 → 系统配置 → Agent 对外访问地址」（<code class="orp-mono">ORP_AGENT_PUBLIC_URL</code>）
            填入一个节点能访问的 HTTPS 地址，例如
            <code class="orp-mono">https://orp.example.com:18084</code>；该配置保存后需要重启控制面生效。
          </p>
          <div class="mt-2 flex gap-2">
            <Button size="small" type="primary" @click="go('/system-setting')">
              去配置
            </Button>
            <Button size="small" @click="load()">我已配置，重新检测</Button>
          </div>
        </div>

        <div
          v-for="node in agentUrlReady ? unreadyNodes : []"
          :key="node.id"
          class="rounded-lg border border-border p-3"
        >
          <div class="flex flex-wrap items-center justify-between gap-2">
            <div class="min-w-0">
              <div class="flex flex-wrap items-center gap-2 text-sm font-medium">
                <span class="truncate">{{ node.name }}</span>
                <Tag class="!m-0" color="warning">
                  {{ node.channel === 'none' ? '未接入通道' : '通道未就绪' }}
                </Tag>
                <span class="text-xs text-muted-foreground">{{ node.host }}</span>
              </div>
              <div class="mt-1 text-xs text-warning">
                {{ node.reason ?? '等待 Agent 心跳上报' }}
              </div>
            </div>
            <div class="flex shrink-0 items-center gap-2">
              <Button
                v-access:code="'orp:node:operate'"
                :loading="issuing[node.id]"
                size="small"
                type="primary"
                @click="issue(node)"
              >
                生成接入命令
              </Button>
              <Button size="small" @click="go('/nodes')">节点管理</Button>
            </div>
          </div>

          <div v-if="commands[node.id]" class="mt-2 space-y-2">
            <div class="flex items-center justify-between gap-2">
              <Radio.Group
                v-model:value="commandKind[node.id]"
                size="small"
                button-style="solid"
              >
                <Radio.Button value="curl">二进制 OpenResty</Radio.Button>
                <Radio.Button value="docker">Docker 容器</Radio.Button>
              </Radio.Group>
              <Button size="small" @click="copy(node.id)">复制命令</Button>
            </div>
            <Input.TextArea
              :auto-size="{ minRows: 4, maxRows: 10 }"
              class="orp-mono"
              :value="commands[node.id]?.[commandKind[node.id] ?? 'curl']"
              readonly
            />
            <div class="text-xs text-warning">
              在「{{ node.host }}」上执行该命令；Agent 首次心跳后本页会自动变为已接入。命令含节点凭据，不要外传。
            </div>
          </div>
        </div>

        <div v-if="ready" class="flex flex-wrap items-center gap-2 text-xs text-muted-foreground">
          <span>已就绪的节点可以直接下发配置。</span>
          <Button size="small" type="link" @click="go('/config-publish')">
            去预检并下发
          </Button>
        </div>
      </div>
    </div>
  </Spin>
</template>