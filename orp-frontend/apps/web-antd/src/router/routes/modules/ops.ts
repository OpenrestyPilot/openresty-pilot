import type { RouteRecordRaw } from 'vue-router';

const routes: RouteRecordRaw[] = [
  {
    children: [
      {
        meta: {
          icon: 'lucide:terminal',
          activeIcon: 'ph:terminal-window-fill',
          order: 0,
          title: '实时日志',
        },
        name: 'RealtimeLog',
        path: '/log',
        component: () => import('#/views/log/index.vue'),
      },
      {
        meta: {
          icon: 'lucide:bell-ring',
          activeIcon: 'ph:bell-ringing-fill',
          order: 1,
          title: '告警通知',
        },
        name: 'AlertNotifications',
        path: '/alerts',
        component: () => import('#/views/alerts/index.vue'),
      },
      {
        meta: {
          icon: 'lucide:plug-zap',
          activeIcon: 'ph:plug-fill',
          order: 2,
          title: '接管 Nginx',
        },
        name: 'NginxTakeover',
        path: '/nginx-takeover',
        component: () => import('#/views/nginx-takeover/index.vue'),
      },
      {
        meta: {
          icon: 'lucide:book-open-text',
          activeIcon: 'ph:book-open-text-fill',
          order: 3,
          title: '接口文档',
        },
        name: 'ApiDocs',
        path: '/api-docs',
        component: () => import('#/views/api-docs/index.vue'),
      },
    ],
    meta: {
      icon: 'lucide:wrench',
      activeIcon: 'ph:wrench-fill',
      order: 5,
      title: '运维',
    },
    name: 'Ops',
    path: '/ops-group',
    redirect: '/log',
  },
];

export default routes;