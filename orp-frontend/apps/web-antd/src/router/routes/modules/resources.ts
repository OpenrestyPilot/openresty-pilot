import type { RouteRecordRaw } from 'vue-router';

const routes: RouteRecordRaw[] = [
  {
    children: [
      {
        meta: {
          icon: 'lucide:layers',
          activeIcon: 'ph:stack-fill',
          order: 0,
          title: '上游服务器组',
        },
        name: 'UpstreamGroup',
        path: '/upstream',
        component: () => import('#/views/upstream/index.vue'),
      },
      {
        meta: {
          icon: 'lucide:shield-check',
          activeIcon: 'ph:certificate-fill',
          order: 1,
          title: 'TLS 证书',
        },
        name: 'TlsCertificate',
        path: '/tls',
        component: () => import('#/views/tls/index.vue'),
      },
      {
        meta: {
          icon: 'lucide:list-tree',
          activeIcon: 'ph:tree-view-fill',
          order: 2,
          title: 'IP 组管理',
        },
        name: 'IpGroup',
        path: '/ip-group',
        component: () => import('#/views/ip-group/index.vue'),
      },
      {
        meta: {
          icon: 'lucide:radar',
          activeIcon: 'ph:compass-fill',
          order: 3,
          title: 'DNS 解析器',
        },
        name: 'DnsResolver',
        path: '/dns',
        component: () => import('#/views/dns/index.vue'),
      },
    ],
    meta: {
      icon: 'lucide:boxes',
      activeIcon: 'ph:cube-fill',
      order: 3,
      title: '共享资源',
    },
    name: 'Resources',
    path: '/resources-group',
    redirect: '/upstream',
  },
];

export default routes;