-- Keep the historical data in the database without maintaining the retired schema.
CREATE TABLE legacy_records (
    source_table TEXT NOT NULL,
    payload_json TEXT NOT NULL CHECK (json_valid(payload_json))
);

INSERT INTO legacy_records (source_table, payload_json)
SELECT 'teaching_permissions', json_object('user_id', user_id, 'granted_at', granted_at)
FROM teaching_permissions
UNION ALL
SELECT 'classes', json_object(
    'id', id, 'name', name, 'owner_user_id', owner_user_id, 'status', status,
    'access_code_hash', access_code_hash, 'created_at', created_at, 'updated_at', updated_at)
FROM classes
UNION ALL
SELECT 'class_members', json_object('class_id', class_id, 'user_id', user_id, 'joined_at', joined_at)
FROM class_members
UNION ALL
SELECT 'room_records', json_object(
    'id', id, 'instance_id', instance_id, 'title', title, 'owner_user_id', owner_user_id,
    'class_id', class_id, 'state', state, 'reason', reason, 'created_at', created_at, 'closed_at', closed_at)
FROM room_records
UNION ALL
SELECT 'room_executions', json_object(
    'id', id, 'room_id', room_id, 'participant_id', participant_id, 'participant_name', participant_name,
    'user_id', user_id, 'state', state, 'snapshot_json', snapshot_json, 'result_json', result_json,
    'cancellation_reason', cancellation_reason, 'created_at', created_at, 'finished_at', finished_at)
FROM room_executions
UNION ALL
SELECT 'room_execution_events', json_object(
    'execution_id', execution_id, 'position', position, 'payload_json', payload_json)
FROM room_execution_events
UNION ALL
SELECT 'room_messages', json_object(
    'id', id, 'room_id', room_id, 'sequence', sequence, 'participant_id', participant_id,
    'participant_name', participant_name, 'user_id', user_id, 'client_message_id', client_message_id,
    'text', text, 'created_at', created_at)
FROM room_messages
UNION ALL
SELECT 'challenges', json_object('id', id, 'class_id', class_id)
FROM challenges WHERE class_id IS NOT NULL;

-- Preserve the catalog boundary and keep existing test cases and attempts linked.
ALTER TABLE challenges ADD COLUMN catalog_visible INTEGER NOT NULL DEFAULT 1
    CHECK (catalog_visible IN (0, 1));
UPDATE challenges SET catalog_visible = 0 WHERE class_id IS NOT NULL;
DROP INDEX challenges_class_status_updated_idx;
ALTER TABLE challenges DROP COLUMN class_id;
CREATE INDEX challenges_catalog_visibility_idx ON challenges (catalog_visible, status, updated_at DESC, id);

DROP TABLE room_execution_events;
DROP TABLE room_executions;
DROP TABLE room_messages;
DROP TABLE room_records;
DROP TABLE class_members;
DROP TABLE teaching_permissions;
DROP TABLE classes;
