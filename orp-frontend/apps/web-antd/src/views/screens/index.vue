<script setup lang="ts">
import { computed, onMounted, ref } from 'vue';

import { Page } from '@vben/common-ui';

import { Alert, Button, Select, Tag } from 'ant-design-vue';

interface AdminArea {
  code: string;
  name: string;
  level: number;
  children: AdminArea[];
}

interface ScreenCard {
  name: string;
  code: string;
  level: number;
  description: string;
  mode: '2d' | '3d';
  key: string;
  scene?: string;
}

const screenBase = import.meta.env.VITE_ORP_SCREEN_URL || '/screen/';
const adminIndex = ref<AdminArea | null>(null);
const provinceCode = ref('');
const cityCode = ref('');
const districtCode = ref('');
const areaLoading = ref(true);
const areaError = ref(false);

const AREA_ERROR_TEXT = '行政区列表加载失败，仍可打开全国大屏';

async function loadAreaIndex() {
  areaLoading.value = true;
  areaError.value = false;
  try {
    const response = await fetch('/maps/admin-index.json');
    if (!response.ok) throw new Error(`HTTP ${response.status}`);
    adminIndex.value = await response.json();
  } catch (error) {
    areaError.value = true;
    console.error('[screens] 行政区列表加载失败', error);
  } finally {
    areaLoading.value = false;
  }
}

onMounted(loadAreaIndex);

const provinces = computed(() => adminIndex.value?.children ?? []);
const provinceOptions = computed(() => [
  { label: '全国', value: '' },
  ...provinces.value.map((area) => ({ label: `${area.name}（${area.code}）`, value: area.code })),
]);
const selectedProvince = computed(() => provinces.value.find((area) => area.code === provinceCode.value));
const isMunicipality = computed(() => ['110000', '120000', '310000', '500000'].includes(provinceCode.value));
const cities = computed(() => provinces.value.find((area) => area.code === provinceCode.value)?.children ?? []);
const cityOptions = computed(() => [
  { label: selectedProvince.value ? `全${isMunicipality.value ? '市' : '省'}范围` : '请先选择省级行政区', value: '' },
  ...cities.value.map((area) => ({ label: `${area.name}（${area.code}）`, value: area.code })),
]);
const districts = computed(() => cities.value.find((area) => area.code === cityCode.value)?.children ?? []);
const districtOptions = computed(() => [
  { label: cityCode.value ? '全市范围' : '请先选择市级行政区', value: '' },
  ...districts.value.map((area) => ({ label: `${area.name}（${area.code}）`, value: area.code })),
]);
const selectedArea = computed(() => {
  if (districtCode.value) return districts.value.find((area) => area.code === districtCode.value);
  if (cityCode.value) return cities.value.find((area) => area.code === cityCode.value);
  if (provinceCode.value) return provinces.value.find((area) => area.code === provinceCode.value);
  return adminIndex.value;
});
const selectedPath = computed(() => [
  adminIndex.value?.name,
  provinces.value.find((area) => area.code === provinceCode.value)?.name,
  cities.value.find((area) => area.code === cityCode.value)?.name,
  districts.value.find((area) => area.code === districtCode.value)?.name,
].filter(Boolean).join(' / '));
const hasAreaSelection = computed(() => Boolean(provinceCode.value || cityCode.value || districtCode.value));
const areaLevel = computed(() => {
  if (districtCode.value) return '区县级';
  if (cityCode.value) return selectedArea.value?.level === 3 ? '区县级' : '市级';
  if (provinceCode.value) return '省级';
  return '全国';
});
const areaCount = computed(() => {
  if (districtCode.value) return 1;
  if (cityCode.value) return districts.value.length;
  if (provinceCode.value) return cities.value.length;
  return provinces.value.length;
});
const lowerAreaLabel = computed(() => isMunicipality.value ? '区县' : '市级行政区');
const areaCountLabel = computed(() => {
  if (districtCode.value) return '所选区县';
  if (cityCode.value) return '个下级区县';
  if (provinceCode.value) return isMunicipality.value ? '个区县' : '个下级市区';
  return '个省级区域';
});

// China has 23 provinces; municipalities, autonomous regions, and SARs remain
// available through the administrative selectors above.
const provinceCodes = new Set([
  '130000', '140000', '210000', '220000', '230000', '320000', '330000',
  '340000', '350000', '360000', '370000', '410000', '420000', '430000',
  '440000', '460000', '510000', '520000', '530000', '610000', '620000',
  '630000', '710000',
]);
const chinaProvinces = computed(() => provinces.value.filter((area) => provinceCodes.has(area.code)));

const modeTitle = computed(() => hasAreaSelection.value ? `${selectedArea.value?.name ?? ''}大屏` : '省级地图大屏');
const modeDescription = computed(() => hasAreaSelection.value
  ? '所选区域支持 2D 与 3D 地图，在新标签页打开'
  : `展示 ${chinaProvinces.value.length} 个省份的 2D、3D 地图，可通过上方筛选器切换到市、区县`);

const cards = computed<ScreenCard[]>(() => {
  const area = selectedArea.value;
  const entries = hasAreaSelection.value && area
    ? [{ name: area.name, code: area.code, level: area.level, description: `${selectedPath.value || area.name} · ${areaLevel.value}` }]
    : [
        { name: '世界地图', code: 'world', level: 0, description: '全球实时流量态势' },
        ...chinaProvinces.value.map((province) => ({
          name: province.name,
          code: province.code,
          level: province.level,
          description: `${province.name} · 省级地图与下钻浏览`,
        })),
      ];
  const mapCards: ScreenCard[] = entries.flatMap((entry) => (['2d', '3d'] as const).map((mode) => ({
    ...entry,
    mode,
    key: `${entry.code}-${mode}`,
  })));
  if (!hasAreaSelection.value) {
    mapCards.splice(2, 0, {
      name: '点阵地球', code: 'world', level: 0,
      description: '点阵地球 · 拖动旋转与 GeoIP 实时流线',
      mode: '3d' as const, scene: 'globe', key: 'world-globe',
    });
    mapCards.splice(3, 0, {
      name: '全球流量态势', code: 'world', level: 0,
      description: '全球点阵 · GeoIP 弧线与流动粒子',
      mode: '2d' as const, scene: 'globe-light', key: 'world-globe-light',
    });
  }
  return mapCards;
});

function modeLabel(card: ScreenCard): string {
  if (card.scene === 'globe') return '3D 点阵地球';
  if (card.scene === 'globe-light') return '2D 全球点阵';
  return card.mode === '2d' ? '2D 平面地图' : '3D 立体地图';
}

/** 预览区只说明模式与版面比例，不模拟地图。 */
function captionOf(card: ScreenCard): string {
  return `${modeLabel(card)} · 16:9`;
}

function openScreen(mode: '2d' | '3d', areaCode = selectedArea.value?.code || '100000', scene?: string) {
  const url = new URL(screenBase, window.location.origin);
  url.searchParams.set('map', areaCode);
  url.searchParams.set('mode', mode);
  if (scene) url.searchParams.set('scene', scene);
  try {
    const savedTheme = localStorage.getItem('orp-screen-theme');
    if (savedTheme === 'light' || savedTheme === 'dark') url.searchParams.set('theme', savedTheme);
  } catch { /* 大屏仍可通过页面内的主题按钮切换 */ }
  window.open(url.toString(), '_blank', 'noopener,noreferrer');
}

function onProvinceChange() {
  cityCode.value = '';
  districtCode.value = '';
}

function onCityChange() {
  districtCode.value = '';
}
</script>

<template>
  <Page description="按行政区域打开实时流量地图" title="大屏展示">
    <template #extra>
      <span class="text-xs text-muted-foreground">{{ chinaProvinces.length }} 个省 · 每省 2D / 3D</span>
    </template>

    <div class="flex flex-col gap-6">
      <section aria-label="选择行政区域" class="rounded-lg border border-border bg-card p-6">
        <div class="flex flex-wrap items-end justify-between gap-4">
          <div class="flex flex-col gap-2">
            <h2 class="text-base font-medium text-foreground">选择展示范围</h2>
            <p class="text-xs text-muted-foreground">支持省级、市级与区县级边界，可在大屏中继续下钻</p>
          </div>
          <div class="flex items-baseline gap-2">
            <strong class="orp-mono text-2xl font-medium text-foreground">{{ areaCount }}</strong>
            <span class="text-xs text-muted-foreground">{{ areaCountLabel }}</span>
          </div>
        </div>

        <div class="mt-4 grid grid-cols-1 gap-4 md:grid-cols-3">
          <label class="flex flex-col gap-2">
            <span class="text-xs text-muted-foreground">省级行政区</span>
            <Select
              v-model:value="provinceCode"
              :loading="areaLoading"
              :options="provinceOptions"
              class="w-full"
              option-filter-prop="label"
              placeholder="按省筛选"
              show-search
              @change="onProvinceChange"
            />
          </label>
          <label class="flex flex-col gap-2">
            <span class="text-xs text-muted-foreground">{{ lowerAreaLabel }}</span>
            <Select
              v-model:value="cityCode"
              :disabled="!provinceCode || !cities.length"
              :loading="areaLoading"
              :options="cityOptions"
              class="w-full"
              option-filter-prop="label"
              placeholder="按市筛选"
              show-search
              @change="onCityChange"
            />
          </label>
          <label class="flex flex-col gap-2">
            <span class="text-xs text-muted-foreground">区县</span>
            <Select
              v-model:value="districtCode"
              :disabled="!cityCode"
              :loading="areaLoading"
              :options="districtOptions"
              class="w-full"
              option-filter-prop="label"
              placeholder="按区县筛选"
              show-search
            />
          </label>
        </div>

        <div class="mt-4 flex flex-wrap items-center gap-2">
          <span class="orp-mono text-xs text-muted-foreground">{{ selectedPath || '中国' }}</span>
          <Tag>{{ areaLevel }}</Tag>
        </div>

        <Alert v-if="areaError" class="mt-4" show-icon type="error">
          <template #message>{{ AREA_ERROR_TEXT }}</template>
          <template #action>
            <Button size="small" @click="loadAreaIndex">重试</Button>
          </template>
        </Alert>
      </section>

      <section aria-label="选择地图模式" class="rounded-lg border border-border bg-card p-6">
        <div class="flex flex-col gap-2">
          <h2 class="text-base font-medium text-foreground">{{ modeTitle }}</h2>
          <p class="text-xs text-muted-foreground">{{ modeDescription }}</p>
        </div>

        <div class="mt-4 grid grid-cols-1 gap-4 md:grid-cols-2 xl:grid-cols-3">
          <article
            v-for="card in cards"
            :key="card.key"
            class="flex flex-col overflow-hidden rounded-lg border border-border bg-card"
          >
            <div
              class="flex h-11 items-center justify-between border-b border-border bg-muted/60 px-4"
            >
              <span class="text-xs text-muted-foreground">{{ card.name }}</span>
              <span class="orp-mono text-xs text-muted-foreground">{{ captionOf(card) }}</span>
            </div>
            <div class="flex flex-1 flex-col justify-between gap-4 p-4">
              <div class="flex flex-col gap-1">
                <p class="text-xs text-muted-foreground">{{ card.description }}</p>
              </div>
              <Button size="small" type="primary" @click="openScreen(card.mode, card.code, card.scene)">
                在新标签页打开
              </Button>
            </div>
          </article>
        </div>
      </section>

      <p class="text-xs text-muted-foreground">地图展示中国行政区划边界；实时来源点与流线依赖已配置的 GeoIP 数据</p>
    </div>
  </Page>
</template>