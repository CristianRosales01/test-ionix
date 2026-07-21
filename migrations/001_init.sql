CREATE EXTENSION IF NOT EXISTS pgcrypto;

CREATE TABLE roles (
    id          SMALLSERIAL PRIMARY KEY,
    code        VARCHAR(30) NOT NULL UNIQUE,
    name        VARCHAR(80) NOT NULL,
    created_at  TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE TABLE users (
    id                      UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    username                VARCHAR(80) NOT NULL UNIQUE,
    full_name               VARCHAR(160) NOT NULL,
    password_hash           VARCHAR(255) NOT NULL,
    must_change_password    BOOLEAN NOT NULL DEFAULT TRUE,
    active                  BOOLEAN NOT NULL DEFAULT TRUE,
    created_at              TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at              TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE TABLE user_roles (
    user_id     UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    role_id     SMALLINT NOT NULL REFERENCES roles(id) ON DELETE RESTRICT,
    created_at  TIMESTAMPTZ NOT NULL DEFAULT now(),
    PRIMARY KEY (user_id, role_id)
);

CREATE TYPE task_status AS ENUM (
    'ASSIGNED',
    'IN_PROGRESS',
    'ON_HOLD',
    'COMPLETED_SUCCESS',
    'COMPLETED_ERROR'
);

CREATE TABLE tasks (
    id          UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    title       VARCHAR(200) NOT NULL,
    description TEXT NOT NULL,
    due_date    TIMESTAMPTZ NOT NULL,
    status      task_status NOT NULL DEFAULT 'ASSIGNED',
    created_by  UUID NOT NULL REFERENCES users(id) ON DELETE RESTRICT,
    created_at  TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at  TIMESTAMPTZ NOT NULL DEFAULT now(),
    CONSTRAINT ck_tasks_title_not_blank CHECK (btrim(title) <> '')
);

CREATE TABLE user_tasks (
    user_id      UUID NOT NULL REFERENCES users(id) ON DELETE RESTRICT,
    task_id      UUID NOT NULL REFERENCES tasks(id) ON DELETE CASCADE,
    assigned_by  UUID NOT NULL REFERENCES users(id) ON DELETE RESTRICT,
    assigned_at  TIMESTAMPTZ NOT NULL DEFAULT now(),
    PRIMARY KEY (user_id, task_id),
    CONSTRAINT uq_user_tasks_single_assignee UNIQUE (task_id)
);

CREATE TABLE sessions (
    id          UUID PRIMARY KEY,
    user_id     UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    token_hash  CHAR(64) NOT NULL UNIQUE,
    expires_at  TIMESTAMPTZ NOT NULL,
    revoked_at  TIMESTAMPTZ,
    created_at  TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE TABLE task_comments (
    id          UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    task_id     UUID NOT NULL REFERENCES tasks(id) ON DELETE CASCADE,
    user_id     UUID NOT NULL REFERENCES users(id) ON DELETE RESTRICT,
    comment     TEXT NOT NULL,
    created_at  TIMESTAMPTZ NOT NULL DEFAULT now(),
    CONSTRAINT ck_task_comments_not_blank CHECK (btrim(comment) <> '')
);

CREATE INDEX idx_user_tasks_user_id ON user_tasks(user_id);
CREATE INDEX idx_tasks_due_date ON tasks(due_date);
CREATE INDEX idx_tasks_status ON tasks(status);
CREATE INDEX idx_task_comments_task_id_created_at ON task_comments(task_id, created_at);
CREATE INDEX idx_sessions_active_user ON sessions(user_id, expires_at) WHERE revoked_at IS NULL;

INSERT INTO roles(code, name) VALUES
('ADMINISTRATOR', 'Administrator'),
('EXECUTOR', 'Executor'),
('AUDITOR', 'Auditor');

-- Development-only initial password: Admin123!
INSERT INTO users(username, full_name, password_hash, must_change_password)
VALUES ('admin', 'Initial Administrator', crypt('Admin123!', gen_salt('bf', 12)), TRUE);

INSERT INTO user_roles(user_id, role_id)
SELECT u.id, r.id
FROM users u
CROSS JOIN roles r
WHERE u.username = 'admin' AND r.code = 'ADMINISTRATOR';
