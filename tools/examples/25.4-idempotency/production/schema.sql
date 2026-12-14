CREATE TABLE IF NOT EXISTS accounts (
    user_id      text   PRIMARY KEY,
    balance_cent bigint NOT NULL CHECK (balance_cent >= 0)
);

CREATE TABLE IF NOT EXISTS idempotency (
    scope        text        NOT NULL,
    key          text        NOT NULL,
    request_hash text        NOT NULL,
    status       text        NOT NULL CHECK (status IN ('PENDING', 'DONE', 'FAILED')),
    http_status  int,
    response     text,
    expires_at   timestamptz NOT NULL,
    PRIMARY KEY (scope, key)
);

INSERT INTO accounts (user_id, balance_cent) VALUES ('u-1', 1000), ('u-2', 1000)
ON CONFLICT (user_id) DO NOTHING;
