CREATE TABLE IF NOT EXISTS telegram_connections (
    user_id UUID PRIMARY KEY REFERENCES profiles(id) ON DELETE CASCADE,
    id UUID NOT NULL UNIQUE,
    chat_id BIGINT UNIQUE,
    token_digest VARCHAR(64) UNIQUE,
    token_expires_at TIMESTAMPTZ
);

CREATE TABLE IF NOT EXISTS sms_test_budgets (
    account_sid VARCHAR(34) PRIMARY KEY,
    submissions INTEGER NOT NULL CHECK (submissions BETWEEN 0 AND 2)
);

ALTER TABLE telegram_connections ENABLE ROW LEVEL SECURITY;
ALTER TABLE sms_test_budgets ENABLE ROW LEVEL SECURITY;
REVOKE ALL ON telegram_connections, sms_test_budgets FROM PUBLIC;
DO $$
DECLARE role_name TEXT;
BEGIN
    FOR role_name IN SELECT rolname FROM pg_roles WHERE rolname IN ('anon', 'authenticated', 'service_role')
    LOOP
        EXECUTE format('REVOKE ALL ON telegram_connections, sms_test_budgets FROM %I', role_name);
    END LOOP;
END $$;
