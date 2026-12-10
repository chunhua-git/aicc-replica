<script setup lang="ts">
import { reactive, ref } from 'vue'
import { useRouter, useRoute } from 'vue-router'
import { message } from 'ant-design-vue'
import { useAuthStore } from '../stores/auth'

const router = useRouter()
const route = useRoute()
const auth = useAuthStore()

const form = reactive({ phone: '', password: '' })
const loading = ref(false)

async function onLogin() {
  if (!/^1\d{10}$/.test(form.phone)) {
    message.warning('请输入正确的 11 位手机号')
    return
  }
  if (!form.password) {
    message.warning('请输入密码')
    return
  }
  loading.value = true
  try {
    await auth.login(form.phone, form.password)
    message.success('登录成功')
    const redirect = typeof route.query.redirect === 'string' ? route.query.redirect : '/workbench/auto-outbound'
    await router.push(redirect)
  } catch (err) {
    // 显示后端返回的 message；后端未就绪时显示连接提示
    message.error(err instanceof Error ? err.message : '登录失败')
  } finally {
    loading.value = false
  }
}
</script>

<template>
  <div style="min-height: 100vh; display: flex; align-items: center; justify-content: center; background: #f0f2f5">
    <a-card title="AICC 外呼平台" style="width: 380px">
      <template #extra><span style="color: #888">AI 语音呼叫中心</span></template>
      <a-form layout="vertical" @submit.prevent="onLogin">
        <a-form-item label="手机号">
          <a-input v-model:value="form.phone" placeholder="请输入手机号" maxlength="11" autocomplete="username" />
        </a-form-item>
        <a-form-item label="密码">
          <a-input-password v-model:value="form.password" placeholder="请输入密码" autocomplete="current-password" @press-enter="onLogin" />
        </a-form-item>
        <a-button type="primary" block :loading="loading" @click="onLogin">登 录</a-button>
      </a-form>
    </a-card>
  </div>
</template>
