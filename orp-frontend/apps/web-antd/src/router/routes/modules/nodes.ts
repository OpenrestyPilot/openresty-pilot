import type { RouteRecordRaw } from 'vue-router';

const routes: RouteRecordRaw[] = [
  {
    children: [
      {
        meta: {
          icon: 'lucide:server',
          activeIcon: 'ph:hard-drives-fill',
          order: 0,
          title: '节点实例',
        },
        name: 'NodeInstance',
        path: '/nodes',
        component: () => import('#/views/node/index.vue'),
      },
      {
        meta: {
          icon: 'lucide:building-2',
          activeIcon: 'ph:buildings-fill',
          order: 1,
          title: '中心管理',
        },
        name: 'Center',
        path: '/centers',
        component: () => import('#/views/center/index.vue'),
      },
    ],
    meta: {
      icon: 'lucide:server-cog',
      activeIcon: 'ph:hard-drives-fill',
      order: 2,
      title: '节点',
    },
    name: 'Nodes',
    path: '/nodes-group',
    redirect: '/nodes',
  },
];

export default routes;