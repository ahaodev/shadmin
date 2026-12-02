BEGIN;

ALTER TABLE users DROP COLUMN department_id;
DROP TABLE IF EXISTS dict_items;
DROP TABLE IF EXISTS dict_types;
DROP TABLE IF EXISTS departments;

DELETE FROM menus
WHERE path IN ('/system/departments', '/system/dict')
   OR permissions LIKE 'system:department:%'
   OR permissions LIKE 'system:dict:%';

UPDATE authz_states
SET generation = generation + 1, updated_at = CURRENT_TIMESTAMP;

COMMIT;
