import type { RouteRecordRaw } from 'vue-router';

const routes: RouteRecordRaw[] = [
  {
    children: [
      {
        meta: {
          icon: 'lucide:file-check-2',
          activeIcon: 'ph:check-square-fill',
          order: 0,
          title: '配置候选与校验',
        },
        name: 'ConfigCandidates',
        path: '/config-candidates',
        component: () => import('#/views/config-candidates/index.vue'),
      },
      {
        meta: {
          icon: 'lucide:git-compare-arrows',
          activeIcon: 'ph:arrows-left-right-fill',
          order: 1,
          title: '配置比对与下发',
        },
        name: 'ConfigPublish',
        path: '/config-publish',
        component: () => import('#/views/config-publish/index.vue'),
      },
      {
        meta: {
          icon: 'lucide:scroll-text',
          activeIcon: 'ph:scroll-fill',
          order: 2,
          title: '审计日志',
        },
        name: 'AuditLog',
        path: '/audit',
        component: () => import('#/views/audit/index.vue'),
      },
    ],
    meta: {
      icon: 'lucide:refresh-cw',
      activeIcon: 'ph:arrows-clockwise-fill',
      order: 4,
      title: '变更与发布',
    },
    name: 'Changes',
    path: '/changes-group',
    redirect: '/config-candidates',
  },
];

export default routes;