import type { RouteRecordRaw } from 'vue-router';

const routes: RouteRecordRaw[] = [
  {
    children: [
      {
        meta: {
          icon: 'lucide:layout-dashboard',
          activeIcon: 'ph:squares-four-fill',
          order: 0,
          title: '控制面大盘',
        },
        name: 'Dashboard',
        path: '/dashboard',
        component: () => import('#/views/dashboard/index.vue'),
      },
      {
        meta: {
          icon: 'lucide:monitor-dot',
          activeIcon: 'ph:monitor-fill',
          order: 1,
          title: '大屏展示',
        },
        name: 'Screens',
        path: '/screens',
        component: () => import('#/views/screens/index.vue'),
      },
    ],
    meta: {
      icon: 'lucide:gauge',
      activeIcon: 'ph:gauge-fill',
      order: 0,
      title: '概览',
    },
    name: 'Overview',
    path: '/overview',
    redirect: '/dashboard',
  },
];

export default routes;