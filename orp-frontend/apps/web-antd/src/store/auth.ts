import type { Recordable, UserInfo } from '@vben/types';

import { ref } from 'vue';
import { useRouter } from 'vue-router';

import { LOGIN_PATH } from '@vben/constants';
import { preferences } from '@vben/preferences';
import { resetAllStores, useAccessStore, useUserStore } from '@vben/stores';

import { notification } from 'ant-design-vue';
import { defineStore } from 'pinia';

import {
  getAccessCodesApi,
  getCaptchaChallengeApi,
  getUserInfoApi,
  heartbeatSessionApi,
  loginApi,
  logoutApi,
} from '#/api';
import { $t } from '#/locales';
import { resolveLoginRedirect } from '#/utils/redirect';
import { useOtpStore } from './otp';

export const useAuthStore = defineStore('auth', () => {
  const accessStore = useAccessStore();
  const userStore = useUserStore();
  const router = useRouter();
  const otpStore = useOtpStore();

  const loginLoading = ref(false);

  /**
   * 异步处理登录操作
   * Asynchronously handle the login process
   * @param params 登录表单数据
   */
  async function authLogin(
    params: Recordable<any>,
    onSuccess?: () => Promise<void> | void,
  ) {
    // 异步处理用户登录操作并获取 accessToken
    let userInfo: null | UserInfo = null;
    try {
      loginLoading.value = true;
      // 表单里出现 captcha 字段说明服务端开启了验证码：先用滑块校验结果换取
      // 服务端签发的一次性票据，再连同登录参数一起提交。
      const loginParams: Recordable<any> = { ...params };
      if (loginParams.captcha !== undefined) {
        const challenge = await getCaptchaChallengeApi();
        loginParams.captchaTicket = challenge.ticket;
        delete loginParams.captcha;
      }
      const { accessToken, previousLoginAt, previousLoginIP } =
        await loginApi(loginParams);

      // 如果成功获取到 accessToken
      if (accessToken) {
        accessStore.setAccessToken(accessToken);
        await heartbeatSessionApi();

        // 获取用户信息并存储到 accessStore 中
        const [fetchUserInfoResult, accessCodes] = await Promise.all([
          fetchUserInfo(),
          getAccessCodesApi(),
        ]);

        userInfo = fetchUserInfoResult;

        userStore.setUserInfo(userInfo);
        accessStore.setAccessCodes(accessCodes);

        // 登录过期标记可能残留在本地存储，且过期重登时不需要跳转；
        // 但若当前就在登录页，必须跳转，否则表现为「登录成功却仍停在登录页」。
        const expiredFlag = accessStore.loginExpired;
        // 登录成功后的落点：优先回跳拦截前的原始页面，其次用户首页。
        const redirectTarget = resolveLoginRedirect(
          router.currentRoute.value.query?.redirect,
          {
            fallback: userInfo.homePath || preferences.app.defaultHomePath,
            loginPath: LOGIN_PATH,
          },
        );
        if (expiredFlag) {
          accessStore.setLoginExpired(false);
        }
        const onLoginRoute = router.currentRoute.value.path === LOGIN_PATH;
        if (onSuccess) {
          await onSuccess?.();
        } else if (onLoginRoute || !expiredFlag) {
          await router.push(redirectTarget);
        }

        if (userInfo?.realName) {
          notification.success({
            description: `${$t('authentication.loginSuccessDesc')}:${userInfo?.realName}${previousLoginAt ? ` · 上次登录：${previousLoginAt}${previousLoginIP ? ` · IP：${previousLoginIP}` : ''}` : ' · 首次登录'}`,
            duration: 3,
            message: $t('authentication.loginSuccess'),
          });
        }
      }
    } catch (error: any) {
      // OTP 拦截：账户开启两步验证但未提交动态口令 → 拉起 OTP 验证弹窗，
      // 校验通过后携带 otpCode 重放登录流程
      const isOtpRequired =
        error?.response?.data?.code === 'OTP_REQUIRED' ||
        error?.response?.data?.error === 'OTP_REQUIRED' ||
        error?.message === 'OTP_REQUIRED';
      if (isOtpRequired) {
        otpStore.open(
          params,
          async (otpCode: string) => {
            await authLogin({ ...params, otpCode }, onSuccess);
          },
        );
      }
      // 其余错误由全局拦截器统一提示，这里不吞掉
      throw error;
    } finally {
      loginLoading.value = false;
    }

    return {
      userInfo,
    };
  }

  async function logout(redirect: boolean = true) {
    try {
      await logoutApi();
    } catch {
      // 不做任何处理
    }
    resetAllStores();
    accessStore.setLoginExpired(false);

    // 已经在登录页时不能再带 redirect：此时 currentRoute.fullPath 就是登录页本身，
    // 会把登录页当成回跳目标，反复登出还会让 URL 逐跳变长。
    // On the login page the current route is the login page itself, so carrying it as
    // `redirect` would point the next login straight back at the login page.
    const currentRoute = router.currentRoute.value;
    const alreadyOnLogin = currentRoute.path === LOGIN_PATH;

    // 回登录页带上当前路由地址
    await router.replace({
      path: LOGIN_PATH,
      query:
        redirect && !alreadyOnLogin ? { redirect: currentRoute.fullPath } : {},
    });
  }

  async function fetchUserInfo() {
    const userInfo = await getUserInfoApi();
    userStore.setUserInfo(userInfo);
    return userInfo;
  }

  function $reset() {
    loginLoading.value = false;
  }

  return {
    $reset,
    authLogin,
    fetchUserInfo,
    loginLoading,
    logout,
  };
});
