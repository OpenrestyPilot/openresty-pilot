import type { RouteRecordRaw } from 'vue-router';

const routes: RouteRecordRaw[] = [
  {
    children: [
      {
        meta: {
          icon: 'lucide:sliders-horizontal',
          activeIcon: 'ph:sliders-fill',
          order: 0,
          title: '系统配置',
        },
        name: 'SystemSetting',
        path: '/system-setting',
        component: () => import('#/views/setting/index.vue'),
      },
      {
        meta: {
          icon: 'lucide:users',
          activeIcon: 'ph:users-fill',
          order: 1,
          title: '用户管理',
        },
        name: 'SystemUser',
        path: '/system/users',
        component: () => import('#/views/system/user/index.vue'),
      },
      {
        meta: {
          icon: 'lucide:shield',
          activeIcon: 'ph:shield-fill',
          order: 2,
          title: '角色管理',
        },
        name: 'SystemRole',
        path: '/system/roles',
        component: () => import('#/views/system/role/index.vue'),
      },
      {
        meta: {
          icon: 'lucide:key-round',
          activeIcon: 'ph:key-fill',
          order: 3,
          title: '权限定义',
        },
        name: 'SystemPerm',
        path: '/system/perms',
        component: () => import('#/views/system/perm/index.vue'),
      },
      {
        meta: {
          icon: 'lucide:key-square',
          activeIcon: 'ph:key-fill',
          order: 4,
          title: 'API 调用方与密钥',
        },
        name: 'SystemConsumers',
        path: '/system/api-consumers',
        component: () => import('#/views/api-consumers/index.vue'),
      },
    ],
    meta: {
      icon: 'lucide:settings',
      activeIcon: 'ph:gear-fill',
      order: 6,
      title: '设置',
    },
    name: 'Settings',
    path: '/settings-group',
    redirect: '/system-setting',
  },
];

export default routes;