/** 安装信息：安装时选择的部署模式决定控制台展示哪些入口 */
import { requestClient } from '#/api/request';

export type DeploymentMode = 'cluster' | 'multi-center' | 'standalone';

export interface InstallationInfo {
  mode: DeploymentMode;
}

/** 读取当前实例的部署模式（由安装器写入，缺失时后端按集群版处理） */
export function getInstallationInfoApi(): Promise<InstallationInfo> {
  return requestClient.get('/installation');
}