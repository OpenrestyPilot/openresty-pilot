<script lang="ts" setup>
import { Radio, Tooltip } from 'ant-design-vue';

import { useViewMode } from '#/composables/use-view-mode';

const { setViewMode, viewMode } = useViewMode();

function onChange(event: any) {
  const value = event?.target?.value ?? viewMode.value;
  setViewMode(value === 'expert' ? 'expert' : 'standard');
}
</script>

<template>
  <Tooltip
    placement="bottom"
    title="专家视图额外开放 nginx 指令编辑与站点配置预览，平台级生效"
  >
    <Radio.Group
      :value="viewMode"
      button-style="solid"
      data-testid="orp-view-switch"
      size="small"
      @change="onChange"
    >
      <Radio.Button value="standard">标准</Radio.Button>
      <Radio.Button value="expert">专家</Radio.Button>
    </Radio.Group>
  </Tooltip>
</template>
