-- +goose Up
ALTER TABLE ai_settings ADD COLUMN send_logs INTEGER NOT NULL DEFAULT 1 CHECK (send_logs IN (0, 1));
ALTER TABLE ai_settings ADD COLUMN mask_secrets INTEGER NOT NULL DEFAULT 1 CHECK (mask_secrets IN (0, 1));
ALTER TABLE ai_settings ADD COLUMN send_ips INTEGER NOT NULL DEFAULT 0 CHECK (send_ips IN (0, 1));
ALTER TABLE ai_settings ADD COLUMN monthly_usd INTEGER NOT NULL DEFAULT 50 CHECK (monthly_usd >= 0);
ALTER TABLE ai_settings ADD COLUMN per_user_daily INTEGER NOT NULL DEFAULT 50 CHECK (per_user_daily >= 1);

-- The result of the last request to the provider; error is a message with a key and parameters.
ALTER TABLE ai_providers ADD COLUMN checked_at INTEGER;
ALTER TABLE ai_providers ADD COLUMN error TEXT CHECK (error IS NULL OR json_valid(error));

-- The setup of the earlier versions offered models that their providers have replaced since.
UPDATE ai_settings SET model_id = 'claude-opus-5-6' WHERE model_provider = 'anthropic' AND model_id = 'claude-opus-5-5';
UPDATE ai_settings SET model_id = 'claude-sonnet-5-6' WHERE model_provider = 'anthropic' AND model_id = 'claude-sonnet-5-5';
UPDATE ai_settings SET model_id = 'gpt-6.2-sol' WHERE model_provider = 'openai' AND model_id = 'gpt-5';
UPDATE ai_settings SET model_id = 'gpt-6-luna' WHERE model_provider = 'openai' AND model_id = 'gpt-5-mini';
UPDATE ai_settings SET model_id = 'gemini-4-carbon' WHERE model_provider = 'google' AND model_id = 'gemini-2.5-pro';
UPDATE ai_settings SET model_id = 'gemini-helium' WHERE model_provider = 'google' AND model_id = 'gemini-2.5-flash';
UPDATE ai_settings SET fast_model_id = 'gpt-6-luna' WHERE fast_provider = 'openai' AND fast_model_id = 'gpt-5-mini';
UPDATE ai_settings SET fast_model_id = 'gemini-3.5-flash-lite' WHERE fast_provider = 'google' AND fast_model_id = 'gemini-2.5-flash';

-- Chats belong to one person: nobody else sees them, not even an owner.
CREATE TABLE ai_chats (
    id         TEXT PRIMARY KEY,
    org_id     TEXT NOT NULL REFERENCES orgs (id) ON DELETE CASCADE,
    user_id    TEXT NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    title      TEXT NOT NULL,
    created_at INTEGER NOT NULL,
    updated_at INTEGER NOT NULL
) STRICT;
CREATE INDEX ai_chats_person ON ai_chats (org_id, user_id, updated_at);
CREATE INDEX ai_chats_age ON ai_chats (updated_at);

CREATE TABLE ai_messages (
    id          TEXT PRIMARY KEY,
    chat_id     TEXT NOT NULL REFERENCES ai_chats (id) ON DELETE CASCADE,
    role        TEXT NOT NULL CHECK (role IN ('user', 'assistant')),
    status      TEXT NOT NULL CHECK (status IN ('running', 'done', 'stopped', 'error')),
    text        TEXT NOT NULL DEFAULT '',  -- a question, or an answer as the model wrote it
    reasoning   TEXT NOT NULL DEFAULT '',
    steps       TEXT NOT NULL DEFAULT '[]' CHECK (json_valid(steps)),
    blocks      TEXT NOT NULL DEFAULT '[]' CHECK (json_valid(blocks)),
    model       TEXT NOT NULL DEFAULT '',
    usage       TEXT NOT NULL DEFAULT '{}' CHECK (json_valid(usage)),
    error       TEXT CHECK (error IS NULL OR json_valid(error)),
    created_at  INTEGER NOT NULL,
    finished_at INTEGER
) STRICT;
CREATE INDEX ai_messages_chat ON ai_messages (chat_id, id);
CREATE INDEX ai_messages_running ON ai_messages (status) WHERE status = 'running';

-- A day is a date in the time zone of the organization. There is no reference to users: the money
-- stays spent after a person is gone.
CREATE TABLE ai_usage (
    org_id   TEXT NOT NULL REFERENCES orgs (id) ON DELETE CASCADE,
    user_id  TEXT NOT NULL,
    day      TEXT NOT NULL,
    usd      REAL NOT NULL DEFAULT 0,
    requests INTEGER NOT NULL DEFAULT 0,
    PRIMARY KEY (org_id, user_id, day)
) STRICT, WITHOUT ROWID;

-- +goose Down
DROP TABLE ai_usage;
DROP TABLE ai_messages;
DROP TABLE ai_chats;
ALTER TABLE ai_providers DROP COLUMN error;
ALTER TABLE ai_providers DROP COLUMN checked_at;
ALTER TABLE ai_settings DROP COLUMN per_user_daily;
ALTER TABLE ai_settings DROP COLUMN monthly_usd;
ALTER TABLE ai_settings DROP COLUMN send_ips;
ALTER TABLE ai_settings DROP COLUMN mask_secrets;
ALTER TABLE ai_settings DROP COLUMN send_logs;
