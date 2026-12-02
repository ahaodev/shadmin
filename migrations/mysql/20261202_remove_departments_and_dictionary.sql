-- MySQL DDL commits independently of the menu cleanup transaction.
ALTER TABLE users
    DROP FOREIGN KEY users_departments_users,
    DROP COLUMN department_id;
DROP TABLE IF EXISTS dict_items;
DROP TABLE IF EXISTS dict_types;
DROP TABLE IF EXISTS departments;

START TRANSACTION;

DELETE FROM menus
WHERE path IN ('/system/departments', '/system/dict')
   OR permissions LIKE 'system:department:%'
   OR permissions LIKE 'system:dict:%';

UPDATE authz_states
SET generation = generation + 1, updated_at = CURRENT_TIMESTAMP;

COMMIT;
