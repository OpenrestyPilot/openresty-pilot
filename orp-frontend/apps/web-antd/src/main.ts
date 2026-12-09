import { initPreferences, updatePreferences } from '@vben/preferences';
import { unmountGlobalLoading } from '@vben/utils';

import { overridesPreferences } from './preferences';

/**
 * 设计语言版本。旧浏览器缓存里的偏好优先于 overrides（vben 的合并顺序），
 * 会把品牌色、圆角与页脚带回旧值。设计语言只迁移一次，之后用户在偏好面板里的
 * 选择仍然生效。
 */
const DESIGN_REV_KEY = 'orp-design-rev';
const DESIGN_REV = '1';

/**
 * 应用初始化完成之后再进行页面加载渲染
 */
async function initApplication() {
  // name用于指定项目唯一标识
  // 用于区分不同项目的偏好设置以及存储数据的key前缀以及其他一些需要隔离的数据
  const env = import.meta.env.PROD ? 'prod' : 'dev';
  const appVersion = import.meta.env.VITE_APP_VERSION;
  const namespace = `${import.meta.env.VITE_APP_NAMESPACE}-${appVersion}-${env}`;

  // app偏好设置初始化
  await initPreferences({
    namespace,
    overrides: overridesPreferences,
  });

  if (localStorage.getItem(DESIGN_REV_KEY) !== DESIGN_REV) {
    updatePreferences({
      footer: { enable: false },
      theme: {
        builtinType: 'default',
        colorPrimary: 'hsl(174 74% 27%)',
        radius: '0.5',
      },
    });
    localStorage.setItem(DESIGN_REV_KEY, DESIGN_REV);
  }

  // 启动应用并挂载
  // vue应用主要逻辑及视图
  const { bootstrap } = await import('./bootstrap');
  await bootstrap(namespace);

  // 移除并销毁loading
  unmountGlobalLoading();
}

initApplication();