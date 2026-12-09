import { Modal } from 'ant-design-vue';

/**
 * 全站弹层宽度阶梯（unslop details pass）。
 *
 * 改造前全站抽屉/弹窗有 420/460/480/520/560/640/680/760/860/880/980 十一种取值，
 * 同一语义（表单、详情、证据）在不同页面宽度不同。收敛为四档：
 * sm 轻量确认、md 单列表单/短详情、lg 标准表单、xl 差异与证据类宽视图。
 */
export const MODAL_WIDTH = {
  lg: 680,
  md: 560,
  sm: 420,
  xl: 880,
} as const;

export const DRAWER_WIDTH = {
  lg: 680,
  md: 560,
  sm: 480,
  xl: 880,
} as const;

/** 空值统一用长破折号，避免 `-` / `—` / “暂无” 三种写法混用。 */
export const EMPTY_VALUE = '—';

export interface ConfirmRemovalOptions {
  /** 被操作对象，含引号，例如「华东生产中心」 */
  label: string;
  /** 后果说明，一句，不带句号 */
  detail?: string;
  /** 确认按钮文案，默认「确认删除」 */
  okText?: string;
  onOk: () => Promise<unknown> | unknown;
}

/**
 * 破坏性操作统一确认（unslop details pass）。
 * 列表删除、级联删除、撤销密钥、清屏等一律走这里，文案与主按钮危险态保持一致。
 */
export function confirmRemoval(options: ConfirmRemovalOptions) {
  Modal.confirm({
    cancelText: '取消',
    content: options.detail,
    okButtonProps: { danger: true },
    okText: options.okText ?? '确认删除',
    onOk: options.onOk,
    title: `删除${options.label}？`,
  });
}

export interface ConfirmActionOptions {
  title: string;
  detail?: string;
  okText: string;
  onOk: () => Promise<unknown> | unknown;
  danger?: boolean;
}

/** 非删除但不可撤销的动作（停用、撤销、回滚、接管）统一确认。 */
export function confirmAction(options: ConfirmActionOptions) {
  Modal.confirm({
    cancelText: '取消',
    content: options.detail,
    okButtonProps: { danger: options.danger ?? false },
    okText: options.okText,
    onOk: options.onOk,
    title: options.title,
  });
}