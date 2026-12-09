interface LoginRedirectOptions {
  /** 没有可用回跳地址时的落点 */
  fallback: string;
  /** 登录页路径：回跳目标就是登录页时按 fallback 处理 */
  loginPath: string;
}

/**
 * 解析登录回跳地址。
 *
 * 历史实现先把 `redirect` 做 encodeURIComponent 再交给 vue-router，路由序列化
 * 时又会转义一次，URL 上于是出现 `%252F` 这类双重编码；读取端只解一层，登录后
 * 就落在默认首页而不是原目标页。这里统一成「写入原文、读取容错解码」：最多解三层，
 * 只接受站内绝对路径，顺带挡住开放重定向。
 */
export function resolveLoginRedirect(
  raw: unknown,
  options: LoginRedirectOptions,
): string {
  const fallback =
    typeof options.fallback === 'string' && options.fallback.startsWith('/')
      ? options.fallback
      : '/';

  if (typeof raw !== 'string') {
    return fallback;
  }

  let value = raw.trim();
  if (!value) {
    return fallback;
  }

  // 兼容历史上被重复编码的链接（%252F → %2F → /）。
  for (let index = 0; index < 3; index += 1) {
    if (!/%[0-9a-f]{2}/i.test(value)) {
      break;
    }
    let decoded: string;
    try {
      decoded = decodeURIComponent(value);
    } catch {
      break;
    }
    if (decoded === value) {
      break;
    }
    value = decoded;
  }

  // 只接受站内绝对路径：`/path`，排除 `//host` 与 scheme。
  if (!value.startsWith('/') || value.startsWith('//')) {
    return fallback;
  }

  const pathOnly = value.split('?')[0]?.split('#')[0] ?? '';
  if (pathOnly === options.loginPath) {
    return fallback;
  }

  return value;
}