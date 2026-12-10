<script setup lang="ts">
import { onMounted, reactive, ref } from 'vue'
import { useRoute } from 'vue-router'
import { message } from 'ant-design-vue'
import { agentsApi } from '../api'
import type { AgentEngines, AgentPrompt, PublishStatus, Skill } from '../api/types'

const route = useRoute()
const agentId = route.params.id as string

// 5 个内置挂断类技能（按方案 §2.2.3 自建模板库；模板 ID 与绑定后技能 ID 不同）
const BUILTIN_SKILLS = [
  { template_id: 'skill-opening-interrupt', name: '开场白小助理打断', description: '开场白阶段检测到客户打断时，灵活处理并继续对话' },
  { template_id: 'skill-max-duration-hangup', name: '最大通话时长挂断', description: '通话达到最长时长后自动挂断' },
  { template_id: 'skill-assistant-hangup', name: '小助理挂断', description: '小助理在适当时机主动结束通话' },
  { template_id: 'skill-ai-judged-hangup', name: 'AI 判断挂断', description: 'AI 判定对话已完成或无继续价值时挂断' },
  { template_id: 'skill-angry-customer-hangup', name: '客户暴躁挂断', description: '检测到客户情绪激动、明确拒绝时礼貌挂断' },
] as const

const VOICE_OPTIONS = [
  { value: 'xiaochun', label: '小春（女，自然）' },
  { value: 'xiaogang', label: '小刚（男，沉稳）' },
  { value: 'xiaomei', label: '小美（女，亲切）' },
  { value: 'xiaoming', label: '小明（男，活力）' },
]

const loading = ref(false)
const loadError = ref('')
const publishStatus = ref<PublishStatus>(0)
const publishText = ref('')
const publishing = ref(false)

const basic = reactive({ name: '', description: '', call_type: 'outbound' as 'inbound' | 'outbound', enabled: true })
const prompt = reactive<AgentPrompt>({ system_prompt: '', opening_mode: 'preset', opening_content: '' })
const engines = reactive<AgentEngines>({
  llm: { model: '', temperature: 0.7, top_p: 0.9, context_turns: 10, max_tokens: 1024, web_search: false },
  tts: { voice: 'xiaochun', speed: 1, pitch: 1, volume: 1 },
  asr: { language: 'zh-CN', hotwords: '', hotword_enabled: false },
  advanced: {
    interrupt_enabled: true,
    opening_interrupt: true,
    closing_interrupt: false,
    keyword_interrupt: true,
    text_interrupt: false,
    interrupt_delay_seconds: 0.5,
    interrupt_time_ms: 500,
    max_pause_ms: 1500,
    asr_wait_timeout_ms: 5000,
    max_sentence_silence: 3000,
    max_customer_sentence_ms: 30000,
    tolerance_time: 3,
    nlp_threshold: 0.6,
    fallback_intent_tag: '',
    echo_cancellation: true,
  },
})

const boundSkills = ref<Set<string>>(new Set()) // 已绑定技能的 template_id 集合
const boundSkillIds = ref<Map<string, string>>(new Map()) // template_id -> 绑定后技能 id
const skillsLoading = ref(false)

const savingBasic = ref(false)
const savingPrompt = ref(false)
const savingEngines = ref(false)

function publishTag(status: PublishStatus): { color: string; text: string } {
  switch (status) {
    case 0: return { color: 'default', text: '未发布' }
    case 1: return { color: 'green', text: '已发布' }
    case 2: return { color: 'red', text: '发布失败' }
    case 3: return { color: 'orange', text: '已修改未发布' }
    default: return { color: 'default', text: String(status) }
  }
}

async function loadAll() {
  loading.value = true
  loadError.value = ''
  try {
    const agent = await agentsApi.get(agentId)
    basic.name = agent.name
    basic.description = agent.description || ''
    basic.call_type = agent.call_type
    basic.enabled = agent.enabled
    publishStatus.value = agent.publish_status
  } catch (err) {
    loadError.value = err instanceof Error ? err.message : '加载智能体失败'
    loading.value = false
    return
  }
  // 提示词 / 运行配置 / 技能各自独立加载，任一失败只提示该块，不阻塞其他
  try {
    const p = await agentsApi.getPrompt(agentId)
    Object.assign(prompt, p)
  } catch (err) {
    message.warning(`提示词加载失败：${err instanceof Error ? err.message : '未知错误'}`)
  }
  try {
    const e = await agentsApi.getEngines(agentId)
    if (e.llm) Object.assign(engines.llm, e.llm)
    if (e.tts) Object.assign(engines.tts, e.tts)
    if (e.asr) Object.assign(engines.asr, e.asr)
    if (e.advanced) Object.assign(engines.advanced, e.advanced)
  } catch (err) {
    message.warning(`运行配置加载失败：${err instanceof Error ? err.message : '未知错误'}`)
  }
  await loadSkills()
  loading.value = false
}

async function loadSkills() {
  skillsLoading.value = true
  try {
    const res = await agentsApi.listSkills(agentId)
    const list: Skill[] = Array.isArray(res) ? res : res.items
    boundSkills.value = new Set(list.map((s) => s.template_id || s.id))
    boundSkillIds.value = new Map(list.map((s) => [s.template_id || s.id, s.id]))
  } catch (err) {
    message.warning(`技能列表加载失败：${err instanceof Error ? err.message : '未知错误'}`)
  } finally {
    skillsLoading.value = false
  }
}

async function saveBasic() {
  if (!basic.name.trim()) {
    message.warning('请填写智能体名称')
    return
  }
  savingBasic.value = true
  try {
    await agentsApi.update(agentId, {
      name: basic.name.trim(),
      description: basic.description.trim(),
      enabled: basic.enabled,
    })
    publishStatus.value = 3
    message.success('基本信息已保存')
  } catch (err) {
    message.error(err instanceof Error ? err.message : '保存失败')
  } finally {
    savingBasic.value = false
  }
}

async function savePrompt() {
  savingPrompt.value = true
  try {
    await agentsApi.updatePrompt(agentId, { ...prompt })
    publishStatus.value = 3
    message.success('提示词与开场白已保存')
  } catch (err) {
    message.error(err instanceof Error ? err.message : '保存失败')
  } finally {
    savingPrompt.value = false
  }
}

async function saveEngines() {
  savingEngines.value = true
  try {
    await agentsApi.updateEngines(agentId, JSON.parse(JSON.stringify(engines)) as AgentEngines)
    publishStatus.value = 3
    message.success('运行配置已保存')
  } catch (err) {
    message.error(err instanceof Error ? err.message : '保存失败')
  } finally {
    savingEngines.value = false
  }
}

function sleep(ms: number) {
  return new Promise((resolve) => setTimeout(resolve, ms))
}

async function onPublish() {
  publishing.value = true
  publishText.value = '发布提交中…'
  try {
    await agentsApi.publish(agentId)
    // 异步发布：只提交一次，随后轮询状态；终态 1 已发布 / 2 发布失败
    for (let i = 0; i < 30; i++) {
      await sleep(2000)
      const res = await agentsApi.publishStatus(agentId)
      publishStatus.value = res.status
      if (res.status === 1) {
        publishText.value = '发布成功'
        message.success('智能体发布成功')
        publishing.value = false
        return
      }
      if (res.status === 2) {
        publishText.value = `发布失败：${res.message || '未知原因'}`
        message.error(publishText.value)
        publishing.value = false
        return
      }
      publishText.value = '发布中…'
    }
    publishText.value = '发布超时，请稍后在列表页查看发布状态（请勿重复提交）'
    message.warning(publishText.value)
  } catch (err) {
    publishText.value = ''
    message.error(err instanceof Error ? err.message : '发布提交失败')
  } finally {
    publishing.value = false
  }
}

async function onToggleSkill(templateId: string, checked: boolean) {
  try {
    if (checked) {
      const skill = await agentsApi.bindSkill(agentId, templateId)
      boundSkills.value.add(templateId)
      boundSkillIds.value.set(templateId, skill.id)
      message.success('技能已绑定')
    } else {
      const skillId = boundSkillIds.value.get(templateId)
      if (!skillId) {
        boundSkills.value.delete(templateId)
        return
      }
      await agentsApi.unbindSkill(agentId, skillId)
      boundSkills.value.delete(templateId)
      boundSkillIds.value.delete(templateId)
      message.success('技能已解绑')
    }
  } catch (err) {
    message.error(err instanceof Error ? err.message : '技能绑定操作失败')
    await loadSkills()
  }
}

onMounted(loadAll)
</script>

<template>
  <a-spin :spinning="loading">
    <a-alert v-if="loadError" type="error" :message="loadError" show-icon style="margin-bottom: 16px" />

    <div class="page-card" style="margin-bottom: 16px">
      <div style="display: flex; justify-content: space-between; align-items: center; flex-wrap: wrap; gap: 8px">
        <h2 style="margin: 0">编辑智能体：{{ basic.name || '-' }}</h2>
        <a-space>
          <a-tag :color="publishTag(publishStatus).color">{{ publishTag(publishStatus).text }}</a-tag>
          <a-button type="primary" :loading="publishing" @click="onPublish">发布</a-button>
          <span v-if="publishText" style="color: #888">{{ publishText }}</span>
        </a-space>
      </div>
    </div>

    <div class="page-card" style="margin-bottom: 16px">
      <h3>基本信息</h3>
      <a-form layout="vertical">
        <a-form-item label="名称" required>
          <a-input v-model:value="basic.name" placeholder="智能体名称" />
        </a-form-item>
        <a-form-item label="描述">
          <a-input v-model:value="basic.description" placeholder="一句话描述智能体的用途" />
        </a-form-item>
        <a-form-item label="类型">
          <a-select v-model:value="basic.call_type" style="width: 200px">
            <a-select-option value="outbound">呼出</a-select-option>
            <a-select-option value="inbound">呼入</a-select-option>
          </a-select>
        </a-form-item>
        <a-form-item label="启用">
          <a-switch v-model:checked="basic.enabled" checked-children="启用" un-checked-children="停用" />
        </a-form-item>
        <a-button type="primary" :loading="savingBasic" @click="saveBasic">保存基本信息</a-button>
      </a-form>
    </div>

    <div class="page-card" style="margin-bottom: 16px">
      <h3>提示词与开场白</h3>
      <a-form layout="vertical">
        <a-form-item label="系统提示词（system_prompt）">
          <a-textarea v-model:value="prompt.system_prompt" :rows="10" placeholder="设定智能体的角色、业务目标、对话策略与边界规则…" />
        </a-form-item>
        <a-form-item label="开场白模式">
          <a-radio-group v-model:value="prompt.opening_mode">
            <a-radio value="preset">预设（固定文本）</a-radio>
            <a-radio value="realtime">实时（实时生成）</a-radio>
          </a-radio-group>
        </a-form-item>
        <a-form-item label="开场白内容">
          <a-textarea v-model:value="prompt.opening_content" :rows="3" placeholder="预设模式填固定开场白；实时模式填生成指令" />
        </a-form-item>
        <a-button type="primary" :loading="savingPrompt" @click="savePrompt">保存提示词</a-button>
      </a-form>
    </div>

    <div class="page-card" style="margin-bottom: 16px">
      <h3>运行配置</h3>
      <a-form layout="vertical">
        <h4>LLM</h4>
        <a-form-item label="模型名">
          <a-input v-model:value="engines.llm.model" placeholder="例如 DeepSeek-V3" />
        </a-form-item>
        <a-row :gutter="16">
          <a-col :span="6"><a-form-item label="Temperature"><a-input-number v-model:value="engines.llm.temperature" :min="0" :max="2" :step="0.1" style="width: 100%" /></a-form-item></a-col>
          <a-col :span="6"><a-form-item label="Top P"><a-input-number v-model:value="engines.llm.top_p" :min="0" :max="1" :step="0.05" style="width: 100%" /></a-form-item></a-col>
          <a-col :span="6"><a-form-item label="上下文轮数"><a-input-number v-model:value="engines.llm.context_turns" :min="0" :max="50" style="width: 100%" /></a-form-item></a-col>
          <a-col :span="6"><a-form-item label="最大输出 Token"><a-input-number v-model:value="engines.llm.max_tokens" :min="1" :max="8192" style="width: 100%" /></a-form-item></a-col>
        </a-row>
        <a-form-item>
          <a-checkbox v-model:checked="engines.llm.web_search">联网搜索</a-checkbox>
        </a-form-item>

        <h4>TTS</h4>
        <a-form-item label="音色">
          <a-select v-model:value="engines.tts.voice" style="width: 240px">
            <a-select-option v-for="v in VOICE_OPTIONS" :key="v.value" :value="v.value">{{ v.label }}</a-select-option>
          </a-select>
        </a-form-item>
        <a-row :gutter="16">
          <a-col :span="8"><a-form-item label="语速"><a-slider v-model:value="engines.tts.speed" :min="0.5" :max="2" :step="0.1" /></a-form-item></a-col>
          <a-col :span="8"><a-form-item label="音调"><a-slider v-model:value="engines.tts.pitch" :min="0.5" :max="2" :step="0.1" /></a-form-item></a-col>
          <a-col :span="8"><a-form-item label="音量"><a-slider v-model:value="engines.tts.volume" :min="0" :max="2" :step="0.1" /></a-form-item></a-col>
        </a-row>

        <h4>ASR</h4>
        <a-form-item label="语言">
          <a-select v-model:value="engines.asr.language" style="width: 200px">
            <a-select-option value="zh-CN">中文（zh-CN）</a-select-option>
            <a-select-option value="en-US">英语（en-US）</a-select-option>
          </a-select>
        </a-form-item>
        <a-form-item label="热词（逗号分隔）">
          <a-input v-model:value="engines.asr.hotwords" placeholder="产品名、人名等，用于识别纠错" />
        </a-form-item>
        <a-form-item>
          <a-checkbox v-model:checked="engines.asr.hotword_enabled">启用热词</a-checkbox>
        </a-form-item>

        <h4>高级</h4>
        <a-form-item>
          <a-space wrap>
            <a-checkbox v-model:checked="engines.advanced.interrupt_enabled">打断总开关</a-checkbox>
            <a-checkbox v-model:checked="engines.advanced.opening_interrupt">开场白打断</a-checkbox>
            <a-checkbox v-model:checked="engines.advanced.closing_interrupt">结束语打断</a-checkbox>
            <a-checkbox v-model:checked="engines.advanced.keyword_interrupt">关键词打断</a-checkbox>
            <a-checkbox v-model:checked="engines.advanced.text_interrupt">文本打断</a-checkbox>
            <a-checkbox v-model:checked="engines.advanced.echo_cancellation">回声消除</a-checkbox>
          </a-space>
        </a-form-item>
        <a-row :gutter="16">
          <a-col :span="8"><a-form-item label="打断延迟（秒）"><a-input-number v-model:value="engines.advanced.interrupt_delay_seconds" :min="0" :step="0.1" style="width: 100%" /></a-form-item></a-col>
          <a-col :span="8"><a-form-item label="最大停顿（毫秒）"><a-input-number v-model:value="engines.advanced.max_pause_ms" :min="0" style="width: 100%" /></a-form-item></a-col>
          <a-col :span="8"><a-form-item label="ASR 等待超时（毫秒）"><a-input-number v-model:value="engines.advanced.asr_wait_timeout_ms" :min="0" style="width: 100%" /></a-form-item></a-col>
        </a-row>
        <a-button type="primary" :loading="savingEngines" @click="saveEngines">保存运行配置</a-button>
      </a-form>
    </div>

    <div class="page-card">
      <h3>技能绑定</h3>
      <a-spin :spinning="skillsLoading">
        <a-checkbox
          v-for="s in BUILTIN_SKILLS"
          :key="s.template_id"
          :checked="boundSkills.has(s.template_id)"
          style="display: block; margin-bottom: 12px"
          @change="(e: { target: { checked: boolean } }) => onToggleSkill(s.template_id, e.target.checked)"
        >
          <strong>{{ s.name }}</strong>
          <span style="color: #888"> — {{ s.description }}</span>
        </a-checkbox>
      </a-spin>
    </div>
  </a-spin>
</template>
