/** 限流档位（可被站点与路径复用的限流预设） */
import type { PageParams, PageResult } from './types';

import { requestClient } from '#/api/request';

export interface RateProfile {
  /** 允许的突发请求数 */
  burst?: number;
  id: number;
  name: string;
  /** 超出后直接拒绝而不排队 */
  nodelay?: boolean;
  /** 每秒放行的请求数 */
  ratePerSecond?: number;
}

export type RateProfilePayload = Omit<RateProfile, 'id'>;

export function listRateProfilesApi(
  params: PageParams & { keyword?: string },
): Promise<PageResult<RateProfile>> {
  return requestClient.get('/orp/rate-profiles', { params });
}

export function createRateProfileApi(
  data: RateProfilePayload,
): Promise<RateProfile> {
  return requestClient.post('/orp/rate-profiles', data);
}

export function updateRateProfileApi(
  id: number,
  data: RateProfilePayload,
): Promise<RateProfile> {
  return requestClient.put(`/orp/rate-profiles/${id}`, data);
}

export function deleteRateProfileApi(id: number): Promise<null> {
  return requestClient.delete(`/orp/rate-profiles/${id}`);
}
