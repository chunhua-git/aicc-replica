// 与后端约定的类型（见任务第 9 条）。后端字段若有出入，以联调为准调整此处。

export interface ApiEnvelope<T> {
  success: boolean
  data: T
  message: string
  error_code?: string
  next_action?: string
}

export interface PageResult<T> {
  items: T[]
  total: number
  page: number
  page_size: number
}

export interface PageParams {
  page?: number
  page_size?: number
}

export interface User {
  id: string
  phone: string
  name: string
}

export interface LoginResponse {
  token: string
  user: User
}

export type CallType = 'inbound' | 'outbound'
export type PublishStatus = 0 | 1 | 2 | 3 // 0 未发布 1 已发布 2 发布失败 3 已修改未发布

export interface Agent {
  id: string
  name: string
  description?: string
  call_type: CallType
  locale?: string
  enabled: boolean
  publish_status: PublishStatus
  created_at?: string
  updated_at?: string
}

export interface AgentPrompt {
  system_prompt: string
  opening_mode: 'preset' | 'realtime'
  opening_content: string
}

export interface LlmConfig {
  model: string
  temperature: number
  top_p: number
  context_turns: number
  max_tokens: number
  web_search?: boolean
}

export interface TtsConfig {
  voice: string
  speed: number
  pitch: number
  volume: number
  sample_rate?: number
}

export interface AsrConfig {
  language: string
  hotwords?: string
  hotword_enabled?: boolean
  vad_threshold?: number
}

export interface AdvancedConfig {
  interrupt_enabled?: boolean
  opening_interrupt?: boolean
  closing_interrupt?: boolean
  keyword_interrupt?: boolean
  text_interrupt?: boolean
  interrupt_delay_seconds?: number
  interrupt_time_ms?: number
  max_pause_ms?: number
  asr_wait_timeout_ms?: number
  max_sentence_silence?: number
  max_customer_sentence_ms?: number
  tolerance_time?: number
  nlp_threshold?: number
  fallback_intent_tag?: string
  echo_cancellation?: boolean
}

export interface AgentEngines {
  llm: LlmConfig
  tts: TtsConfig
  asr: AsrConfig
  advanced: AdvancedConfig
}

export interface Skill {
  id: string
  template_id?: string
  name: string
  description?: string
  enabled?: boolean
}

export interface PublishStatusResult {
  status: PublishStatus
  message?: string
}

export type TaskStatus = 'running' | 'paused' | 'stopped' | string

export interface Task {
  id: string
  name: string
  agent_id?: string
  agent_name?: string
  call_type?: CallType
  status: TaskStatus
  active: boolean
  max_concurrency: number
  total?: number
  called?: number
  answered?: number
  created_at?: string
  updated_at?: string
}

export interface TaskStatOverall {
  total: number
  called: number
  pending: number
  completion_rate: number
  answer_rate: number
  answered?: number
}

export interface IntentionStatItem {
  tag: string
  label?: string
  count: number
}

export interface TaskNumber {
  id?: string
  phone: string
  name?: string
  company?: string
  status: string
  call_id?: string
  call_time?: string
  duration?: number
  hangup_reason?: string
  intention_tag?: string
}

export interface TranscriptTurn {
  seq: number
  role: 'ai' | 'customer'
  text: string
  start_ms?: number
  end_ms?: number
}

export interface CallRecord {
  id: string
  task_id?: string
  phone: string
  intention_tag?: string
  duration?: number
  rounds?: number
  start_at?: string
  end_at?: string
  transcript_turns?: TranscriptTurn[]
  warnings?: string[]
}

export interface AccountData {
  tenant_name?: string
  balance?: number
  overdraft_balance?: number
  total_calls?: number
  answered_calls?: number
  answer_rate?: number
  [key: string]: unknown
}
