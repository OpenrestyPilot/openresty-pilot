import type { NodeStatus } from '#/api';
import type { Tone } from '#/utils/status';

import {
  NODE_STATUS,
  NODE_STATUS_OPTIONS,
  TONE_DOT,
  TONE_TAG,
  TONE_TEXT,
} from '#/utils/status';

/**
 * 节点运行状态视觉元数据：状态点 + 语义色文字。
 * 状态字典的唯一来源是 `#/utils/status`，这里只做再导出，保留原有导出名避免破坏引用。
 */
export interface StatusMeta {
  /** 状态点类名 */
  dot: string;
  /** 中文状态名 */
  label: string;
  /** antd Tag 语义色 */
  tag: 'default' | 'error' | 'processing' | 'success' | 'warning';
  /** 语义文字色 */
  text: string;
  tone: Tone;
}

const STATUS_VALUES_TUPLE = [
  'running',
  'paused',
  'stopped',
  'maintenance',
] as const;

export const STATUS_META = Object.fromEntries(
  STATUS_VALUES_TUPLE.map((value) => {
    const meta = NODE_STATUS[value];
    return [
      value,
      {
        dot: TONE_DOT[meta.tone],
        label: meta.label,
        tag: TONE_TAG[meta.tone],
        text: TONE_TEXT[meta.tone],
        tone: meta.tone,
      } satisfies StatusMeta,
    ];
  }),
) as Record<NodeStatus, StatusMeta>;

/** 运行状态枚举顺序（状态下拉以 running 打头展示） */
export const STATUS_VALUES = STATUS_VALUES_TUPLE;

/** 列表筛选用下拉选项（与 `#/utils/status` 同一份） */
export const STATUS_OPTIONS = NODE_STATUS_OPTIONS;