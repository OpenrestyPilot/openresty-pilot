<script lang="ts" setup>
import { computed } from 'vue';

import { AuthPageLayout } from '@vben/layouts';
import { preferences } from '@vben/preferences';

import OtpVerifyModal from '#/views/_core/authentication/otp-verify-modal.vue';

const appName = computed(() => preferences.app.name);
const logo = computed(() => preferences.logo.source);
const logoDark = computed(() => preferences.logo.sourceDark);
</script>

<template>
  <AuthPageLayout
    :app-name="appName"
    :logo="logo"
    :logo-dark="logoDark"
    page-description="多中心节点、站点、配置与发布，一处收敛"
    page-title="OpenResty 网关的配置真源"
  />
  <!-- OTP 两步验证弹窗：登录页触发 OTP_REQUIRED 时在此拉起（auth.ts 拦截 → otp store）。
       注意：AuthPageLayout 无默认插槽，必须平级挂载（antd Modal teleport 至 body） -->
  <OtpVerifyModal />
</template>