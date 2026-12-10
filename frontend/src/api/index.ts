import { del, get, patch, post, put } from './http'
import type {
  AccountData,
  Agent,
  AgentEngines,
  AgentPrompt,
  CallRecord,
  LoginResponse,
  PageParams,
  PageResult,
  PublishStatusResult,
  Skill,
  Task,
  TaskNumber,
  TaskStatOverall,
  IntentionStatItem,
} from './types'

export const authApi = {
  login: (phone: string, password: string) =>
    post<LoginResponse>('/auth/login', { phone, password }),
  accountData: () => get<AccountData>('/account/data'),
}

export const agentsApi = {
  list: (params?: PageParams & { keyword?: string; call_type?: string; enabled?: boolean; publish_status?: number }) =>
    get<PageResult<Agent>>('/agents', params),
  create: (data: Partial<Agent>) => post<Agent>('/agents', data),
  get: (id: string) => get<Agent>(`/agents/${id}`),
  update: (id: string, data: Partial<Agent>) => patch<Agent>(`/agents/${id}`, data),
  publish: (id: string) => post<unknown>(`/agents/${id}/publish`),
  publishStatus: (id: string) => get<PublishStatusResult>(`/agents/${id}/publish-status`),
  getPrompt: (id: string) => get<AgentPrompt>(`/agents/${id}/prompt`),
  updatePrompt: (id: string, data: AgentPrompt) => put<AgentPrompt>(`/agents/${id}/prompt`, data),
  getEngines: (id: string) => get<AgentEngines>(`/agents/${id}/engines`),
  updateEngines: (id: string, data: AgentEngines) => put<AgentEngines>(`/agents/${id}/engines`, data),
  listSkills: (id: string) => get<Skill[] | PageResult<Skill>>(`/agents/${id}/skills`),
  bindSkill: (id: string, templateId: string) =>
    post<Skill>(`/agents/${id}/skills`, { template_id: templateId }),
  unbindSkill: (id: string, skillId: string) => del<unknown>(`/agents/${id}/skills/${skillId}`),
}

export const tasksApi = {
  list: (params?: PageParams & { keyword?: string }) =>
    get<PageResult<Task>>('/tasks', params),
  create: (data: { name: string; agent_id: string; max_concurrency: number }) =>
    post<Task>('/tasks', data),
  get: (id: string) => get<Task>(`/tasks/${id}`),
  update: (id: string, data: Partial<Task>) => patch<Task>(`/tasks/${id}`, data),
  start: (id: string) => post<unknown>(`/tasks/${id}/start`),
  stop: (id: string) => post<unknown>(`/tasks/${id}/stop`),
  activate: (id: string) => post<unknown>(`/tasks/${id}/activate`),
  statOverall: (id: string) =>
    get<TaskStatOverall>(`/tasks/${id}/stat`, { type: 'over_all' }),
  statIntention: (id: string) =>
    get<IntentionStatItem[] | Record<string, number>>(`/tasks/${id}/stat`, { type: 'intention' }),
  statAnswerRate: (id: string) =>
    get<{ answer_rate: number; answered?: number; called?: number }>(`/tasks/${id}/stat`, {
      type: 'answer_rate',
    }),
  listNumbers: (id: string, params?: PageParams & { keyword?: string }) =>
    get<PageResult<TaskNumber>>(`/tasks/${id}/numbers`, params),
  addNumber: (id: string, data: { phone: string; name?: string; company?: string }) =>
    post<TaskNumber>(`/tasks/${id}/numbers`, data),
  batchAddNumbers: (id: string, numbers: { phone: string; name?: string; company?: string }[]) =>
    post<unknown>(`/tasks/${id}/numbers/batch`, { numbers }),
  importNumbers: (id: string, file: File) => {
    const form = new FormData()
    form.append('file', file)
    return post<unknown>(`/tasks/${id}/numbers/import`, form, {
      headers: { 'Content-Type': 'multipart/form-data' },
    })
  },
  listRecords: (
    id: string,
    params?: PageParams & { phone?: string; intention?: string; start_at?: string; end_at?: string },
  ) => get<PageResult<CallRecord>>(`/tasks/${id}/records`, params),
}

export const recordsApi = {
  get: (id: string) => get<CallRecord>(`/records/${id}`),
}
