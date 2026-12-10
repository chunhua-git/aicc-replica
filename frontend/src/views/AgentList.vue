<script setup lang="ts">
import { onMounted, reactive, ref } from 'vue'
import { useRouter } from 'vue-router'
import { message } from 'ant-design-vue'
import { agentsApi } from '../api'
import type { Agent, PublishStatus } from '../api/types'

const router = useRouter()

const agents = ref<Agent[]>([])
const loading = ref(false)
const loadError = ref('')
const total = ref(0)
const page = ref(1)
const pageSize = ref(20)
const keyword = ref('')
const filterCallType = ref<string>('')
const filterEnabled = ref<string>('')
const filterPublish = ref<string>('')

const createVisible = ref(false)
const createLoading = ref(false)
const createForm = reactive({ name: '', description: '', call_type: 'outbound' as 'inbound' | 'outbound', locale: 'zh-CN' })

function publishTag(status: PublishStatus): { color: string; text: string } {
  switch (status) {
    case 0:
      return { color: 'default', text: '未发布' }
    case 1:
      return { color: 'green', text: '已发布' }
    case 2:
      return { color: 'red', text: '发布失败' }
    case 3:
      return { color: 'orange', text: '已修改未发布' }
    default:
      return { color: 'default', text: String(status) }
  }
}

async function loadAgents() {
  loading.value = true
  loadError.value = ''
  try {
    const res = await agentsApi.list({
      page: page.value,
      page_size: pageSize.value,
      keyword: keyword.value || undefined,
      call_type: filterCallType.value || undefined,
      enabled: filterEnabled.value === '' ? undefined : filterEnabled.value === 'true',
      publish_status: filterPublish.value === '' ? undefined : Number(filterPublish.value),
    })
    agents.value = res.items
    total.value = res.total
  } catch (err) {
    loadError.value = err instanceof Error ? err.message : '加载智能体列表失败'
    agents.value = []
  } finally {
    loading.value = false
  }
}

async function onCreate() {
  if (!createForm.name.trim()) {
    message.warning('请填写智能体名称')
    return
  }
  createLoading.value = true
  try {
    const agent = await agentsApi.create({
      name: createForm.name.trim(),
      description: createForm.description.trim() || undefined,
      call_type: createForm.call_type,
      locale: createForm.locale,
    })
    message.success('智能体创建成功')
    createVisible.value = false
    createForm.name = ''
    createForm.description = ''
    await loadAgents()
    await router.push(`/agents/${agent.id}`)
  } catch (err) {
    message.error(err instanceof Error ? err.message : '创建智能体失败')
  } finally {
    createLoading.value = false
  }
}

function goEdit(agent: Agent) {
  void router.push(`/agents/${agent.id}`)
}

onMounted(loadAgents)
</script>

<template>
  <div class="page-card">
    <div class="page-toolbar">
      <h2 style="margin: 0">智能体</h2>
      <a-button type="primary" @click="createVisible = true">新建智能体</a-button>
    </div>

    <div style="display: flex; gap: 8px; margin-bottom: 16px; flex-wrap: wrap">
      <a-input-search v-model:value="keyword" placeholder="按名称搜索" style="width: 220px" @search="() => { page = 1; loadAgents() }" />
      <a-select v-model:value="filterCallType" placeholder="呼入 / 呼出" style="width: 140px" allow-clear @change="() => { page = 1; loadAgents() }">
        <a-select-option value="outbound">呼出</a-select-option>
        <a-select-option value="inbound">呼入</a-select-option>
      </a-select>
      <a-select v-model:value="filterEnabled" placeholder="启用状态" style="width: 140px" allow-clear @change="() => { page = 1; loadAgents() }">
        <a-select-option value="true">已启用</a-select-option>
        <a-select-option value="false">已停用</a-select-option>
      </a-select>
      <a-select v-model:value="filterPublish" placeholder="发布状态" style="width: 140px" allow-clear @change="() => { page = 1; loadAgents() }">
        <a-select-option value="0">未发布</a-select-option>
        <a-select-option value="1">已发布</a-select-option>
        <a-select-option value="2">发布失败</a-select-option>
        <a-select-option value="3">已修改未发布</a-select-option>
      </a-select>
    </div>

    <a-alert v-if="loadError" type="error" :message="loadError" show-icon style="margin-bottom: 16px" />
    <a-empty v-else-if="!loading && agents.length === 0" description="暂无智能体，点击右上角新建" />

    <a-table
      v-if="agents.length > 0"
      :data-source="agents"
      :loading="loading"
      row-key="id"
      :pagination="{ current: page, pageSize, total, showSizeChanger: true, onChange: (p: number, ps: number) => { page = p; pageSize = ps; loadAgents() } }"
    >
      <a-table-column title="名称" data-index="name">
        <template #default="{ record }: { record: Agent }">
          <a-button type="link" style="padding: 0" @click="goEdit(record)">{{ record.name }}</a-button>
        </template>
      </a-table-column>
      <a-table-column title="描述" data-index="description" />
      <a-table-column title="类型">
        <template #default="{ record }: { record: Agent }">
          {{ record.call_type === 'inbound' ? '呼入' : '呼出' }}
        </template>
      </a-table-column>
      <a-table-column title="启用状态">
        <template #default="{ record }: { record: Agent }">
          <a-tag :color="record.enabled ? 'green' : 'default'">{{ record.enabled ? '已启用' : '已停用' }}</a-tag>
        </template>
      </a-table-column>
      <a-table-column title="发布状态">
        <template #default="{ record }: { record: Agent }">
          <a-tag :color="publishTag(record.publish_status).color">{{ publishTag(record.publish_status).text }}</a-tag>
        </template>
      </a-table-column>
      <a-table-column title="创建时间" data-index="created_at" />
      <a-table-column title="操作">
        <template #default="{ record }: { record: Agent }">
          <a-button type="link" @click="goEdit(record)">编辑</a-button>
        </template>
      </a-table-column>
    </a-table>

    <a-modal v-model:open="createVisible" title="新建智能体" :confirm-loading="createLoading" @ok="onCreate">
      <a-form layout="vertical">
        <a-form-item label="名称" required>
          <a-input v-model:value="createForm.name" placeholder="请输入智能体名称" />
        </a-form-item>
        <a-form-item label="描述">
          <a-input v-model:value="createForm.description" placeholder="一句话描述智能体的用途" />
        </a-form-item>
        <a-form-item label="类型">
          <a-select v-model:value="createForm.call_type">
            <a-select-option value="outbound">呼出</a-select-option>
            <a-select-option value="inbound">呼入</a-select-option>
          </a-select>
        </a-form-item>
        <a-form-item label="语言">
          <a-select v-model:value="createForm.locale">
            <a-select-option value="zh-CN">中文（zh-CN）</a-select-option>
            <a-select-option value="en-US">英语（en-US）</a-select-option>
          </a-select>
        </a-form-item>
      </a-form>
    </a-modal>
  </div>
</template>
