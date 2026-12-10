<script setup lang="ts">
import { computed, onMounted, ref } from 'vue'
import { useRoute } from 'vue-router'
import { message } from 'ant-design-vue'
import { recordsApi, tasksApi } from '../api'
import type { CallRecord, IntentionStatItem, Task, TaskNumber, TaskStatOverall } from '../api/types'

const route = useRoute()
const taskId = route.params.id as string

const task = ref<Task | null>(null)
const overall = ref<TaskStatOverall | null>(null)
const intentions = ref<IntentionStatItem[]>([])
const loading = ref(false)
const loadError = ref('')

const numbers = ref<TaskNumber[]>([])
const numbersTotal = ref(0)
const numbersPage = ref(1)
const numbersLoading = ref(false)

const records = ref<CallRecord[]>([])
const recordsTotal = ref(0)
const recordsPage = ref(1)
const recordsLoading = ref(false)
const filterPhone = ref('')
const filterIntention = ref('')
const filterStart = ref('')
const filterEnd = ref('')

const addModalVisible = ref(false)
const addForm = ref({ phone: '', name: '', company: '' })
const addLoading = ref(false)

const importModalVisible = ref(false)
const importText = ref('')
const importFile = ref<File | null>(null)
const importLoading = ref(false)

const drawerVisible = ref(false)
const drawerLoading = ref(false)
const currentRecord = ref<CallRecord | null>(null)

const pending = computed(() => (overall.value ? Math.max(overall.value.total - overall.value.called, 0) : 0))

function normalizeIntentions(data: IntentionStatItem[] | Record<string, number>): IntentionStatItem[] {
  if (Array.isArray(data)) return data
  return Object.entries(data).map(([tag, count]) => ({ tag, count }))
}

async function loadHeader() {
  loading.value = true
  loadError.value = ''
  try {
    const [t, stat, intent] = await Promise.all([
      tasksApi.get(taskId),
      tasksApi.statOverall(taskId),
      tasksApi.statIntention(taskId),
    ])
    task.value = t
    overall.value = stat
    intentions.value = normalizeIntentions(intent)
    // stat 接口也可能直接带上总数/已拨，回填任务卡片
    if (t.total === undefined) {
      t.total = stat.total
      t.called = stat.called
    }
  } catch (err) {
    loadError.value = err instanceof Error ? err.message : '加载任务详情失败'
  } finally {
    loading.value = false
  }
}

async function loadNumbers() {
  numbersLoading.value = true
  try {
    const res = await tasksApi.listNumbers(taskId, { page: numbersPage.value, page_size: 20 })
    numbers.value = res.items
    numbersTotal.value = res.total
  } catch (err) {
    message.error(err instanceof Error ? err.message : '加载号码列表失败')
  } finally {
    numbersLoading.value = false
  }
}

async function loadRecords() {
  recordsLoading.value = true
  try {
    const res = await tasksApi.listRecords(taskId, {
      page: recordsPage.value,
      page_size: 20,
      phone: filterPhone.value || undefined,
      intention: filterIntention.value || undefined,
      start_at: filterStart.value ? `${filterStart.value}T00:00:00Z` : undefined,
      end_at: filterEnd.value ? `${filterEnd.value}T23:59:59Z` : undefined,
    })
    records.value = res.items
    recordsTotal.value = res.total
  } catch (err) {
    message.error(err instanceof Error ? err.message : '加载通话记录失败')
  } finally {
    recordsLoading.value = false
  }
}

async function submitAdd() {
  if (!addForm.value.phone.trim()) {
    message.warning('请填写电话号码')
    return
  }
  addLoading.value = true
  try {
    await tasksApi.addNumber(taskId, {
      phone: addForm.value.phone.trim(),
      name: addForm.value.name.trim() || undefined,
      company: addForm.value.company.trim() || undefined,
    })
    message.success('号码已添加')
    addModalVisible.value = false
    addForm.value = { phone: '', name: '', company: '' }
    await Promise.all([loadNumbers(), loadHeader()])
  } catch (err) {
    message.error(err instanceof Error ? err.message : '添加号码失败')
  } finally {
    addLoading.value = false
  }
}

async function submitImport() {
  importLoading.value = true
  try {
    if (importFile.value) {
      const res = await tasksApi.importNumbers(taskId, importFile.value)
      const r = res as unknown as { added?: number; failed?: number }
      message.success(`CSV 导入完成：成功 ${r.added ?? 0} 条，失败 ${r.failed ?? 0} 条`)
    } else {
      const lines = importText.value
        .split('\n')
        .map((l) => l.trim())
        .filter(Boolean)
      if (!lines.length) {
        message.warning('请粘贴号码或选择 CSV 文件')
        return
      }
      const numbers = lines.map((l) => {
        const [phone, name, company] = l.split(/[,，\t]/).map((s) => s.trim())
        return { phone, name: name || undefined, company: company || undefined }
      })
      const res = await tasksApi.batchAddNumbers(taskId, numbers)
      const r = res as unknown as { added?: number; failed?: number }
      message.success(`批量添加完成：成功 ${r.added ?? 0} 条，失败 ${r.failed ?? 0} 条`)
    }
    importModalVisible.value = false
    importText.value = ''
    importFile.value = null
    await Promise.all([loadNumbers(), loadHeader()])
  } catch (err) {
    message.error(err instanceof Error ? err.message : '导入号码失败')
  } finally {
    importLoading.value = false
  }
}

async function openRecord(record: CallRecord) {
  drawerVisible.value = true
  drawerLoading.value = true
  currentRecord.value = record
  try {
    // 详情接口含 transcript_turns；若后端只在列表返回了逐字稿则直接沿用
    const detail = await recordsApi.get(record.id)
    currentRecord.value = { ...record, ...detail }
  } catch (err) {
    message.error(err instanceof Error ? err.message : '加载逐字稿失败')
  } finally {
    drawerLoading.value = false
  }
}

function formatDuration(sec?: number): string {
  if (sec === undefined || sec === null) return '-'
  const m = Math.floor(sec / 60)
  const s = sec % 60
  return m > 0 ? `${m}分${s}秒` : `${s}秒`
}

onMounted(async () => {
  await loadHeader()
  await Promise.all([loadNumbers(), loadRecords()])
})
</script>

<template>
  <div>
    <a-spin :spinning="loading">
      <a-alert v-if="loadError" type="error" :message="loadError" show-icon style="margin-bottom: 16px" />
      <div v-if="task" class="page-card" style="margin-bottom: 16px">
        <div style="display: flex; justify-content: space-between; align-items: center; flex-wrap: wrap; gap: 8px">
          <h2 style="margin: 0">{{ task.name }}</h2>
          <a-space>
            <a-tag>{{ task.status }}</a-tag>
            <a-tag v-if="task.active" color="blue">已激活</a-tag>
            <a-tag v-else>休眠</a-tag>
            <span>并发 {{ task.max_concurrency }}</span>
          </a-space>
        </div>
        <p style="color: #888; margin: 8px 0 16px">智能体：{{ task.agent_name || task.agent_id || '-' }} · 创建时间：{{ task.created_at || '-' }}</p>
        <a-row :gutter="16">
          <a-col :span="4"><a-statistic title="总号码" :value="overall?.total ?? task.total ?? 0" /></a-col>
          <a-col :span="4"><a-statistic title="已拨打" :value="overall?.called ?? task.called ?? 0" /></a-col>
          <a-col :span="4"><a-statistic title="待拨打" :value="pending" /></a-col>
          <a-col :span="4"><a-statistic title="完成率" :value="overall?.completion_rate ?? 0" suffix="%" :precision="1" /></a-col>
          <a-col :span="4"><a-statistic title="接通率" :value="overall?.answer_rate ?? 0" suffix="%" :precision="1" /></a-col>
          <a-col :span="4">
            <div style="color: rgba(0,0,0,.45); font-size: 14px; margin-bottom: 4px">意向分布</div>
            <div v-if="intentions.length">
              <a-tag v-for="it in intentions" :key="it.tag" style="margin-bottom: 4px">{{ it.label || it.tag }}：{{ it.count }}</a-tag>
            </div>
            <span v-else style="color: #999">暂无数据</span>
          </a-col>
        </a-row>
        <a-progress
          v-if="overall && overall.total > 0"
          :percent="Math.round((overall.called / overall.total) * 100)"
          style="margin-top: 12px"
        />
      </div>
    </a-spin>

    <div class="page-card">
      <a-tabs default-active-key="numbers">
        <a-tab-pane key="numbers" tab="号码列表">
          <div style="display: flex; gap: 8px; margin-bottom: 16px">
            <a-button type="primary" @click="addModalVisible = true">单个添加</a-button>
            <a-button @click="importModalVisible = true">批量导入</a-button>
            <span style="color: #888; align-self: center">批量导入支持粘贴号码（每行一个，逗号分隔姓名/公司）或上传 CSV 文件</span>
          </div>
          <a-table
            :data-source="numbers"
            :loading="numbersLoading"
            row-key="phone"
            :pagination="{ current: numbersPage, total: numbersTotal, pageSize: 20, onChange: (p: number) => { numbersPage = p; loadNumbers() } }"
          >
            <a-table-column title="电话" data-index="phone" />
            <a-table-column title="姓名" data-index="name" />
            <a-table-column title="公司" data-index="company" />
            <a-table-column title="状态" data-index="status" />
            <a-table-column title="通话时长">
              <template #default="{ record }: { record: TaskNumber }">{{ formatDuration(record.duration) }}</template>
            </a-table-column>
            <a-table-column title="呼叫时间" data-index="call_time" />
          </a-table>
        </a-tab-pane>
        <a-tab-pane key="records" tab="通话记录">
          <div style="display: flex; gap: 8px; margin-bottom: 16px; flex-wrap: wrap">
            <a-input v-model:value="filterPhone" placeholder="按号码筛选" style="width: 200px" />
            <a-input v-model:value="filterIntention" placeholder="按意向标签筛选，如 A" style="width: 200px" />
            <a-date-picker v-model:value="filterStart" value-format="YYYY-MM-DD" placeholder="开始日期" style="width: 160px" />
            <a-date-picker v-model:value="filterEnd" value-format="YYYY-MM-DD" placeholder="结束日期" style="width: 160px" />
            <a-button type="primary" @click="() => { recordsPage = 1; loadRecords() }">查询</a-button>
          </div>
          <a-table
            :data-source="records"
            :loading="recordsLoading"
            row-key="id"
            :pagination="{ current: recordsPage, total: recordsTotal, pageSize: 20, onChange: (p: number) => { recordsPage = p; loadRecords() } }"
          >
            <a-table-column title="电话" data-index="phone" />
            <a-table-column title="意向标签">
              <template #default="{ record }: { record: CallRecord }">
                <a-tag v-if="record.intention_tag" color="blue">{{ record.intention_tag }}</a-tag>
                <span v-else>-</span>
              </template>
            </a-table-column>
            <a-table-column title="时长">
              <template #default="{ record }: { record: CallRecord }">{{ formatDuration(record.duration) }}</template>
            </a-table-column>
            <a-table-column title="通话时间" data-index="start_at" />
            <a-table-column title="操作">
              <template #default="{ record }: { record: CallRecord }">
                <a-button type="link" @click="openRecord(record)">查看逐字稿</a-button>
              </template>
            </a-table-column>
          </a-table>
        </a-tab-pane>
      </a-tabs>
    </div>

    <a-drawer v-model:open="drawerVisible" title="通话逐字稿" width="560" placement="right">
      <a-spin :spinning="drawerLoading">
        <div v-if="currentRecord">
          <a-descriptions :column="1" bordered size="small" style="margin-bottom: 16px">
            <a-descriptions-item label="电话">{{ currentRecord.phone }}</a-descriptions-item>
            <a-descriptions-item label="意向">{{ currentRecord.intention_tag || '-' }}</a-descriptions-item>
            <a-descriptions-item label="时长">{{ formatDuration(currentRecord.duration) }}</a-descriptions-item>
            <a-descriptions-item label="时间">{{ currentRecord.start_at || '-' }}</a-descriptions-item>
          </a-descriptions>
          <a-alert
            v-if="currentRecord.warnings?.length"
            type="warning"
            :message="currentRecord.warnings.join('；')"
            show-icon
            style="margin-bottom: 16px"
          />
          <div v-if="currentRecord.transcript_turns?.length">
            <div
              v-for="turn in currentRecord.transcript_turns"
              :key="turn.seq"
              :class="turn.role === 'ai' ? 'turn-ai' : 'turn-customer'"
              style="margin-bottom: 12px"
            >
              <div style="font-size: 12px; color: #888">{{ turn.role === 'ai' ? 'AI' : '客户' }}</div>
              <div
                style="display: inline-block; padding: 8px 12px; border-radius: 8px; max-width: 90%"
                :style="turn.role === 'ai' ? 'background: #f0f2f5' : 'background: #e6f7ff'"
              >
                {{ turn.text }}
              </div>
            </div>
          </div>
          <a-empty v-else description="暂无逐字稿" />
        </div>
      </a-spin>
    </a-drawer>

    <a-modal v-model:open="addModalVisible" title="单个添加号码" @ok="submitAdd" :confirm-loading="addLoading">
      <a-form layout="vertical">
        <a-form-item label="电话" required>
          <a-input v-model:value="addForm.phone" placeholder="如 13900000001" />
        </a-form-item>
        <a-form-item label="姓名">
          <a-input v-model:value="addForm.name" placeholder="可选" />
        </a-form-item>
        <a-form-item label="公司">
          <a-input v-model:value="addForm.company" placeholder="可选" />
        </a-form-item>
      </a-form>
    </a-modal>

    <a-modal
      v-model:open="importModalVisible"
      title="批量导入号码"
      @ok="submitImport"
      :confirm-loading="importLoading"
      width="560"
    >
      <p style="color: #888">二选一：粘贴号码，或上传 CSV 文件（表头 phone,name,company）。每行一个号码，逗号分隔姓名/公司，例如：13900000001,张三,测试公司。</p>
      <a-textarea v-model:value="importText" :rows="6" placeholder="13900000001,张三,测试公司&#10;13900000002,李四" />
      <div style="margin-top: 12px">
        <input
          type="file"
          accept=".csv,text/csv"
          @change="(e: Event) => { importFile = (e.target as HTMLInputElement).files?.[0] ?? null }"
        />
        <span v-if="importFile" style="margin-left: 8px">{{ importFile.name }}</span>
      </div>
    </a-modal>
  </div>
</template>
