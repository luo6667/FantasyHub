import { createRouter, createWebHistory } from 'vue-router'
import PageFrame from '../views/PageFrame.vue'
import { pages } from './pages'

const views = {
  bookmarks: () => import('../views/bookmarks/BookmarksView.vue'),
  knowledge: () => import('../views/knowledge/KnowledgeView.vue'),
  reports: () => import('../views/reports/ReportsView.vue'),
  prs: () => import('../views/prs/PrMonitorView.vue'),
  reviews: () => import('../views/reviews/ReviewsView.vue'),
}

export const router = createRouter({
  history: createWebHistory(import.meta.env.BASE_URL),
  routes: [
    { path: '/', redirect: { name: 'bookmarks' } },
    ...pages.map(({ name, path, title, description }) => {
      const component = name in views ? views[name as keyof typeof views] : undefined
      return {
        name, path,
        component: component ?? PageFrame,
        props: component ? false : { title, description },
        meta: { title },
      }
    }),
    {
      path: '/:pathMatch(.*)*',
      component: PageFrame,
      props: { title: '页面不存在', description: '请从顶部导航选择要打开的页面。' },
      meta: { title: '页面不存在' },
    },
  ],
  scrollBehavior(_to, _from, savedPosition) {
    return savedPosition ?? { top: 0 }
  },
})

router.afterEach((to) => {
  document.title = `${to.meta.title} · Fantasy Hub`
})
