// Package store owns the PostgreSQL pool, migrations and seed data.
package store

import (
	"context"
	"fmt"
	"log"
	"sort"

	"aicc-replica/backend/internal/auth"
	"aicc-replica/backend/migrations"

	"github.com/jackc/pgx/v5/pgxpool"
)

type Store struct {
	Pool *pgxpool.Pool
}

func New(ctx context.Context, databaseURL string) (*Store, error) {
	cfg, err := pgxpool.ParseConfig(databaseURL)
	if err != nil {
		return nil, fmt.Errorf("parse DATABASE_URL: %w", err)
	}
	cfg.MaxConns = 20
	pool, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		return nil, err
	}
	if err := pool.Ping(ctx); err != nil {
		return nil, fmt.Errorf("ping database: %w", err)
	}
	s := &Store{Pool: pool}
	if err := s.Migrate(ctx); err != nil {
		return nil, err
	}
	if err := s.Seed(ctx); err != nil {
		return nil, err
	}
	return s, nil
}

func (s *Store) Migrate(ctx context.Context) error {
	if _, err := s.Pool.Exec(ctx, `CREATE TABLE IF NOT EXISTS schema_migrations (
		version TEXT PRIMARY KEY, applied_at TIMESTAMPTZ NOT NULL DEFAULT NOW())`); err != nil {
		return fmt.Errorf("create schema_migrations: %w", err)
	}
	entries, err := migrations.FS.ReadDir(".")
	if err != nil {
		return err
	}
	names := make([]string, 0, len(entries))
	for _, e := range entries {
		names = append(names, e.Name())
	}
	sort.Strings(names)
	for _, name := range names {
		var done bool
		err := s.Pool.QueryRow(ctx,
			`SELECT EXISTS (SELECT 1 FROM schema_migrations WHERE version=$1)`, name).Scan(&done)
		if err != nil {
			return fmt.Errorf("check migration %s: %w", name, err)
		}
		if done {
			continue
		}
		sql, err := migrations.FS.ReadFile(name)
		if err != nil {
			return err
		}
		if _, err := s.Pool.Exec(ctx, string(sql)); err != nil {
			return fmt.Errorf("apply migration %s: %w", name, err)
		}
		if _, err := s.Pool.Exec(ctx,
			`INSERT INTO schema_migrations(version) VALUES($1) ON CONFLICT DO NOTHING`, name); err != nil {
			return err
		}
		log.Printf("migration applied: %s", name)
	}
	return nil
}

// Seed creates the default tenant + admin + intention tags + 2 sample agents
// + 1 sample task with 10 numbers, idempotently, on first startup.
func (s *Store) Seed(ctx context.Context) error {
	tx, err := s.Pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)

	var tenantID string
	err = tx.QueryRow(ctx,
		`SELECT id FROM tenants WHERE name=$1`, "默认租户").Scan(&tenantID)
	if err != nil {
		err = tx.QueryRow(ctx,
			`INSERT INTO tenants(name, brand_name, domain, plan) VALUES($1,$2,$3,'free') RETURNING id`,
			"默认租户", "AICC 外呼", "").Scan(&tenantID)
		if err != nil {
			return fmt.Errorf("seed tenant: %w", err)
		}
		log.Printf("seed: created default tenant %s", tenantID)
	}

	var adminExists bool
	err = tx.QueryRow(ctx,
		`SELECT EXISTS (SELECT 1 FROM users WHERE tenant_id=$1 AND phone=$2)`,
		tenantID, "13800000000").Scan(&adminExists)
	if err != nil {
		return err
	}
	if !adminExists {
		hash, err := auth.HashPassword("Admin123456")
		if err != nil {
			return err
		}
		if _, err := tx.Exec(ctx,
			`INSERT INTO users(tenant_id, phone, password_hash, name, role) VALUES($1,$2,$3,$4,'admin')`,
			tenantID, "13800000000", hash, "管理员"); err != nil {
			return fmt.Errorf("seed admin: %w", err)
		}
		log.Printf("seed: created admin 13800000000")
	}

	// Intention tags A–F.
	tags := []struct{ key, name, desc, color string }{
		{"A", "A类-高意向", "明确有需求，近期可成交", "#f5222d"},
		{"B", "B类-有意向", "有需求，需跟进", "#fa8c16"},
		{"C", "C类-一般意向", "有兴趣，待培育", "#faad14"},
		{"D", "D类-低意向", "暂时无需求", "#1890ff"},
		{"E", "E类-无意向", "明确拒绝", "#8c8c8c"},
		{"F", "F类-无效", "空号/错号/无法接通", "#bfbfbf"},
	}
	for _, t := range tags {
		if _, err := tx.Exec(ctx,
			`INSERT INTO intention_tags(tenant_id, key, name, description, color)
			 VALUES($1,$2,$3,$4,$5) ON CONFLICT (tenant_id, key) DO NOTHING`,
			tenantID, t.key, t.name, t.desc, t.color); err != nil {
			return fmt.Errorf("seed intention tag %s: %w", t.key, err)
		}
	}

	// Sample agents (only when the tenant has no agents yet).
	var agentCount int
	if err := tx.QueryRow(ctx,
		`SELECT COUNT(*) FROM agents WHERE tenant_id=$1`, tenantID).Scan(&agentCount); err != nil {
		return err
	}
	if agentCount == 0 {
		samples := []struct {
			name, desc, prompt, opening string
		}{
			{
				"贷款顾问小安",
				"面向小微企业主的贷款产品介绍智能体，介绍额度、利率与申请流程。",
				"你是一名专业的贷款顾问小安，代表 XX 金融服务公司致电客户。请用简洁、礼貌、专业的中文介绍贷款产品：最高额度 50 万元、年化利率 3.6% 起、线上申请最快当天放款。不要承诺确定能批贷；客户问到额度审批、征信等问题时，如实说明以系统审核为准；客户明确拒绝时礼貌结束通话并致谢。通话开始必须表明你是 AI 语音助手。",
				"您好，我是 XX 金融的 AI 语音助手小安，打扰您一分钟可以吗？我们最近推出了一款面向小微企业主的贷款产品，最高额度 50 万、年化 3.6% 起，想跟您简单介绍一下。",
			},
			{
				"ISO 认证顾问",
				"面向企业负责人的 ISO 9001 / ISO 14001 认证咨询智能体。",
				"你是一名 ISO 认证咨询顾问，代表认证服务机构致电企业负责人。请用专业、简洁的中文介绍 ISO 9001 质量管理体系认证与 ISO 14001 环境管理体系认证：帮助企业提升管理、满足招投标要求，认证周期通常 1-3 个月。不要承诺包过；客户问到费用与流程时，给出区间与步骤，并建议安排专人回访。通话开始必须表明你是 AI 语音助手。",
				"您好，我是认证服务机构的 AI 语音助手，打扰您一分钟可以吗？想跟您介绍一下 ISO 9001 质量管理体系认证，很多企业靠它拿到了招投标的入场资格。",
			},
		}
		for _, a := range samples {
			var agentID string
			err := tx.QueryRow(ctx,
				`INSERT INTO agents(tenant_id, name, description, call_type, locale, status, publish_status)
				 VALUES($1,$2,$3,'outbound','zh-CN','enabled',1) RETURNING id`,
				tenantID, a.name, a.desc).Scan(&agentID)
			if err != nil {
				return fmt.Errorf("seed agent %s: %w", a.name, err)
			}
			if _, err := tx.Exec(ctx,
				`INSERT INTO agent_prompts(agent_id, system_prompt, opening_mode, opening_content)
				 VALUES($1,$2,'preset',$3)`,
				agentID, a.prompt, a.opening); err != nil {
				return err
			}
			if _, err := tx.Exec(ctx,
				`INSERT INTO agent_engine_configs(agent_id, asr, llm, tts, advanced) VALUES($1,
				 '{"engine":"default","language":"zh-CN","vad":true,"hotword_enabled":false}'::jsonb,
				 '{"model":"default","temperature":0.7,"top_p":0.9,"context_turns":10,"max_tokens":1024,"web_search":false}'::jsonb,
				 '{"engine":"default","voice":"xiaochun","speed":1.0,"pitch":1.0,"volume":1.0}'::jsonb,
				 '{"tolerance_time":3,"interrupt_enabled":true,"max_call_duration_sec":300}'::jsonb)`,
				agentID); err != nil {
				return err
			}
			log.Printf("seed: created sample agent %s (%s)", a.name, agentID)
		}
	}

	// Sample task with 10 numbers (only when the tenant has no tasks yet).
	var taskCount int
	if err := tx.QueryRow(ctx,
		`SELECT COUNT(*) FROM tasks WHERE tenant_id=$1`, tenantID).Scan(&taskCount); err != nil {
		return err
	}
	if taskCount == 0 {
		var agentID string
		_ = tx.QueryRow(ctx,
			`SELECT id FROM agents WHERE tenant_id=$1 ORDER BY created_at LIMIT 1`,
			tenantID).Scan(&agentID)
		var taskID string
		err := tx.QueryRow(ctx,
			`INSERT INTO tasks(tenant_id, name, call_type, task_type, agent_id, status, active, max_concurrency, cps, remark)
			 VALUES($1,'示例任务-贷款产品推广','outbound',7,$2,'draft',false,5,1,'种子示例任务，号码为虚构测试号')
			 RETURNING id`, tenantID, agentID).Scan(&taskID)
		if err != nil {
			return fmt.Errorf("seed task: %w", err)
		}
		for i := 1; i <= 10; i++ {
			phone := fmt.Sprintf("139000000%02d", i)
			if _, err := tx.Exec(ctx,
				`INSERT INTO task_numbers(task_id, phone, name, company) VALUES($1,$2,$3,$4)
				 ON CONFLICT (task_id, phone) DO NOTHING`,
				taskID, phone, fmt.Sprintf("示例客户%02d", i), "示例公司"); err != nil {
				return err
			}
		}
		log.Printf("seed: created sample task %s with 10 numbers", taskID)
	}

	return tx.Commit(ctx)
}

// TenantBalance returns the tenant's stored balance (cents).
func (s *Store) TenantBalance(ctx context.Context, tenantID string) (int64, error) {
	var bal int64
	err := s.Pool.QueryRow(ctx, `SELECT balance_cents FROM tenants WHERE id=$1`, tenantID).Scan(&bal)
	return bal, err
}
