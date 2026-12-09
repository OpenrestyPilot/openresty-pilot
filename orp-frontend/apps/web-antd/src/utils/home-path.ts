import type { DeploymentMode } from '#/api';

import { getInstallationInfoApi } from '#/api';

/**
 * 首页落点按部署模式解析。
 *
 * 单机版没有多中心概念，`router/access.ts` 会裁掉「中心管理」(Center) 路由，
 * 若首页仍按 preferences 里静态的 `/centers` 跳转，登录后必然落进 404，
 * 404 页的「返回首页」又指回根路由，形成打不开的回环。
 */
const STANDALONE_HOME_PATH = '/dashboard';
const CLUSTER_HOME_PATH = '/centers';

let cachedMode: DeploymentMode | undefined;
let pendingMode: Promise<DeploymentMode> | undefined;
let resolvedHomePath: string | undefined;

function homePathForMode(mode: DeploymentMode | undefined): string {
  return mode === 'standalone' ? STANDALONE_HOME_PATH : CLUSTER_HOME_PATH;
}

/**
 * 安装模式在进程内只请求一次；取不到时按集群版处理，避免菜单被误裁剪。
 */
export async function resolveInstallationMode(): Promise<DeploymentMode> {
  if (cachedMode) {
    return cachedMode;
  }
  pendingMode ??= getInstallationInfoApi()
    .then((info) => {
      cachedMode = info.mode;
      return info.mode;
    })
    .catch(() => {
      cachedMode = 'cluster' as DeploymentMode;
      return cachedMode;
    })
    .finally(() => {
      pendingMode = undefined;
    });
  return await pendingMode;
}

/**
 * 路由守卫在拿到安装模式与可访问菜单后回填真实首页，
 * 供根路由重定向这类同步场景读取。
 */
export function setResolvedHomePath(path: string): void {
  resolvedHomePath = path;
}

export function getResolvedHomePath(): string {
  return resolvedHomePath ?? STANDALONE_HOME_PATH;
}

/** 菜单（含子级）里第一个可用路径，用于首页本身不可访问时的兜底。 */
export function firstMenuPath(menus: unknown[] | undefined): string | undefined {
  for (const item of menus ?? []) {
    const node = item as { children?: unknown[]; path?: string };
    if (typeof node.path === 'string' && node.path.startsWith('/')) {
      return node.path;
    }
    const childPath = firstMenuPath(node.children);
    if (childPath) {
      return childPath;
    }
  }
  return undefined;
}

/** 菜单（含子级）里的全部路径。 */
export function collectMenuPaths(
  menus: unknown[] | undefined,
  acc: string[] = [],
): string[] {
  for (const item of menus ?? []) {
    const node = item as { children?: unknown[]; path?: string };
    if (typeof node.path === 'string' && node.path.startsWith('/')) {
      acc.push(node.path);
    }
    collectMenuPaths(node.children, acc);
  }
  return acc;
}

/**
 * 解析可落地的首页：优先按模式选首页，不可访问时退到第一个菜单项。
 */
export function resolveLandingPath(
  mode: DeploymentMode,
  menus: unknown[] | undefined,
): string {
  const preferred = homePathForMode(mode);
  const paths = collectMenuPaths(menus);
  if (paths.includes(preferred)) {
    return preferred;
  }
  return firstMenuPath(menus) ?? preferred;
}

/**
 * 站点归属维度：按部署模式区分。
 *
 * - 多中心：站点按「中心」归属，下钻链路是 中心 → 站点 → 路由。
 * - 单机（单中心）：站点按「节点」归属，下钻链路是 节点 → 站点 → 路由。
 * - 集群（单中心多节点）：沿用中心维度——同一中心的多个节点共用一套站点配置，
 *   若要真正做成节点级站点，需要后端给站点加 nodeId 并按节点裁剪渲染。
 */
export type OwnershipKind = 'center' | 'node';

export async function resolveOwnershipKind(): Promise<OwnershipKind> {
  const mode = await resolveInstallationMode();
  return mode === 'standalone' ? 'node' : 'center';
}