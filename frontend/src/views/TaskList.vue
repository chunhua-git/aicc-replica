<script setup lang="ts">
import { onMounted, reactive, ref } from 'vue'
import { useRouter } from 'vue-router'
import { message } from 'ant-design-vue'
import { agentsApi, tasksApi } from '../api'
import type { Agent, Task } from '../api/types'

const router = useRouter()

const tasks = ref<Task[]>([])
const loading = ref(false)
const loadError = ref('')
const total = ref(0)
const keyword = ref('')
const page = ref(1)
const pageSize = ref(20)

const createVisible = ref(false)
const createLoading = ref(false)
const createForm = reactive({ name: '', agent_id: '', max_concurrency: 5 })
const agents = ref<Agent[]>([])
const actionLoading = ref('')

function statusTag(status: string): { color: string; text: string } {
  switch (status) {
    case 'running':
      return { color: 'green', text: '进行中' }
    case 'paused':
      return { color: 'orange', text: '已暂停' }
    case 'stopped':
      return { color: 'default', text: '已停止' }
    default:
      return { color: 'default', text: status || '未知' }
  }
}

async function loadTasks() {
  loading.value = true
  loadError.value = ''
  try {
    const res = await tasksApi.list({ page: page.value, page_size: pageSize.value, keyword: keyword.value || undefined })
    tasks.value = res.items
    total.value = res.total
  } catch (err) {
    loadError.value = err instanceof Error ? err.message : '加载任务列表失败'
    tasks.value = []
  } finally {
    loading.value = false
  }
}

async function openCreate() {
  createVisible.value = true
  try {
    const res = await agentsApi.list({ page: 1, page_size: 100 })
    agents.value = res.items
  } catch (err) {
    message.error(err instanceof Error ? err.message : '加载智能体列表失败')
  }
}

async function onCreate() {
  if (!createForm.name.trim()) {
    message.warning('请填写任务名称')
    return
  }
  if (!createForm.agent_id) {
    message.warning('请选择智能体')
    return
  }
  createLoading.value = true
  try {
    const task = await tasksApi.create({
      name: createForm.name.trim(),
      agent_id: createForm.agent_id,
      max_concurrency: createForm.max_concurrency,
    })
    message.success('任务创建成功')
    createVisible.value = false
    createForm.name = ''
    createForm.agent_id = ''
    createForm.max_concurrency = 5
    await loadTasks()
    await router.push(`/workbench/auto-outbound/${task.id}`)
  } catch (err) {
    message.error(err instanceof Error ? err.message : '创建任务失败')
  } finally {
    createLoading.value = false
  }
}

async function onAction(task: Task, action: 'start' | 'stop' | 'activate') {
  actionLoading.value = `${action}:${task.id}`
  try {
    if (action === 'start') await tasksApi.start(task.id)
    if (action === 'stop') await tasksApi.stop(task.id)
    if (action === 'activate') await tasksApi.activate(task.id)
    message.success('操作成功')
    await loadTasks()
  } catch (err) {
    message.error(err instanceof Error ? err.message : '操作失败')
  } finally {
    actionLoading.value = ''
  }
}

function goDetail(task: Task) {
  void router.push(`/workbench/auto-outbound/${task.id}`)
}

onMounted(loadTasks)
</script>

<template>
  <div class="page-card">
    <div class="page-toolbar">
      <h2 style="margin: 0">AI呼叫2.0</h2>
      <div style="display: flex; gap: 8px">
        <a-input-search v-model:value="keyword" placeholder="按任务名称搜索" style="width: 220px" @search="() => { page = 1; loadTasks() }" />
        <a-button type="primary" @click="openCreate">新建任务</a-button>
      </div>
    </div>

    <a-alert v-if="loadError" type="error" :message="loadError" show-icon style="margin-bottom: 16px" />
    <a-empty v-else-if="!loading && tasks.length === 0" description="暂无任务，点击右上角新建任务" />

    <a-table
      v-if="tasks.length > 0"
      :data-source="tasks"
      :loading="loading"
      row-key="id"
      :pagination="{ current: page, pageSize, total, showSizeChanger: true, onChange: (p: number, ps: number) => { page = p; pageSize = ps; loadTasks() } }"
    >
      <a-table-column title="任务名称" data-index="name">
        <template #default="{ record }: { record: Task }">
          <a-button type="link" style="padding: 0" @click="goDetail(record)">{{ record.name }}</a-button>
        </template>
      </a-table-column>
      <a-table-column title="智能体" data-index="agent_name" />
      <a-table-column title="状态">
        <template #default="{ record }: { record: Task }">
          <a-tag :color="statusTag(record.status).color">{{ statusTag(record.status).text }}</a-tag>
          <a-tag v-if="record.active" color="blue">已激活</a-tag>
          <a-tag v-else color="default">休眠</a-tag>
        </template>
      </a-table-column>
      <a-table-column title="总数 / 已拨 / 接通">
        <template #default="{ record }: { record: Task }">
          {{ record.total ?? '-' }} / {{ record.called ?? '-' }} / {{ record.answered ?? '-' }}
        </template>
      </a-table-column>
      <a-table-column title="并发" data-index="max_concurrency" />
      <a-table-column title="创建时间" data-index="created_at" />
      <a-table-column title="操作">
        <template #default="{ record }: { record: Task }">
          <a-space>
            <a-button size="small" :loading="actionLoading === `start:${record.id}`" @click="onAction(record, 'start')">启动</a-button>
            <a-button size="small" :loading="actionLoading === `stop:${record.id}`" @click="onAction(record, 'stop')">停止</a-button>
            <a-button size="small" :loading="actionLoading === `activate:${record.id}`" @click="onAction(record, 'activate')">激活</a-button>
          </a-space>
        </template>
      </a-table-column>
    </a-table>

    <a-modal v-model:open="createVisible" title="新建任务" :confirm-loading="createLoading" @ok="onCreate">
      <a-form layout="vertical">
        <a-form-item label="任务名称" required>
          <a-input v-model:value="createForm.name" placeholder="请输入任务名称" />
        </a-form-item>
        <a-form-item label="智能体" required>
          <a-select v-model:value="createForm.agent_id" placeholder="请选择智能体">
            <a-select-option v-for="a in agents" :key="a.id" :value="a.id">{{ a.name }}</a-select-option>
          </a-select>
        </a-form-item>
        <a-form-item label="并发数">
          <a-input-number v-model:value="createForm.max_concurrency" :min="1" :max="100" style="width: 100%" />
        </a-form-item>
      </a-form>
    </a-modal>
  </div>
</template>
