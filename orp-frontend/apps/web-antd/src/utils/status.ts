/**
 * 状态字典唯一来源（unslop color pass）。
 *
 * 改造前节点运行态在 5 处各写一份，其中「节点指标抽屉」与「配置比对」两份键名仍是
 * online/offline/maintenance，对 running/paused/stopped 渲染空白或英文 key。
 * 这里按 NodeStatus 对齐，其他位置只引用。
 */

export type Tone =
  | 'danger'
  | 'info'
  | 'neutral'
  | 'success'
  | 'warning';

/** antd Tag 只承担语义：正常 / 进行中 / 待处理 / 失败，其余一律中性。 */
export const TONE_TAG: Record<Tone, 'default' | 'error' | 'processing' | 'success' | 'warning'> = {
  danger: 'error',
  info: 'processing',
  neutral: 'default',
  success: 'success',
  warning: 'warning',
};

export const TONE_TEXT: Record<Tone, string> = {
  danger: 'text-destructive',
  info: 'text-primary',
  neutral: 'text-muted-foreground',
  success: 'text-success',
  warning: 'text-warning',
};

export const TONE_DOT: Record<Tone, string> = {
  danger: 'bg-destructive',
  info: 'bg-primary',
  neutral: 'bg-muted-foreground/60',
  success: 'bg-success',
  warning: 'bg-warning',
};

export type NodeStatus = 'maintenance' | 'paused' | 'running' | 'stopped';

export const NODE_STATUS: Record<NodeStatus, { label: string; tone: Tone }> = {
  maintenance: { label: '维护中', tone: 'warning' },
  paused: { label: '已暂停', tone: 'neutral' },
  running: { label: '运行中', tone: 'success' },
  stopped: { label: '已停止', tone: 'danger' },
};

export const NODE_STATUS_OPTIONS = (
  Object.keys(NODE_STATUS) as NodeStatus[]
).map((value) => ({ label: NODE_STATUS[value].label, value }));

export function nodeStatusMeta(status?: string) {
  return (
    NODE_STATUS[status as NodeStatus] ?? {
      label: status || '未知',
      tone: 'neutral' as Tone,
    }
  );
}

export type HealthState = 'degraded' | 'offline' | 'online' | 'unknown';

export const HEALTH_STATE: Record<HealthState, { label: string; tone: Tone }> = {
  degraded: { label: '不稳定', tone: 'warning' },
  offline: { label: '离线', tone: 'danger' },
  online: { label: '在线', tone: 'success' },
  unknown: { label: '未知', tone: 'neutral' },
};

export function healthMeta(state?: string) {
  return HEALTH_STATE[state as HealthState] ?? HEALTH_STATE.unknown;
}