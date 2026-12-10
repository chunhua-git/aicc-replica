# AICC 外呼 SaaS — 后端（Go MVP）

复刻方案见 `~/workspace/your_files/aicc-replica-plan.md`（第 2/3/4 章）。
**只按功能重新实现，不复制任何 Telrobot 代码，不访问原站。**

## 技术栈

- Go 1.23 + Gin + pgx（PostgreSQL 16）+ go-redis
- JWT（HS256，24h）+ bcrypt 密码哈希
- 电话层与语音链路均为接口抽象，MVP 用 Mock 实现

## 目录结构

```
backend/
  cmd/server/main.go            入口：配置、依赖装配、优雅关停
  migrations/001_init.sql      表结构（tenants/users/agents/agent_prompts/
                                agent_engine_configs/agent_skills/tasks/
                                task_numbers/lines/call_records/
                                transcript_turns/intention_tags）+ embed.go
  internal/
    config/                     全部配置走环境变量
    store/                      pgxpool、迁移执行、种子数据
    auth/                       JWT 签发/校验、Bearer 中间件、bcrypt
    httputil/                   统一信封 {success,data,message,error_code} 与分页
    dial/                       DialProvider 接口 + MockDialProvider
    voice/                      LLM/ASR/TTS Provider 接口 + OpenAI 兼容客户端 + Mock
    worker/                     任务拨打 worker（goroutine 池，max_concurrency）
    api/                        路由与 handler（auth/agents/skills/tasks/numbers/records）
  scripts/smoke.sh              curl 全流程冒烟：登录→建智能体→发布→建任务→
                                加号码→启动→查记录
  Dockerfile                    多阶段构建，静态二进制
  docker-compose.yml            postgres + redis + api 一键起
  .env.example                  全部环境变量与需要配的 key 说明
```

## 启动

### 方式 A：docker compose（推荐，无本地数据库时）

```bash
cd backend
cp .env.example .env   # 改 JWT_SECRET；模型 key 留空即走模拟
docker compose up -d --build
curl http://localhost:8080/healthz
```

### 方式 B：本地 PostgreSQL + Redis

```bash
# 建库（示例：postgres/postgres）
createdb aicc_replica
redis-server --daemonize yes
cd backend
cp .env.example .env
go run ./cmd/server
# 或：go build -o server ./cmd/server && ./server
```

首次启动自动建表并种子：默认租户、管理员 **13800000000 / Admin123456**、
意向标签 A–F、2 个示例智能体（贷款顾问小安、ISO 认证顾问，带提示词与开场白，
已发布）、1 个示例任务（10 个示例号码，draft）。

## 配置（环境变量）

| 变量 | 默认 | 说明 |
|---|---|---|
| `PORT` | 8080 | 监听端口 |
| `DATABASE_URL` | postgres://postgres:postgres@localhost:5432/aicc_replica?sslmode=disable | PostgreSQL 连接串（必填，需可连） |
| `REDIS_URL` | redis://localhost:6379/0 | Redis；连不上只告警，不阻塞启动 |
| `JWT_SECRET` | dev-secret-change-me | 生产必须改 |
| `DIAL_INTERVAL_MS` | 500 | worker 拨打间隔（毫秒）；任务也可单独配 `dial_interval_ms` |
| `PUBLISH_DELAY_SEC` | 3 | 发布异步模拟延迟（秒） |
| `LLM_BASE_URL` / `LLM_API_KEY` / `LLM_MODEL` | https://api.openai.com/v1 / 空 / gpt-4o-mini | LLM（OpenAI 兼容）；**key 为空时用 MockLLM**，记录标 `simulated=true` |
| `ASR_BASE_URL` / `ASR_API_KEY` | https://api.openai.com/v1 / 空 | ASR（Whisper 兼容 `/audio/transcriptions`）；空则 MockASR |
| `TTS_BASE_URL` / `TTS_API_KEY` / `TTS_VOICE` | https://api.openai.com/v1 / 空 / alloy | TTS（OpenAI 兼容 `/audio/speech`）；空则 MockTTS |

**以后要配的 key（都在 `.env.example` 里写明）：** 真实拨打前需要线路商
（SIP/VOS/云呼叫中心）账号并实现一个 `DialProvider`（见下）；真实对话需要
LLM key（DeepSeek/Qwen/Kimi/GLM/OpenAI 任一 OpenAI 兼容端点），ASR/TTS key
按供应商给。三个 key 互相独立，可分别配、分别回落到 Mock。

## 接口清单

统一信封：`{success, data, message, error_code}`；
分页：`{items, total, page, page_size}`（`page_size` 上限 200）。
除登录与 `/healthz` 外全部接口需 `Authorization: Bearer <JWT>`，且强制租户隔离。

| 方法 | 路径 | 说明 |
|---|---|---|
| GET | `/healthz` | 健康检查（含 db/redis/voice_llm 状态） |
| POST | `/api/v1/auth/login` | 手机号+密码 → JWT（24h） |
| GET | `/api/v1/auth/me` | 当前用户与租户 |
| POST/GET | `/api/v1/agents` | 创建 / 列表（keyword/call_type/publish_status/status 筛选） |
| GET/PATCH | `/api/v1/agents/:id` | 详情 / 改名、描述、启用状态 |
| POST | `/api/v1/agents/:id/publish` | 提交发布（立即变 3，约 3s 后变 1） |
| GET | `/api/v1/agents/:id/publish-status` | 发布状态（0 未发布/1 已发布/2 失败/3 已修改未发布） |
| GET/PUT | `/api/v1/agents/:id/prompt` | system_prompt、opening_mode（preset/realtime）、opening_content |
| GET/PUT | `/api/v1/agents/:id/engines` | asr/llm/tts/advanced 四组 JSON 配置（PUT 只覆盖提供的组） |
| GET | `/api/v1/agents/skills/templates` | 5 个内置技能模板 |
| GET/POST/DELETE | `/api/v1/agents/:id/skills` | 绑定列表 / 绑定模板 / 解绑（:skill_id 可为绑定 id 或 template_id） |
| POST/GET | `/api/v1/tasks` | 创建 / 列表 |
| GET/PATCH | `/api/v1/tasks/:id` | 详情（含 total/called/answered 计数）/ 修改 |
| POST | `/api/v1/tasks/:id/start` | draft/paused → running，启动 worker |
| POST | `/api/v1/tasks/:id/stop` | running → paused，停 worker |
| POST | `/api/v1/tasks/:id/activate` | 激活（active=true） |
| GET | `/api/v1/tasks/:id/stat?type=` | over_all / intention / answer_rate / number_status（另附 number_status） |
| GET/POST | `/api/v1/tasks/:id/numbers` | 号码列表（q/status 筛选）/ 单个添加 |
| POST | `/api/v1/tasks/:id/numbers/batch` | JSON 数组批量添加，返回 added/failed/failures |
| POST | `/api/v1/tasks/:id/numbers/import` | multipart CSV（`file` 字段；phone/name/company 列，中英文表头均可），返回成功/失败数；**不支持 XLSX** |
| GET | `/api/v1/tasks/:id/records` | 通话记录（phone/intention/start_at/end_at 筛选，分页） |
| GET | `/api/v1/records/:id` | 记录详情 + 逐字稿 transcript_turns + warnings；含 `simulated`/`dial_provider` |
| GET | `/api/v1/account/data` | 余额/消费估算/呼叫量/接通率/A-B 意向；`?range=today\|7d\|30d` 或起止日期（≤31 天） |

## 电话层与语音链路（抽象说明）

- `dial.DialProvider`：`Dial(ctx, task, number, opening) (CallResult, error)`。
  MVP 实现 `MockDialProvider`：按号码哈希确定性出结果——约 60% 接通
  （4–10 轮逐字稿、意向 A–F 加权随机、时长 30–180s），其余未接/忙/空号；
  结果写入 `call_records` 与 `transcript_turns`。
  接真实线路（SIP/VOS/云呼叫中心/Twilio）时只需新增一个实现并在
  `cmd/server/main.go` 替换 `dial.NewMockDialProvider(llm)` 这一行。
- `voice.LLMProvider / ASRProvider / TTSProvider`：OpenAI 兼容 HTTP 客户端；
  无 key 时用 Mock，并在日志（`voice: ... using MockLLM`）、`/healthz`
  （`voice_llm_mock:true`）、通话记录（`simulated:true`）三处可分辨。
  配了 LLM key 后，Mock 拨打的客户回复会尝试走真实 LLM 生成，失败则回落
  到内置模拟回复。

## 冒烟测试

```bash
# 方式一：服务已在跑
BASE_URL=http://localhost:8080 ./scripts/smoke.sh
# 方式二：脚本顺带起服务（需 DATABASE_URL/REDIS_URL 可连）
./scripts/smoke.sh --start-server
```

## 已知限制（MVP）

- 拨打是模拟的，不产生真实通话、不产生真实费用；`account/data` 的余额取租户
  表、消费为按 0.12 元/分钟的**估算**（响应里明确标注 `cost_estimate_is_mock`），
  无真实账单表。
- CSV 导入不支持 XLSX；导入为同步执行，大文件建议后续改异步。
- Redis 目前只用于健康检查，未做缓存/队列；任务调度在进程内 worker。
- 无短信验证码登录、无 WebSocket 实时监控、无质检/CRM/线路管理（后续阶段）。
