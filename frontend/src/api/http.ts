import axios from 'axios'
import type { AxiosError, AxiosInstance, AxiosResponse } from 'axios'
import type { ApiEnvelope } from './types'

export const TOKEN_KEY = 'aicc_token'
export const USER_KEY = 'aicc_user'

export function getToken(): string | null {
  return localStorage.getItem(TOKEN_KEY)
}

export function clearAuth(): void {
  localStorage.removeItem(TOKEN_KEY)
  localStorage.removeItem(USER_KEY)
}

/** 统一信封 {success, data, message, error_code} 的 axios 实例。 */
export const http: AxiosInstance = axios.create({
  baseURL: import.meta.env.VITE_API_BASE_URL || '/api/v1',
  timeout: 30000,
})

http.interceptors.request.use((config) => {
  const token = getToken()
  if (token) {
    config.headers.Authorization = `Bearer ${token}`
  }
  return config
})

http.interceptors.response.use(
  (response: AxiosResponse<ApiEnvelope<unknown>>) => {
    const body = response.data
    // 后端按约定返回统一信封；若某接口直接返回数据，也做兼容
    if (body && typeof body === 'object' && 'success' in body) {
      if (!body.success) {
        const err = new Error(body.message || body.error_code || '请求失败') as Error & {
          errorCode?: string
        }
        err.errorCode = body.error_code
        return Promise.reject(err)
      }
      return { ...response, data: body.data } as AxiosResponse
    }
    return response
  },
  (error: AxiosError<ApiEnvelope<unknown>>) => {
    if (error.response?.status === 401) {
      clearAuth()
      if (window.location.pathname !== '/login') {
        window.location.assign('/login')
      }
      return Promise.reject(new Error('登录已过期，请重新登录'))
    }
    const message =
      error.response?.data?.message ||
      error.response?.data?.error_code ||
      (error.code === 'ECONNABORTED'
        ? '请求超时，请稍后重试'
        : error.message === 'Network Error'
          ? '无法连接后端服务，请确认后端已启动（http://localhost:8080）'
          : error.message || '请求失败')
    return Promise.reject(new Error(message))
  },
)

export async function get<T>(url: string, params?: unknown): Promise<T> {
  const res = await http.get<T>(url, { params })
  return res.data
}

export async function post<T>(url: string, data?: unknown, config?: { headers?: Record<string, string> }): Promise<T> {
  const res = await http.post<T>(url, data, config)
  return res.data
}

export async function put<T>(url: string, data?: unknown): Promise<T> {
  const res = await http.put<T>(url, data)
  return res.data
}

export async function patch<T>(url: string, data?: unknown): Promise<T> {
  const res = await http.patch<T>(url, data)
  return res.data
}

export async function del<T>(url: string): Promise<T> {
  const res = await http.delete<T>(url)
  return res.data
}
