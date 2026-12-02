-- Run on one connection. SQLite disables foreign keys before BEGIN for the table rebuild.
PRAGMA foreign_keys = OFF;
BEGIN IMMEDIATE;

CREATE TABLE users_without_department (
    id text NOT NULL,
    username text NOT NULL,
    nickname text NULL,
    email text NULL,
    source text NOT NULL DEFAULT ('shadmin'),
    phone text NULL,
    is_admin bool NOT NULL DEFAULT (false),
    status text NOT NULL DEFAULT ('active'),
    invited_at datetime NULL,
    invited_by text NULL,
    avatar text NULL,
    password text NULL,
    bio text NULL,
    created_at datetime NOT NULL,
    updated_at datetime NOT NULL,
    PRIMARY KEY (id)
);
INSERT INTO users_without_department (
    id, username, nickname, email, source, phone, is_admin, status, invited_at, invited_by, avatar, password, bio, created_at, updated_at
)
SELECT
    id, username, nickname, email, source, phone, is_admin, status, invited_at, invited_by, avatar, password, bio, created_at, updated_at
FROM users;
DROP TABLE users;
ALTER TABLE users_without_department RENAME TO users;
CREATE UNIQUE INDEX users_username_key ON users (username);
CREATE UNIQUE INDEX users_phone_key ON users (phone);
CREATE INDEX user_username ON users (username);
CREATE UNIQUE INDEX user_source_email ON users (source, email);
CREATE INDEX user_email ON users (email);
CREATE INDEX user_phone ON users (phone);
CREATE INDEX user_status ON users (status);

DROP TABLE IF EXISTS dict_items;
DROP TABLE IF EXISTS dict_types;
DROP TABLE IF EXISTS departments;

-- Apply the same cascade and SET NULL actions as the schema while foreign keys are off.
CREATE TEMP TABLE retired_menu_ids (id TEXT PRIMARY KEY);
INSERT INTO retired_menu_ids (id)
SELECT id FROM menus
WHERE path IN ('/system/departments', '/system/dict')
   OR permissions LIKE 'system:department:%'
   OR permissions LIKE 'system:dict:%';

DELETE FROM role_menus WHERE menu_id IN (SELECT id FROM retired_menu_ids);
DELETE FROM menu_api_resources WHERE menu_id IN (SELECT id FROM retired_menu_ids);
UPDATE menus SET parent_id = NULL WHERE parent_id IN (SELECT id FROM retired_menu_ids);
DELETE FROM menus WHERE id IN (SELECT id FROM retired_menu_ids);
DROP TABLE retired_menu_ids;

UPDATE authz_states
SET generation = generation + 1, updated_at = CURRENT_TIMESTAMP;

-- Abort the migration before commit if any foreign-key references are broken.
CREATE TEMP TABLE migration_fk_check (violations INTEGER CHECK (violations = 0));
INSERT OR ROLLBACK INTO migration_fk_check SELECT count(*) FROM pragma_foreign_key_check;
DROP TABLE migration_fk_check;

COMMIT;
PRAGMA foreign_keys = ON;
