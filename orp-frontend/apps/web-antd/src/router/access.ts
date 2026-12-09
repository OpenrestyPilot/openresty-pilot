import type {
  ComponentRecordType,
  GenerateMenuAndRoutesOptions,
} from '@vben/types';

import type { RouteRecordRaw } from 'vue-router';

import type { DeploymentMode } from '#/api';

import { generateAccessible } from '@vben/access';
import { preferences } from '@vben/preferences';
import { useAccessStore } from '@vben/stores';
import { mapTree } from '@vben/utils';

import { message } from 'ant-design-vue';

import { getAllMenusApi } from '#/api';
import { BasicLayout, IFrameView } from '#/layouts';
import { $t } from '#/locales';
import { resolveInstallationMode } from '#/utils/home-path';

const forbiddenComponent = () => import('#/views/_core/fallback/forbidden.vue');

// 部署模式可见性：单机版没有多中心概念，只在集群版/多中心出现的入口在这里声明。
// 新增多中心专属入口时，把路由 name 加到这里即可，无需改路由文件。
const routeDeployModes: Record<string, DeploymentMode[]> = {
  Center: ['cluster', 'multi-center'],
};

// 上表的「路径 → 允许的部署模式」镜像：守卫用它把被裁掉入口上的历史链接送回首页，
// 而不是让用户停在 404。新增多中心专属入口时同样要在这里补一行。
const routeDeployModePaths: Record<string, DeploymentMode[]> = {
  '/centers': ['cluster', 'multi-center'],
};

/** 该路径是否因部署模式被裁掉（单机版访问 /centers 属于这种情况）。 */
export function isPathHiddenByDeployMode(
  path: string,
  mode: DeploymentMode,
): boolean {
  const allowed = routeDeployModePaths[path];
  return Boolean(allowed) && !allowed?.includes(mode);
}

function filterRoutesByDeployMode(
  routes: RouteRecordRaw[],
  mode: DeploymentMode,
): RouteRecordRaw[] {
  return routes
    .filter((route) => {
      const allowed =
        typeof route.name === 'string' ? routeDeployModes[route.name] : undefined;
      return !allowed || allowed.includes(mode);
    })
    .map((route) =>
      route.children
        ? { ...route, children: filterRoutesByDeployMode(route.children, mode) }
        : route,
    );
}

async function generateAccess(options: GenerateMenuAndRoutesOptions) {
  const pageMap: ComponentRecordType = import.meta.glob('../views/**/*.vue');

  // 安装时选择的部署模式决定菜单范围；取不到时按集群版处理，避免菜单被误裁剪。
  const mode = await resolveInstallationMode();

  const permissionByRoute: Record<string, string> = {
    AuditLog: 'orp:audit:read',
    ConfigPublish: 'orp:publish',
    SystemSetting: 'orp:read',
  };
  const requiredPermissions = ['orp:read', 'orp:audit:read', 'orp:publish', 'orp:node:operate', 'orp:system:manage', 'orp:secrets:read'];
  const assignedCodes = useAccessStore().accessCodes;
  // 超管可能是「roles 含 super」或「codes 含 *」两种形态；刷新后 accessCodes 可能为空，
  // 只认 codes 会把所有动态路由过滤掉，表现为登录后任何页面都 404。
  const superUser = assignedCodes.includes('*') || (options.roles ?? []).includes('super');
  const accessCodes = superUser
    ? [...new Set([...assignedCodes, ...requiredPermissions, '*'])]
    : assignedCodes;
  const routes = mapTree(filterRoutesByDeployMode(options.routes, mode), (route) => {
    if (typeof route.name !== 'string' || route.name === 'Profile') return route;
    const authority = route.name === 'System' || ['SystemUser', 'SystemRole', 'SystemPerm', 'SystemConsumers'].includes(route.name)
      ? ['super']
      : [permissionByRoute[route.name] ?? 'orp:read'];
    route.meta = { ...route.meta!, authority };
    return route;
  });

  const layoutMap: ComponentRecordType = {
    BasicLayout,
    IFrameView,
  };

  return await generateAccessible(preferences.app.accessMode, {
    ...options,
    roles: [...(options.roles ?? []), ...accessCodes],
    routes,
    fetchMenuListAsync: async () => {
      message.loading({
        content: `${$t('common.loadingMenu')}...`,
        duration: 1.5,
      });
      return await getAllMenusApi();
    },
    // 可以指定没有权限跳转403页面
    forbiddenComponent,
    // 如果 route.meta.menuVisibleWithForbidden = true
    layoutMap,
    pageMap,
  });
}

export { generateAccess };
