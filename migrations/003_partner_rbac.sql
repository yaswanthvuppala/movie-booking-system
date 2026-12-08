-- 1. Standardize users.role to uppercase RBAC roles: CUSTOMER, PARTNER, PLATFORM_ADMIN
ALTER TABLE users
    DROP CONSTRAINT IF EXISTS users_role_check;

UPDATE users
SET role = CASE LOWER(role)
    WHEN 'admin' THEN 'PLATFORM_ADMIN'
    WHEN 'customer' THEN 'CUSTOMER'
    WHEN 'partner' THEN 'PARTNER'
    ELSE UPPER(role)
END;

ALTER TABLE users
    ALTER COLUMN role SET DEFAULT 'CUSTOMER';

ALTER TABLE users
    ADD CONSTRAINT users_role_check
        CHECK (role IN ('CUSTOMER', 'PARTNER', 'PLATFORM_ADMIN'));

-- 2. Add partner ownership and approval status to theatres
ALTER TABLE theatres
    ADD COLUMN IF NOT EXISTS partner_id UUID REFERENCES users(id);

-- Backfill any pre-existing theatre rows from an existing user if present
DO $$
DECLARE
    fallback_user_id UUID;
BEGIN
    IF EXISTS (SELECT 1 FROM theatres WHERE partner_id IS NULL) THEN
        SELECT id INTO fallback_user_id
        FROM users
        ORDER BY (role = 'PLATFORM_ADMIN') DESC, created_at ASC
        LIMIT 1;

        IF fallback_user_id IS NOT NULL THEN
            UPDATE theatres SET partner_id = fallback_user_id WHERE partner_id IS NULL;
        END IF;
    END IF;
END $$;

ALTER TABLE theatres
    ALTER COLUMN partner_id SET NOT NULL;

ALTER TABLE theatres
    ADD COLUMN IF NOT EXISTS status TEXT NOT NULL DEFAULT 'ACTIVE'
        CHECK (status IN ('PENDING_APPROVAL', 'ACTIVE', 'SUSPENDED'));

CREATE INDEX IF NOT EXISTS idx_theatres_partner_id
ON theatres(partner_id);
