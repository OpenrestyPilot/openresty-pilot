<script lang="ts" setup>
import { computed, onMounted, onUnmounted, watch } from 'vue';
import { useRouter } from 'vue-router';

import { AuthenticationLoginExpiredModal } from '@vben/common-ui';
import { useWatermark } from '@vben/hooks';
import { CircleHelp, SvgGithubIcon } from '@vben/icons';
import { BasicLayout, LockScreen, UserDropdown } from '@vben/layouts';
import { preferences, usePreferences } from '@vben/preferences';
import { useAccessStore, useUserStore } from '@vben/stores';
import { openWindow } from '@vben/utils';

import { $t } from '#/locales';
import { useAuthStore, usePublishStore } from '#/store';
import LoginForm from '#/views/_core/authentication/login.vue';
import OtpVerifyModal from '#/views/_core/authentication/otp-verify-modal.vue';

import PendingDeployButton from './widgets/pending-deploy-button.vue';
import ViewModeSwitch from './widgets/view-mode-switch.vue';
import { heartbeatSessionApi } from '#/api';

const router = useRouter();
const publishStore = usePublishStore();
const accessStore = useAccessStore();
const userStore = useUserStore();
const authStore = useAuthStore();
const { destroyWatermark, updateWatermark } = useWatermark();
const { isDark } = usePreferences();

function refreshPendingBadge() {
  // 发布页自己拉取并维护这份摘要，避免重复请求。
  if (router.currentRoute.value.name !== 'ConfigPublish') {
    publishStore.refresh();
  }
}

onMounted(refreshPendingBadge);
let sessionHeartbeat: ReturnType<typeof setInterval> | undefined;
onMounted(() => {
  sessionHeartbeat = setInterval(() => {
    if (accessStore.accessToken) void heartbeatSessionApi().catch(() => {});
  }, 30_000);
});
onUnmounted(() => {
  if (sessionHeartbeat) clearInterval(sessionHeartbeat);
});
watch(() => router.currentRoute.value.fullPath, refreshPendingBadge);

const menus = computed(() => [
  {
    handler: () => {
      router.push({ name: 'Profile' });
    },
    icon: 'lucide:user',
    text: $t('page.auth.profile'),
  },
  {
    handler: () => {
      router.push({ name: 'ApiDocs' });
    },
    icon: 'lucide:file-code-2',
    text: '接口文档',
  },
  {
    handler: () => {
      openWindow('https://github.com/OpenrestyPilot', {
        target: '_blank',
      });
    },
    icon: SvgGithubIcon,
    text: 'GitHub',
  },
  {
    handler: () => {
      openWindow('https://github.com/OpenrestyPilot/openresty-pilot/issues', {
        target: '_blank',
      });
    },
    icon: CircleHelp,
    text: '提交问题',
  },
]);

const avatar = computed(() => {
  return (
    userStore.userInfo?.avatar ||
    (isDark.value ? preferences.logo.sourceDark : preferences.logo.source)
  );
});

const accountLabel = computed(
  () => userStore.userInfo?.username || userStore.userInfo?.realName || '',
);

async function handleLogout() {
  await authStore.logout(false);
}

watch(
  () => ({
    enable: preferences.app.watermark,
    content: preferences.app.watermarkContent,
  }),
  async ({ enable, content }) => {
    if (enable) {
      // 纯色水印：不伪造渐变，透明度交给水印组件默认值。
      await updateWatermark({
        content:
          content ||
          `${userStore.userInfo?.username ?? ''} ${userStore.userInfo?.realName ?? ''}`.trim() ||
          'ORP',
      });
    } else {
      destroyWatermark();
    }
  },
  {
    immediate: true,
  },
);
</script>

<template>
  <BasicLayout
    :avatar
    :text="userStore.userInfo?.realName"
    @clear-preferences-and-logout="handleLogout"
    @logout="handleLogout"
  >
    <template #user-dropdown>
      <UserDropdown
        :avatar
        :menus
        :text="userStore.userInfo?.realName"
        :description="accountLabel"
        @clear-preferences-and-logout="handleLogout"
        @logout="handleLogout"
      />
    </template>
    <template #header-left-101>
      <div class="mx-1 flex shrink-0 items-center">
        <ViewModeSwitch />
      </div>
    </template>
    <template #header-right-0>
      <PendingDeployButton />
    </template>
    <template #lock-screen>
      <LockScreen :avatar @to-login="handleLogout" />
    </template>
    <template #extra>
      <AuthenticationLoginExpiredModal
        v-model:open="accessStore.loginExpired"
        :avatar
      >
        <LoginForm />
      </AuthenticationLoginExpiredModal>
      <!-- 登录二次验证：OTP_REQUIRED 拦截后由 otpStore 拉起 -->
      <OtpVerifyModal />
    </template>
  </BasicLayout>
</template>