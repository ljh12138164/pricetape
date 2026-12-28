-- Store sanitized plain-text product descriptions from third-party shops

ALTER TABLE offers ADD COLUMN IF NOT EXISTS description TEXT NOT NULL DEFAULT '';
