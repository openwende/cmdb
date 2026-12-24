-- ADR-5: Minimal user-to-business authorization scope binding.
-- Keeps global roles (admin/editor/viewer) intact and decouples access control
-- from contact metadata (business_personnel) behind auth.ScopeResolver.

CREATE TABLE IF NOT EXISTS auth_user_businesses (
    user_id     UUID NOT NULL REFERENCES auth_users(id) ON DELETE CASCADE,
    business_id BIGINT NOT NULL REFERENCES businesses(id) ON DELETE CASCADE,
    assigned_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    PRIMARY KEY (user_id, business_id)
);

CREATE INDEX IF NOT EXISTS idx_auth_user_businesses_user_id ON auth_user_businesses (user_id);
CREATE INDEX IF NOT EXISTS idx_auth_user_businesses_business_id ON auth_user_businesses (business_id);
