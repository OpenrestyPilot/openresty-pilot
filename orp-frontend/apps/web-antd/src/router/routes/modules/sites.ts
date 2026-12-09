import type { RouteRecordRaw } from 'vue-router';

const routes: RouteRecordRaw[] = [
  {
    children: [
      {
        meta: {
          icon: 'lucide:globe',
          activeIcon: 'ph:globe-hemisphere-west-fill',
          order: 0,
          title: 'HTTP 站点',
        },
        name: 'HttpTraffic',
        path: '/http',
        component: () => import('#/views/http/index.vue'),
      },
      {
        meta: {
          icon: 'lucide:radio-tower',
          activeIcon: 'ph:broadcast-fill',
          order: 1,
          title: 'Stream 站点',
        },
        name: 'StreamTraffic',
        path: '/stream',
        component: () => import('#/views/stream/index.vue'),
      },
    ],
    meta: {
      icon: 'lucide:network',
      activeIcon: 'ph:tree-structure-fill',
      order: 1,
      title: '站点',
    },
    name: 'Sites',
    path: '/sites',
    redirect: '/http',
  },
  // 下钻页：站点详情（菜单隐藏，从站点列表进入）
  {
    meta: {
      hideInMenu: true,
      hideInTab: false,
      activeIcon: 'ph:tree-structure-fill',
      icon: 'lucide:network',
      title: '站点详情',
    },
    name: 'SiteDetail',
    path: '/site/:id',
    component: () => import('#/views/site/detail.vue'),
  },
];

export default routes;