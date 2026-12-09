import { defineOverridesPreferences } from '@vben/preferences';

/**
 * @description 项目配置文件
 * 只需要覆盖项目中的一部分配置，不需要的配置不用覆盖，会自动使用默认配置
 * !!! 更改配置后请清空缓存，否则可能不生效
 */
export const overridesPreferences = defineOverridesPreferences({
  // overrides
  app: {
    defaultHomePath: '/centers',
    name: 'ORP',
    timezone: 'Asia/Shanghai',
    watermark: true,
    watermarkContent: 'ORP',
  },
  breadcrumb: {
    enable: true,
    hideOnlyOne: false,
    showHome: true,
    showIcon: false,
    styleType: 'normal',
  },
  copyright: {
    companyName: 'Daoke',
    companySiteLink: 'https://www.daoke.net',
    date: '2026',
    // 覆盖历史缓存里的占位备案号：留空即不渲染
    icp: '',
  },
  footer: {
    // 页脚只放模板占位信息（示例备案号、版权），不承载真实运维信息，直接关闭
    enable: false,
  },
  header: {
    mode: 'static',
  },
  widget: {
    fullscreenButtonPosition: 'none',
    languageToggleButtonPosition: 'none',
    notificationButtonPosition: 'none',
    order: [
      'globalSearch',
      'preferences',
      'themeToggle',
      'timezone',
      'lockScreenBtn',
      'logoutBtn',
    ],
    refreshButtonPosition: 'none',
  },
  logo: {
    enable: true,
    source: '/orp-logo-dark.svg',
    sourceDark: '/orp-logo.svg',
  },
  theme: {
    // ORP 是值班室里的仪器：石墨中性面 + 单一青绿信号色（与大屏同一支 accent）
    builtinType: 'default',
    colorPrimary: 'hsl(174 74% 27%)',
    mode: 'auto',
    radius: '0.5',
    semiDarkSidebar: true,
  },
});
