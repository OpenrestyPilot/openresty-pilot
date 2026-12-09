/**
 * 审计日志字典唯一来源（列表筛选、列表徽标、详情抽屉共用）。
 *
 * 颜色只承担语义：新增成功、修改进行中、删除失败、权限类操作待人工、其余流程中
 * 性；模块属于分类，一律不写 color。
 */
import type { Tone } from '#/utils/status';

export interface AuditActionMeta {
  label: string;
  tone: Tone;
}

export const AUDIT_MODULE_TEXT: Record<string, string> = {
  center: '中心管理',
  user: '用户管理',
  dns: 'DNS 解析器',
  http: 'HTTP 流量',
  'ip-group': 'IP 组管理',
  node: '节点实例',
  publish: '配置下发',
  role: '角色管理',
  setting: '系统配置',
  stream: 'Stream 流量',
  tls: 'TLS 证书',
  upstream: '上游服务器组',
};

export const AUDIT_ACTION_META: Record<string, AuditActionMeta> = {
  abort: { label: '中止', tone: 'neutral' },
  advance: { label: '推进', tone: 'neutral' },
  assign: { label: '分配', tone: 'warning' },
  create: { label: '新增', tone: 'success' },
  delete: { label: '删除', tone: 'danger' },
  offline: { label: '下线', tone: 'neutral' },
  'reset-password': { label: '重置密码', tone: 'warning' },
  update: { label: '修改', tone: 'info' },
};

export const AUDIT_MODULE_OPTIONS = Object.entries(AUDIT_MODULE_TEXT).map(
  ([value, label]) => ({ label, value }),
);

export const AUDIT_ACTION_OPTIONS = Object.entries(AUDIT_ACTION_META).map(
  ([value, meta]) => ({ label: meta.label, value }),
);

export function auditModuleText(module: string) {
  return AUDIT_MODULE_TEXT[module] ?? module;
}

export function auditActionMeta(action: string): AuditActionMeta {
  return AUDIT_ACTION_META[action] ?? { label: action, tone: 'neutral' };
}