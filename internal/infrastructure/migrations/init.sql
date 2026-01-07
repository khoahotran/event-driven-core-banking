CREATE TABLE events (
    id BIGSERIAL NOT NULL UNIQUE, -- Global sequence for polling
    aggregate_id UUID NOT NULL,
    sequence BIGINT NOT NULL,
    event_type VARCHAR(50) NOT NULL,
    payload JSONB NOT NULL,
    metadata JSONB NOT NULL,
    created_at TIMESTAMPTZ DEFAULT NOW(),
    PRIMARY KEY (aggregate_id, sequence) -- Khoá chính composite đảm bảo Consistency
);


-- Bảng này chỉ dùng để ĐỌC (Query Side)
CREATE TABLE account_projections (
    account_id UUID PRIMARY KEY,
    owner VARCHAR(255) NOT NULL,
    balance BIGINT NOT NULL DEFAULT 0,
    is_frozen BOOLEAN NOT NULL DEFAULT FALSE,
    last_sequence BIGINT NOT NULL, -- Cực kỳ quan trọng để check Idempotency
    updated_at TIMESTAMPTZ DEFAULT NOW()
);

-- Index nếu cần sort hoặc search
CREATE INDEX idx_owner ON account_projections(owner);

CREATE TABLE snapshots (
    aggregate_id UUID PRIMARY KEY,
    version BIGINT NOT NULL,
    state JSONB NOT NULL,
    created_at TIMESTAMPTZ DEFAULT NOW()
);

CREATE TABLE worker_checkpoints (
    worker_id VARCHAR(50) PRIMARY KEY,
    last_sequence BIGINT NOT NULL, -- The global ID of the last processed event
    updated_at TIMESTAMPTZ DEFAULT NOW()
    updated_at TIMESTAMPTZ DEFAULT NOW()
);

-- Optimization 1: O(1) Idempotency Check
CREATE TABLE processed_commands (
    command_id VARCHAR(255) PRIMARY KEY,
    aggregate_id UUID NOT NULL,
    created_at TIMESTAMPTZ DEFAULT NOW()
);

-- Optimization 2: Real-time Event Push (Notify Channel)
CREATE OR REPLACE FUNCTION notify_event() RETURNS TRIGGER AS $$
BEGIN
    PERFORM pg_notify('events_channel', NEW.id::text);
    RETURN NEW;
END;
$$ LANGUAGE plpgsql;

CREATE TRIGGER trg_notify_event
AFTER INSERT ON events
FOR EACH ROW EXECUTE FUNCTION notify_event();