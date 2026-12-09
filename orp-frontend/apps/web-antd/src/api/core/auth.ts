import { useAccessStore } from '@vben/stores';

import { baseRequestClient, requestClient } from '#/api/request';

export namespace AuthApi {
  /** 登录接口参数 */
  export interface LoginParams {
    /** 服务端签发的一次性验证码票据（开启验证码时必填） */
    captchaTicket?: string;
    /** OTP 动态口令（开启两步验证后必填） */
    otpCode?: string;
    password?: string;
    username?: string;
  }

  /** 登录接口返回值 */
  export interface LoginResult {
    accessToken: string;
    previousLoginAt?: string | null;
    previousLoginIP?: string | null;
  }

  export interface LoginConfig {
    captchaEnabled: boolean;
    /** Only present when an operator explicitly enables local-demo prefill. */
    password?: string;
    username: string;
  }

  export interface RefreshTokenResult {
    data: string;
    status: number;
  }

  /** 服务端签发的一次性验证码票据 */
  export interface CaptchaChallenge {
    expiresInSeconds: number;
    ticket: string;
  }
}

/**
 * 登录
 */
export async function loginApi(data: AuthApi.LoginParams) {
  return requestClient.post<AuthApi.LoginResult>('/auth/login', data);
}

/**
 * 获取服务端签发的一次性验证码票据。
 * 验证码不再由客户端布尔值声明，而是由控制面签发、绑定客户端 IP 且只能使用一次。
 */
export async function getCaptchaChallengeApi() {
  return requestClient.get<AuthApi.CaptchaChallenge>('/auth/captcha');
}

export function heartbeatSessionApi() {
  return requestClient.post('/auth/session/heartbeat');
}

/** 获取登录页用户名和验证码开关；密码预填默认关闭。 */
export async function getLoginConfigApi() {
  return requestClient.get<AuthApi.LoginConfig>('/auth/config');
}

/**
 * 刷新accessToken
 */
export async function refreshTokenApi() {
  const token = useAccessStore().accessToken;
  return baseRequestClient.post<AuthApi.RefreshTokenResult>(
    '/auth/refresh',
    undefined,
    {
      withCredentials: true,
      headers: token ? { Authorization: `Bearer ${token}` } : {},
    },
  );
}

/**
 * 退出登录
 */
export async function logoutApi() {
  return requestClient.post('/auth/logout', undefined, {
    withCredentials: true,
  });
}

/**
 * 获取用户权限码
 */
export async function getAccessCodesApi() {
  return requestClient.get<string[]>('/auth/codes');
}
