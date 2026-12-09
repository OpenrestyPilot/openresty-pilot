<script lang="ts" setup>
import type { AuditLog } from '#/api';

import { ref } from 'vue';

import { useVbenDrawer } from '@vben/common-ui';

import { Descriptions, DescriptionsItem, Tag } from 'ant-design-vue';

import { TONE_TAG } from '#/utils/status';

import { auditActionMeta, auditModuleText } from './meta';

defineOptions({ name: 'AuditDetailDrawer' });

const record = ref<AuditLog>();

const [Drawer, drawerApi] = useVbenDrawer<{ record?: AuditLog }>({
  class: 'w-[560px]',
  onOpenChange(isOpen) {
    if (isOpen) {
      const log = drawerApi.getData()?.record;
      record.value = log;
      if (log) {
        drawerApi.setState({
          title: `审计详情 #${log.id}`,
        });
      }
    }
  },
  title: '审计详情',
});
</script>

<template>
  <Drawer>
    <Descriptions v-if="record" :column="1" bordered size="small" title="操作记录">
      <DescriptionsItem label="记录 ID">{{ record.id }}</DescriptionsItem>
      <DescriptionsItem label="操作时间">{{ record.createdAt }}</DescriptionsItem>
      <DescriptionsItem label="操作人">
        {{ record.operator }}（{{ record.ip }}）
      </DescriptionsItem>
      <DescriptionsItem label="变更模块">
        <Tag>{{ auditModuleText(record.module) }}</Tag>
      </DescriptionsItem>
      <DescriptionsItem label="操作类型">
        <Tag :color="TONE_TAG[auditActionMeta(record.action).tone]">
          {{ auditActionMeta(record.action).label }}
        </Tag>
      </DescriptionsItem>
      <DescriptionsItem label="目标资源">
        <code class="rounded bg-muted px-2 py-0.5 font-mono text-xs text-muted-foreground">
          {{ record.target }}
        </code>
      </DescriptionsItem>
      <DescriptionsItem label="变更详情">
        <p class="mb-0 leading-6 text-foreground">
          {{ record.detail }}
        </p>
      </DescriptionsItem>
    </Descriptions>
  </Drawer>
</template>