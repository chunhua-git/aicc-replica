# AICC 外呼复刻（MVP）

按功能重新实现的 AI 外呼 SaaS（对标 Telrobot AICC 白标形态），与原站无任何代码关系。
复刻依据见 `../your_files/aicc-replica-plan.md`（方案文档 v1.0）。

当前为**阶段 0 + 阶段 1 MVP**：智能体管理、外呼任务、通话记录，全流程可跑通。
电话层与语音链路现阶段走**模拟**（Mock），不产生真实通话与费用；真实线路/模型按下面的
 Provider 抽象接入。

## 快速启动

### 方式 A：Docker Compose 一键启动（推荐，正常机器）

```bash
cp .env.example .env        # 生产务必改掉 POSTGRES_PASSWORD 与 JWT_SECRET
docker compose up -d --build
```

- 前端：http://localhost:3000
- 后端 API：http://localhost:8080（`GET /healthz`）
- 默认账号：手机号 `13800000000` / 密码 `Admin123456`（首次启动自动建租户与管理员）

> 注意：本仓库的开发沙箱因缺少 `NET_ADMIN` 权限无法启动 Docker daemon，
> 因此一键启动未在沙箱内实跑；`docker compose config` 校验通过，且等价的
> 本地原生启动已完整验证（见方式 B）。在常规 Linux / macOS / Windows
> 机器上用方式 A 即可。

### 方式 B：本地原生启动（已在沙箱验证通过）

需要 PostgreSQL 16 与 Redis 7（`apt install postgresql redis` 或用
`backend/docker-compose.yml` 只起这两个服务）。

```bash
# 后端（默认连 postgres://postgres:postgres@localhost:5432/aicc_replica）
cd backend
go run ./cmd/server          # 或 go build -o /tmp/aicc-server ./cmd/server && /tmp/aicc-server

# 前端（另开终端，vite 会把 /api 代理到 http://localhost:8080）
cd frontend
npm install
npm run dev                  # http://localhost:5173
```

首次启动自动建表（`backend/migrations/001_init.sql`）并写入种子数据：
管理员账号、2 个示例智能体（贷款顾问、ISO 认证顾问，均已发布）、1 个示例任务（10 个号码）。

## 走通全流程（MVP 验收路径）

登录 → 智能体列表 → 新建/编辑智能体（提示词、开场白、运行配置、发布）
→ 工作台 AI呼叫2.0 → 新建任务（选智能体、并发数）→ 任务详情里批量导入号码
（粘贴号码或上传 CSV）→ 启动任务 → 等任务跑完 → 通话记录里查看意向标签、
点记录看逐字稿 → 任务统计（接通率、意向分布）。

也可以用后端自带的冒烟脚本（需后端已启动）：

```bash
cd backend && ./scripts/smoke.sh
```

## 项目结构

```
aicc-replica/
├── docker-compose.yml      # 一键启动：postgres + redis + backend + frontend
├── .env.example            # 环境变量模板（含语音链路 key 说明）
├── README.md               # 本文件
├── backend/                # Go 后端（Gin + pgx），见 backend/README.md
│   ├── cmd/server/         # 入口
│   ├── internal/
│   │   ├── api/            # 路由与 handler（auth/agents/tasks/numbers/records）
│   │   ├── auth/           # JWT（24h）+ 租户隔离中间件
│   │   ├── config/         # 环境变量配置
│   │   ├── dial/           # DialProvider 接口 + MockDialProvider
│   │   ├── voice/          # LLM/ASR/TTS Provider 接口 + OpenAI 兼容客户端 + Mock
│   │   ├── worker/         # goroutine 池拨打 worker
│   │   └── store/          # 迁移 + 种子数据
│   ├── migrations/001_init.sql   # 12 张表
│   ├── scripts/smoke.sh    # 端到端冒烟测试
│   └── Dockerfile          # 多阶段构建（静态二进制）
└── frontend/               # Vue 3 + TS + Vite + Ant Design Vue，见 frontend/README.md
    ├── src/api/            # axios 封装（统一信封、401 跳登录）
    ├── src/router/         # 路由守卫（未登录跳 /login）
    ├── src/views/          # Login / MainLayout / TaskList / TaskDetail / AgentList / AgentEdit
    ├── nginx.conf          # 容器内 /api 代理到 backend:8080
    └── Dockerfile          # 多阶段构建（node 构建 → nginx 托管）
```

## 关键设计：Provider 抽象（换真实线路/模型只改实现）

| 抽象 | 位置 | MVP 实现 | 接真实服务时 |
|---|---|---|---|
| `DialProvider` | `backend/internal/dial/` | `MockDialProvider`：按号码哈希确定性出结果，约 60% 接通，生成 4–10 轮模拟逐字稿与意向 A–F | 新增一个实现（如 VOS/SIP、云呼叫中心、Twilio），在 `cmd/server/main.go` 换一行注入即可，业务代码不动 |
| `LLMProvider` / `ASRProvider` / `TTSProvider` | `backend/internal/voice/` | 无 key 时走 Mock；`GET /healthz` 会报 `voice_llm_mock: true`，逐字稿带 `simulated` 标记 | 配环境变量（见下），三者独立、可分别回落 Mock |

## 环境变量（完整清单见 `.env.example`）

| 变量 | 说明 |
|---|---|
| `DATABASE_URL` / `REDIS_URL` | 默认指向本地 `aicc_replica` 库与 `localhost:6379` |
| `JWT_SECRET` | 生产必须改成随机长串 |
| `PORT` | 后端端口，默认 8080 |
| `LLM_BASE_URL` / `LLM_API_KEY` / `LLM_MODEL` | 对话大模型（OpenAI 兼容协议）。如 DeepSeek：`https://api.deepseek.com/v1` + key + `deepseek-chat`；通义/智谱/Kimi 同理换 base URL 与模型名 |
| `ASR_BASE_URL` / `ASR_API_KEY` | 流式语音识别（OpenAI 兼容协议），如阿里云 NLS / 腾讯云 / 讯飞 |
| `TTS_BASE_URL` / `TTS_API_KEY` / `TTS_VOICE` | 流式语音合成（OpenAI 兼容协议），如阿里云 / 腾讯云 / MiniMax |

**目前未配任何 key 也能跑**：拨打与逐字稿全走模拟；配了 key 之后真实对话链路才会启用。
拨打本身不依赖模型 key——是否产生真实通话只取决于 `DialProvider` 用的是 Mock
还是真实线路实现。

## 需要用户提供的东西（才能打真实电话）

MVP 阶段不需要；要上线真实外呼时需要：

1. **线路商与号码资源**：SIP 中继 / VOS / 云呼叫中心（三选一）账号、并发路数、号码。
   方案建议 MVP 先用云呼叫中心（阿里云/腾讯云呼叫中心、容联七陌等），二期再切自建 FreeSWITCH。
2. **模型 key**：至少一个 LLM key（DeepSeek/通义/Kimi/智谱任一，OpenAI 兼容协议即可）；
   真实语音需要 ASR key 与 TTS key（可与 LLM 不同厂商）。
3. **合规资质**：呼叫中心业务经营许可证、码号、实名认证、域名 ICP 备案（周期 2–6 个月，
   须以自己公司名义申请，不可复刻）。产品内已预留合规点：AI 身份明示开场白、黑名单、
   拨打时段与频次限制（见方案文档 §5）。

## 已实现 / 未实现

已实现（MVP）：手机号+密码登录（JWT）、租户隔离、智能体 CRUD/提示词/开场白/
运行配置（ASR/LLM/TTS/高级）/异步发布与状态轮询/5 个内置挂断技能绑定、任务 CRUD/
启停/激活/运行概况/统计（over_all、intention、answer_rate、number_status）、号码
单个添加/JSON 批量/CSV 导入（含坏号校验）、Mock 模拟拨打（并发 worker、任务自动完成）、
通话记录列表与筛选（号码/意向/日期）/逐字稿抽屉/意向标签、账户统计。

未实现（留给阶段 2/3，见方案文档 §6）：短信验证码登录、WebSocket 实时监控与人机协同、
质检方案、CRM、线路管理、团队/子账户、黑名单与风控、定时重呼、XLSX 导入/导出、
一句话生成智能体、智能获客、短信邮件、数字人。
另外：Redis 目前只用于健康检查，未做缓存/队列；CSV 导入为同步执行；
`backend/docker-compose.yml` 仅供后端单独开发时起数据库，**一键启动以根目录的
`docker-compose.yml` 为准**。

## 约定

- 统一返回信封 `{success, data, message, error_code}`；分页 `{items, total, page, page_size}`。
- 任务统计的 `answer_rate` / `completion_rate` 为百分比（0–100）；账户统计的比率为小数（0–1）。
- 逐字稿与消费数字带 `simulated` / `cost_estimate_is_mock` 标记，模拟与真实可区分。
- 本项目为按功能重新实现，不含目标站任何代码、话术原文与运营数据。
