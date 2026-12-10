-- AICC replica MVP schema (PostgreSQL 16)
-- Based on plan §4.1 MVP subset. All business tables carry tenant_id.
-- Migrations are applied in filename order at server startup.

CREATE TABLE IF NOT EXISTS schema_migrations (
    version TEXT PRIMARY KEY,
    applied_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

-- Keep updated_at fresh on UPDATE.
CREATE OR REPLACE FUNCTION set_updated_at() RETURNS TRIGGER AS $$
BEGIN
    NEW.updated_at = NOW();
    RETURN NEW;
END;
$$ LANGUAGE plpgsql;

-- Tenants (white-label / multi-tenant root)
CREATE TABLE IF NOT EXISTS tenants (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    name TEXT NOT NULL,
    domain TEXT,
    brand_name TEXT,
    logo_url TEXT,
    primary_color TEXT DEFAULT '#1677ff',
    plan TEXT NOT NULL DEFAULT 'free',
    status TEXT NOT NULL DEFAULT 'active',
    balance_cents BIGINT NOT NULL DEFAULT 100000,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
DROP TRIGGER IF EXISTS tenants_updated_at ON tenants;
CREATE TRIGGER tenants_updated_at BEFORE UPDATE ON tenants
    FOR EACH ROW EXECUTE FUNCTION set_updated_at();

CREATE TABLE IF NOT EXISTS users (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id UUID NOT NULL REFERENCES tenants(id) ON DELETE CASCADE,
    phone TEXT NOT NULL,
    password_hash TEXT NOT NULL,
    name TEXT NOT NULL DEFAULT '',
    role TEXT NOT NULL DEFAULT 'admin',
    status TEXT NOT NULL DEFAULT 'active',
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    UNIQUE (tenant_id, phone)
);
CREATE INDEX IF NOT EXISTS idx_users_tenant ON users(tenant_id);
DROP TRIGGER IF EXISTS users_updated_at ON users;
CREATE TRIGGER users_updated_at BEFORE UPDATE ON users
    FOR EACH ROW EXECUTE FUNCTION set_updated_at();

-- Voice agents (3.0)
CREATE TABLE IF NOT EXISTS agents (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id UUID NOT NULL REFERENCES tenants(id) ON DELETE CASCADE,
    name TEXT NOT NULL,
    description TEXT NOT NULL DEFAULT '',
    call_type TEXT NOT NULL DEFAULT 'outbound' CHECK (call_type IN ('outbound','inbound')),
    locale TEXT NOT NULL DEFAULT 'zh-CN',
    status TEXT NOT NULL DEFAULT 'enabled' CHECK (status IN ('enabled','disabled')),
    -- publish_status: 0=unpublished, 1=published, 2=publish failed, 3=modified/unpublished
    publish_status INT NOT NULL DEFAULT 0,
    version INT NOT NULL DEFAULT 1,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
CREATE INDEX IF NOT EXISTS idx_agents_tenant ON agents(tenant_id);
DROP TRIGGER IF EXISTS agents_updated_at ON agents;
CREATE TRIGGER agents_updated_at BEFORE UPDATE ON agents
    FOR EACH ROW EXECUTE FUNCTION set_updated_at();

CREATE TABLE IF NOT EXISTS agent_prompts (
    agent_id UUID PRIMARY KEY REFERENCES agents(id) ON DELETE CASCADE,
    system_prompt TEXT NOT NULL DEFAULT '',
    opening_mode TEXT NOT NULL DEFAULT 'preset' CHECK (opening_mode IN ('preset','realtime')),
    opening_content TEXT NOT NULL DEFAULT '',
    version INT NOT NULL DEFAULT 1,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE TABLE IF NOT EXISTS agent_engine_configs (
    agent_id UUID PRIMARY KEY REFERENCES agents(id) ON DELETE CASCADE,
    asr JSONB NOT NULL DEFAULT '{}'::jsonb,
    llm JSONB NOT NULL DEFAULT '{}'::jsonb,
    tts JSONB NOT NULL DEFAULT '{}'::jsonb,
    advanced JSONB NOT NULL DEFAULT '{}'::jsonb,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

-- Skill bindings. Template catalogue is fixed in code (5 hangup skills);
-- template_id is the template key, skill id (binding) differs from template id.
CREATE TABLE IF NOT EXISTS agent_skills (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    agent_id UUID NOT NULL REFERENCES agents(id) ON DELETE CASCADE,
    template_id TEXT NOT NULL,
    name TEXT NOT NULL,
    enabled BOOLEAN NOT NULL DEFAULT TRUE,
    config JSONB NOT NULL DEFAULT '{}'::jsonb,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    UNIQUE (agent_id, template_id)
);
CREATE INDEX IF NOT EXISTS idx_agent_skills_agent ON agent_skills(agent_id);

-- Outbound / inbound tasks
CREATE TABLE IF NOT EXISTS tasks (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id UUID NOT NULL REFERENCES tenants(id) ON DELETE CASCADE,
    name TEXT NOT NULL,
    call_type TEXT NOT NULL DEFAULT 'outbound' CHECK (call_type IN ('outbound','inbound')),
    task_type INT NOT NULL DEFAULT 7,
    agent_id UUID REFERENCES agents(id) ON DELETE SET NULL,
    status TEXT NOT NULL DEFAULT 'draft' CHECK (status IN ('draft','running','paused','finished')),
    active BOOLEAN NOT NULL DEFAULT FALSE,
    max_concurrency INT NOT NULL DEFAULT 5,
    cps INT NOT NULL DEFAULT 1,
    dial_interval_ms INT NOT NULL DEFAULT 500,
    start_time TIMESTAMPTZ,
    stop_time TIMESTAMPTZ,
    remark TEXT NOT NULL DEFAULT '',
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
CREATE INDEX IF NOT EXISTS idx_tasks_tenant ON tasks(tenant_id);
DROP TRIGGER IF EXISTS tasks_updated_at ON tasks;
CREATE TRIGGER tasks_updated_at BEFORE UPDATE ON tasks
    FOR EACH ROW EXECUTE FUNCTION set_updated_at();

CREATE TABLE IF NOT EXISTS task_numbers (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    task_id UUID NOT NULL REFERENCES tasks(id) ON DELETE CASCADE,
    phone TEXT NOT NULL,
    name TEXT NOT NULL DEFAULT '',
    company TEXT NOT NULL DEFAULT '',
    status TEXT NOT NULL DEFAULT 'pending'
        CHECK (status IN ('pending','called','answered','no_answer','busy','invalid')),
    call_id UUID,
    call_time TIMESTAMPTZ,
    duration INT NOT NULL DEFAULT 0,
    hangup_reason TEXT NOT NULL DEFAULT '',
    intention_tag TEXT NOT NULL DEFAULT '',
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    UNIQUE (task_id, phone)
);
CREATE INDEX IF NOT EXISTS idx_task_numbers_task ON task_numbers(task_id);
CREATE INDEX IF NOT EXISTS idx_task_numbers_phone ON task_numbers(phone);
DROP TRIGGER IF EXISTS task_numbers_updated_at ON task_numbers;
CREATE TRIGGER task_numbers_updated_at BEFORE UPDATE ON task_numbers
    FOR EACH ROW EXECUTE FUNCTION set_updated_at();

-- Lines (dial resources; MVP: minimal table so tasks can reference lines later)
CREATE TABLE IF NOT EXISTS lines (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id UUID NOT NULL REFERENCES tenants(id) ON DELETE CASCADE,
    name TEXT NOT NULL,
    type TEXT NOT NULL DEFAULT 'sip',
    max_concurrency INT NOT NULL DEFAULT 10,
    operator TEXT NOT NULL DEFAULT '',
    status TEXT NOT NULL DEFAULT 'active',
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
CREATE INDEX IF NOT EXISTS idx_lines_tenant ON lines(tenant_id);

CREATE TABLE IF NOT EXISTS call_records (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    task_id UUID NOT NULL REFERENCES tasks(id) ON DELETE CASCADE,
    number_id UUID REFERENCES task_numbers(id) ON DELETE SET NULL,
    tenant_id UUID NOT NULL REFERENCES tenants(id) ON DELETE CASCADE,
    phone TEXT NOT NULL,
    start_at TIMESTAMPTZ NOT NULL,
    answer_at TIMESTAMPTZ,
    end_at TIMESTAMPTZ NOT NULL,
    duration INT NOT NULL DEFAULT 0,
    rounds INT NOT NULL DEFAULT 0,
    recording_url TEXT NOT NULL DEFAULT '',
    intention_tag TEXT NOT NULL DEFAULT '',
    intention_log TEXT NOT NULL DEFAULT '',
    hangup_reason TEXT NOT NULL DEFAULT '',
    qc_result JSONB NOT NULL DEFAULT '{}'::jsonb,
    -- true when the transcript/call was produced by the mock provider
    simulated BOOLEAN NOT NULL DEFAULT TRUE,
    dial_provider TEXT NOT NULL DEFAULT 'mock',
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
CREATE INDEX IF NOT EXISTS idx_call_records_task ON call_records(task_id);
CREATE INDEX IF NOT EXISTS idx_call_records_tenant ON call_records(tenant_id);
CREATE INDEX IF NOT EXISTS idx_call_records_phone ON call_records(phone);
CREATE INDEX IF NOT EXISTS idx_call_records_start ON call_records(start_at);
CREATE INDEX IF NOT EXISTS idx_call_records_intention ON call_records(intention_tag);

CREATE TABLE IF NOT EXISTS transcript_turns (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    record_id UUID NOT NULL REFERENCES call_records(id) ON DELETE CASCADE,
    seq INT NOT NULL,
    role TEXT NOT NULL CHECK (role IN ('ai','customer')),
    text TEXT NOT NULL,
    start_ms INT NOT NULL DEFAULT 0,
    end_ms INT NOT NULL DEFAULT 0
);
CREATE INDEX IF NOT EXISTS idx_transcript_record ON transcript_turns(record_id, seq);

CREATE TABLE IF NOT EXISTS intention_tags (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id UUID NOT NULL REFERENCES tenants(id) ON DELETE CASCADE,
    key TEXT NOT NULL,
    name TEXT NOT NULL,
    description TEXT NOT NULL DEFAULT '',
    color TEXT NOT NULL DEFAULT '#888888',
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    UNIQUE (tenant_id, key)
);
CREATE INDEX IF NOT EXISTS idx_intention_tags_tenant ON intention_tags(tenant_id);
