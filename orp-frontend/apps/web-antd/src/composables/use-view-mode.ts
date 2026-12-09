import { computed, ref } from 'vue';

/** 平台级视图：标准视图只做常规操作，专家视图额外开放 nginx 指令层能力 */
export type OrpViewMode = 'expert' | 'standard';

const STORAGE_KEY = 'orp-view-mode';

function initialMode(): OrpViewMode {
  try {
    const saved = localStorage.getItem(STORAGE_KEY);
    if (saved === 'expert' || saved === 'standard') return saved;
  } catch {
    // 存储不可用时退回标准视图
  }
  return 'standard';
}

const viewMode = ref<OrpViewMode>(initialMode());

/** 全局视图切换：整个平台一个开关，不是每个站点各切一次 */
export function useViewMode() {
  function setViewMode(mode: OrpViewMode) {
    viewMode.value = mode;
    try {
      localStorage.setItem(STORAGE_KEY, mode);
    } catch {
      // 忽略存储失败，仅本次会话生效
    }
  }

  return {
    isExpert: computed(() => viewMode.value === 'expert'),
    setViewMode,
    viewMode,
  };
}
