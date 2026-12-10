<script setup lang="ts">
import { computed, onMounted, ref } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { PhoneOutlined, RobotOutlined, LogoutOutlined } from '@ant-design/icons-vue'
import { useAuthStore } from '../stores/auth'
import { authApi } from '../api'

const route = useRoute()
const router = useRouter()
const auth = useAuthStore()

const tenantName = ref('AICC 外呼平台')
const selectedKeys = computed(() => {
  if (route.path.startsWith('/agents')) return ['agents']
  return ['auto-outbound']
})

onMounted(async () => {
  // 租户名取自账户接口；失败时用默认品牌名，不阻塞页面
  try {
    const data = await authApi.accountData()
    if (data.tenant_name) tenantName.value = data.tenant_name
  } catch {
    /* ignore */
  }
})

function onLogout() {
  auth.logout()
  void router.push('/login')
}
</script>

<template>
  <a-layout style="min-height: 100vh">
    <a-layout-sider theme="light" width="220" style="border-right: 1px solid #f0f0f0">
      <div style="height: 64px; display: flex; align-items: center; padding: 0 20px; font-size: 18px; font-weight: 600">
        {{ tenantName }}
      </div>
      <a-menu v-model:selectedKeys="selectedKeys" mode="inline">
        <a-sub-menu key="workbench" title="工作台">
          <template #icon><PhoneOutlined /></template>
          <a-menu-item key="auto-outbound">
            <router-link to="/workbench/auto-outbound">AI呼叫2.0</router-link>
          </a-menu-item>
        </a-sub-menu>
        <a-menu-item key="agents">
          <template #icon><RobotOutlined /></template>
          <router-link to="/agents">智能体</router-link>
        </a-menu-item>
      </a-menu>
    </a-layout-sider>
    <a-layout>
      <a-layout-header style="background: #fff; display: flex; justify-content: flex-end; align-items: center; gap: 16px; padding: 0 24px; border-bottom: 1px solid #f0f0f0">
        <span>{{ tenantName }}</span>
        <span>{{ auth.displayName }}</span>
        <a-button type="link" @click="onLogout"><LogoutOutlined />退出</a-button>
      </a-layout-header>
      <a-layout-content style="padding: 24px">
        <router-view />
      </a-layout-content>
    </a-layout>
  </a-layout>
</template>
