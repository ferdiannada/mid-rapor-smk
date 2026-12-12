-- Drop duplicate partial unique index left over from old local 000013 migration;
-- uq_users_nip_nik_nonempty from 000015 enforces the exact same constraint.
DROP INDEX IF EXISTS idx_users_nip_nik_unique;
