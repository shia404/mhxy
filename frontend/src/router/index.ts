import { createRouter, createWebHashHistory, type RouteRecordRaw } from 'vue-router'
import PriceListPage from '../pages/PriceListPage.vue'
import SyncHistoryPage from '../pages/SyncHistoryPage.vue'
import SystemSettingsPage from '../pages/SystemSettingsPage.vue'

const DEFAULT_ROUTE = '/price-management/list'

const routes: RouteRecordRaw[] = [
  {
    path: '/',
    redirect: DEFAULT_ROUTE,
  },
  {
    path: '/price-management',
    redirect: DEFAULT_ROUTE,
  },
  {
    path: DEFAULT_ROUTE,
    name: 'price-list',
    component: PriceListPage,
    meta: { title: '物价列表' },
  },
  {
    path: '/price-management/sync-history',
    name: 'sync-history',
    component: SyncHistoryPage,
    meta: { title: '同步记录' },
  },
  {
    path: '/price-management/settings',
    name: 'system-settings',
    component: SystemSettingsPage,
    meta: { title: '系统设置' },
  },
  {
    path: '/:pathMatch(.*)*',
    redirect: DEFAULT_ROUTE,
  },
]

const router = createRouter({
  history: createWebHashHistory(),
  routes,
  scrollBehavior: () => ({ top: 0 }),
})

router.afterEach((to) => {
  const title = typeof to.meta.title === 'string' ? to.meta.title : ''
  document.title = title ? `${title} - 梦幻西游助手` : '梦幻西游助手'
})

export default router
