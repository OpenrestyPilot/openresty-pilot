/** 本机 Nginx 实例扫描与接管 API */
import { requestClient } from '#/api/request';

export interface NginxInstanceItem {
  pid: number;
  name: string;
  binary: string;
  conf: string;
  container?: string;
  ours: boolean;
  listenPorts: number[];
  serverCount: number;
  upstreamCount: number;
  unsupportedCount: number;
  files: number;
  configBytes: number;
  loadError?: string;
  takenOver: boolean;
  nodeId?: number;
}

export interface NginxTakeoverItem {
  pid: number;
  name: string;
  listeners: number;
  upstreams: number;
  nodeId?: number;
  skipped?: string[];
}

export interface NginxTakeoverResult {
  items: NginxTakeoverItem[];
  totals: {
    listeners: number;
    upstreams: number;
    nodes: number;
    centerId: number;
    centerName: string;
  };
}

/** 扫描本机全部 nginx master 进程（含容器内实例）。 */
export function listNginxInstancesApi(): Promise<{
  items: NginxInstanceItem[];
  scannedAt: string;
}> {
  return requestClient.get('/orp/nginx-instances');
}

/** 把勾选实例的配置导入为平台资源，并登记为节点。 */
export function takeoverNginxInstancesApi(data: {
  pids: number[];
  centerId: number;
}): Promise<NginxTakeoverResult> {
  return requestClient.post('/orp/nginx-instances/takeover', data);
}