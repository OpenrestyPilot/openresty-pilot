<script lang="ts" setup>
import { computed } from 'vue';

import { useAntdDesignTokens } from '@vben/hooks';
import { preferences, usePreferences } from '@vben/preferences';

import { App, ConfigProvider, theme } from 'ant-design-vue';

import { antdLocale } from '#/locales';

defineOptions({ name: 'App' });

const { isDark } = usePreferences();
const { tokens } = useAntdDesignTokens();

const tokenTheme = computed(() => {
  const algorithm = isDark.value
    ? [theme.darkAlgorithm]
    : [theme.defaultAlgorithm];

  // antd 紧凑模式算法
  if (preferences.app.compact) {
    algorithm.push(theme.compactAlgorithm);
  }

  // 次级文字取主题变量；首帧读不到时回落到 antd 自己的次级色。
  const mutedRaw = getComputedStyle(document.documentElement)
    .getPropertyValue('--muted-foreground')
    .trim();
  const muted = mutedRaw ? `hsl(${mutedRaw})` : tokens.colorTextSecondary;

  return {
    algorithm,
    token: {
      ...tokens,
      // 值班室里的仪器：控件 32 高，强调字重 500，层次靠字号与颜色而不是字重。
      colorTextTertiary: muted,
      controlHeight: 32,
      fontWeightStrong: 500,
    },
    components: {
      // 表头当标签不当标题：透明底、无分隔线，数据行成为主体。
      Button: {
        fontWeight: 500,
      },
      Card: {
        headerFontSize: 14,
      },
      Segmented: {
        borderRadius: 6,
        trackBg: 'transparent',
      },
      Table: {
        cellPaddingBlock: 12,
        headerBg: 'transparent',
        headerColor: muted,
        headerSplitColor: 'transparent',
      },
      // 徽标只承担语义；中性徽标不着色，靠文字区分。
      Tag: {
        borderRadiusSM: 4,
        defaultBg: 'transparent',
        defaultColor: muted,
      },
    },
  };
});
</script>

<template>
  <ConfigProvider :locale="antdLocale" :theme="tokenTheme">
    <App>
      <RouterView />
    </App>
  </ConfigProvider>
</template>