-- 身份：不属于某个 project，不启用行级安全，由 service 负责校验。
CREATE TABLE workspace (
    id         bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    name       text        NOT NULL,
    created_at timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE app_user (
    id         bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    email      text        NOT NULL,
    name       text        NOT NULL,
    is_active  boolean     NOT NULL DEFAULT true,
    created_at timestamptz NOT NULL DEFAULT now()
);
CREATE UNIQUE INDEX app_user_email_uq ON app_user (lower(email));

-- 一个人可由多个登录来源识别。接单点登录只需增加 provider，不改用户表。
CREATE TABLE user_identity (
    provider   text        NOT NULL,
    subject    text        NOT NULL,
    user_id    bigint      NOT NULL REFERENCES app_user,
    created_at timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (provider, subject)
);

CREATE TABLE user_session (
    token_digest text        PRIMARY KEY,
    user_id      bigint      NOT NULL REFERENCES app_user,
    expires_at   timestamptz NOT NULL,
    created_at   timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE project (
    id            bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    workspace_id  bigint      NOT NULL REFERENCES workspace,
    key           text        NOT NULL CHECK (key ~ '^[A-Z][A-Z0-9]{1,9}$'),
    name          text        NOT NULL,
    brief         text        NOT NULL DEFAULT '',
    is_archived   boolean     NOT NULL DEFAULT false,
    lease_minutes integer     NOT NULL DEFAULT 240 CHECK (lease_minutes BETWEEN 5 AND 10080),
    -- 到期后再过多少分钟自动释放。空值表示只提醒，由管理者释放。
    release_after_minutes integer CHECK (release_after_minutes BETWEEN 1 AND 43200),
    -- {"shared_paths":[...],"wide_paths":[...]}
    settings      jsonb       NOT NULL DEFAULT '{}',
    revision      integer     NOT NULL DEFAULT 1,
    task_seq      bigint      NOT NULL DEFAULT 0,
    event_seq     bigint      NOT NULL DEFAULT 0,
    created_at    timestamptz NOT NULL DEFAULT now(),
    updated_at    timestamptz NOT NULL DEFAULT now(),
    UNIQUE (workspace_id, key)
);

CREATE TABLE member (
    project_id bigint      NOT NULL REFERENCES project,
    user_id    bigint      NOT NULL REFERENCES app_user,
    role       text        NOT NULL CHECK (role IN ('owner', 'approver', 'member', 'viewer')),
    created_at timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (project_id, user_id)
);
CREATE INDEX member_user_ix ON member (user_id);

-- 每个 AI 身份只属于一个 project，代表一个人。权限取自身范围与此人角色的交集。
CREATE TABLE agent (
    id         bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    project_id bigint      NOT NULL REFERENCES project,
    user_id    bigint      NOT NULL REFERENCES app_user,
    name       text        NOT NULL,
    scopes     text        NOT NULL,
    is_active  boolean     NOT NULL DEFAULT true,
    last_seen_at timestamptz,
    created_at timestamptz NOT NULL DEFAULT now()
);
CREATE UNIQUE INDEX agent_name_uq ON agent (project_id, lower(name)) WHERE is_active;

CREATE TABLE agent_token (
    id           bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    agent_id     bigint      NOT NULL REFERENCES agent,
    token_digest text        NOT NULL UNIQUE,
    hint         text        NOT NULL,
    expires_at   timestamptz NOT NULL,
    revoked_at   timestamptz,
    created_at   timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX agent_token_agent_ix ON agent_token (agent_id);

-- 以下各表都属于某个 project，启用行级安全。
CREATE TABLE task_group (
    project_id bigint      NOT NULL REFERENCES project,
    key        text        NOT NULL CHECK (key ~ '^[a-z][a-z0-9-]{1,30}$'),
    title      text        NOT NULL,
    rank       integer     NOT NULL,
    goal       text        NOT NULL,
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (project_id, key)
);

-- stage 是平台固定的占用阶段；status 是流程状态，第二阶段由 project 配置。
CREATE TABLE task (
    id              bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    project_id      bigint      NOT NULL REFERENCES project,
    key             text        NOT NULL CHECK (key ~ '^[A-Za-z0-9][A-Za-z0-9-]{0,39}$'),
    type            text        NOT NULL DEFAULT 'task',
    title           text        NOT NULL,
    goal            text        NOT NULL DEFAULT '',
    acceptance      jsonb       NOT NULL DEFAULT '[]' CHECK (jsonb_typeof(acceptance) = 'array'),
    next_step       text        NOT NULL DEFAULT '',
    status          text        NOT NULL DEFAULT 'todo',
    stage           text        NOT NULL DEFAULT 'idle' CHECK (stage IN
                    ('idle', 'offered', 'running', 'review', 'accepted', 'stopped', 'blocked', 'merged', 'retired')),
    -- 最近一批的执行者，停写后保留，用来判断不能验收自己的交付。
    holder          text        CHECK (holder ~ '^(user|agent):[0-9]+$'),
    batch           integer     NOT NULL DEFAULT 0,
    tier            text        CHECK (tier IN ('P0', 'P1', 'P2', 'P3')),
    group_key       text,
    position        integer     NOT NULL DEFAULT 50 CHECK (position BETWEEN 0 AND 999),
    priority_reason text        NOT NULL DEFAULT '',
    level           text        CHECK (level IN ('easy', 'split', 'hard')),
    level_note      text        NOT NULL DEFAULT '',
    due_on          date,
    fields          jsonb       NOT NULL DEFAULT '{}' CHECK (jsonb_typeof(fields) = 'object'),
    revision        integer     NOT NULL DEFAULT 1,
    created_by      text        NOT NULL,
    created_at      timestamptz NOT NULL DEFAULT now(),
    updated_at      timestamptz NOT NULL DEFAULT now(),
    UNIQUE (project_id, id),
    FOREIGN KEY (project_id, group_key) REFERENCES task_group (project_id, key)
);
CREATE UNIQUE INDEX task_key_uq ON task (project_id, upper(key));
CREATE INDEX task_stage_ix ON task (project_id, stage);

-- requires：硬前置；related：关联；parent：task 是 target 的子任务。
CREATE TABLE task_link (
    project_id bigint      NOT NULL,
    task_id    bigint      NOT NULL,
    target_id  bigint      NOT NULL,
    kind       text        NOT NULL CHECK (kind IN ('requires', 'related', 'parent')),
    created_at timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (project_id, task_id, target_id, kind),
    FOREIGN KEY (project_id, task_id) REFERENCES task (project_id, id),
    FOREIGN KEY (project_id, target_id) REFERENCES task (project_id, id),
    CHECK (task_id <> target_id)
);
CREATE INDEX task_link_target_ix ON task_link (project_id, target_id);

CREATE TABLE claim (
    id          uuid        PRIMARY KEY DEFAULT gen_random_uuid(),
    project_id  bigint      NOT NULL,
    task_id     bigint      NOT NULL,
    batch       integer     NOT NULL,
    holder      text        NOT NULL,
    offered_by  text,
    started_at  timestamptz,
    lease_until timestamptz NOT NULL,
    reminded_at timestamptz,
    ended_at    timestamptz,
    end_reason  text,
    created_at  timestamptz NOT NULL DEFAULT now(),
    UNIQUE (project_id, id),
    UNIQUE (project_id, task_id, batch),
    FOREIGN KEY (project_id, task_id) REFERENCES task (project_id, id)
);
-- 同一任务同时只有一个有效领取。service 已在事务里检查，这里是第二道防线。
CREATE UNIQUE INDEX claim_active_uq ON claim (project_id, task_id) WHERE ended_at IS NULL;

CREATE TABLE resource_lock (
    id          bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    project_id  bigint      NOT NULL,
    claim_id    uuid        NOT NULL,
    kind        text        NOT NULL,
    res_key     text        NOT NULL,
    -- 按规则允许与别人并领，或与同一次联合领取的其他任务重叠。
    is_shared   boolean     NOT NULL DEFAULT false,
    released_at timestamptz,
    created_at  timestamptz NOT NULL DEFAULT now(),
    FOREIGN KEY (project_id, claim_id) REFERENCES claim (project_id, id)
);
CREATE UNIQUE INDEX resource_lock_active_uq ON resource_lock (project_id, kind, res_key)
    WHERE released_at IS NULL AND NOT is_shared;
CREATE INDEX resource_lock_claim_ix ON resource_lock (project_id, claim_id);

CREATE TABLE event (
    project_id bigint      NOT NULL REFERENCES project,
    seq        bigint      NOT NULL,
    task_id    bigint,
    action     text        NOT NULL,
    actor      text        NOT NULL,
    on_behalf_of bigint    REFERENCES app_user,
    batch      integer,
    revision   integer,
    detail     text        NOT NULL DEFAULT '',
    data       jsonb       NOT NULL DEFAULT '{}',
    created_at timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (project_id, seq),
    FOREIGN KEY (project_id, task_id) REFERENCES task (project_id, id)
);
CREATE INDEX event_task_ix ON event (project_id, task_id, seq);

CREATE TABLE work_note (
    id         bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    project_id bigint      NOT NULL,
    task_id    bigint      NOT NULL,
    event_seq  bigint      NOT NULL,
    author     text        NOT NULL,
    done       text        NOT NULL,
    why        text        NOT NULL DEFAULT '',
    version    text        NOT NULL DEFAULT '',
    blocked    text        NOT NULL DEFAULT '',
    next_step  text        NOT NULL DEFAULT '',
    created_at timestamptz NOT NULL DEFAULT now(),
    UNIQUE (project_id, id),
    FOREIGN KEY (project_id, task_id) REFERENCES task (project_id, id),
    FOREIGN KEY (project_id, event_seq) REFERENCES event (project_id, seq)
);
CREATE INDEX work_note_task_ix ON work_note (project_id, task_id, id);

-- 证据。第一阶段只记文字引用，上传文件以后在这里加存储位置。
CREATE TABLE artifact (
    id         bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    project_id bigint      NOT NULL,
    task_id    bigint      NOT NULL,
    note_id    bigint      NOT NULL,
    kind       text        NOT NULL CHECK (kind IN ('file', 'link', 'commit', 'test', 'other')),
    ref        text        NOT NULL,
    purpose    text        NOT NULL DEFAULT '',
    digest     text        NOT NULL DEFAULT '',
    created_at timestamptz NOT NULL DEFAULT now(),
    FOREIGN KEY (project_id, task_id) REFERENCES task (project_id, id),
    FOREIGN KEY (project_id, note_id) REFERENCES work_note (project_id, id)
);
CREATE INDEX artifact_task_ix ON artifact (project_id, task_id);

CREATE TABLE notification (
    project_id bigint      NOT NULL,
    event_seq  bigint      NOT NULL,
    recipient  text        NOT NULL,
    message    text        NOT NULL,
    read_at    timestamptz,
    created_at timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (project_id, event_seq, recipient),
    FOREIGN KEY (project_id, event_seq) REFERENCES event (project_id, seq)
);
CREATE INDEX notification_unread_ix ON notification (project_id, recipient) WHERE read_at IS NULL;

CREATE TABLE idempotency (
    project_id     bigint      NOT NULL REFERENCES project,
    actor          text        NOT NULL,
    key            text        NOT NULL,
    request_digest text        NOT NULL,
    response       jsonb       NOT NULL,
    created_at     timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (project_id, actor, key)
);

-- 第二道隔离：未声明 project 的连接读不到也写不进任何一行。
CREATE FUNCTION current_projects() RETURNS bigint[] LANGUAGE sql STABLE AS
$$ SELECT string_to_array(nullif(current_setting('app.project_ids', true), ''), ',')::bigint[] $$;

DO $$
DECLARE t text;
BEGIN
    FOREACH t IN ARRAY ARRAY['task_group', 'task', 'task_link', 'claim', 'resource_lock', 'event',
                             'work_note', 'artifact', 'notification', 'idempotency'] LOOP
        EXECUTE format('ALTER TABLE %I ENABLE ROW LEVEL SECURITY', t);
        EXECUTE format('ALTER TABLE %I FORCE ROW LEVEL SECURITY', t);
        EXECUTE format('CREATE POLICY project_scope ON %I USING (project_id = ANY (current_projects()))', t);
    END LOOP;
END $$;

-- 事件只能追加。
CREATE FUNCTION event_is_append_only() RETURNS trigger LANGUAGE plpgsql AS
$$ BEGIN RAISE EXCEPTION 'event is append-only'; END $$;
CREATE TRIGGER event_append_only BEFORE UPDATE OR DELETE ON event
    FOR EACH ROW EXECUTE FUNCTION event_is_append_only();
