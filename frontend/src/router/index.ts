import { createRouter, createWebHistory } from 'vue-router'
import type { RouteRecordRaw } from 'vue-router'
import { getToken } from '../api/http'

const routes: RouteRecordRaw[] = [
  { path: '/login', name: 'login', component: () => import('../views/Login.vue') },
  {
    path: '/',
    component: () => import('../views/MainLayout.vue'),
    meta: { requiresAuth: true },
    children: [
      { path: '', redirect: '/workbench/auto-outbound' },
      {
        path: 'workbench/auto-outbound',
        name: 'task-list',
        component: () => import('../views/TaskList.vue'),
      },
      {
        path: 'workbench/auto-outbound/:id',
        name: 'task-detail',
        component: () => import('../views/TaskDetail.vue'),
      },
      { path: 'agents', name: 'agent-list', component: () => import('../views/AgentList.vue') },
      {
        path: 'agents/:id',
        name: 'agent-edit',
        component: () => import('../views/AgentEdit.vue'),
      },
    ],
  },
  { path: '/:pathMatch(.*)*', redirect: '/workbench/auto-outbound' },
]

const router = createRouter({
  history: createWebHistory(),
  routes,
})

router.beforeEach((to) => {
  if (to.meta.requiresAuth && !getToken()) {
    return { name: 'login', query: { redirect: to.fullPath } }
  }
  if (to.name === 'login' && getToken()) {
    return { path: '/workbench/auto-outbound' }
  }
  return true
})

export default router
