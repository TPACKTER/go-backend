-- +goose Up
-- Tasks now belong to a Supabase user (auth.users.id). Tasks created before
-- auth existed have no owner, so they are removed.
DELETE FROM tasks;
ALTER TABLE tasks ADD COLUMN user_id UUID NOT NULL;
CREATE INDEX tasks_user_id_idx ON tasks (user_id, id);

-- Supabase also exposes tables in the public schema through its Data API.
-- Enabling RLS with no policies blocks that path; this API connects as the
-- table owner, which RLS does not apply to.
ALTER TABLE tasks ENABLE ROW LEVEL SECURITY;

-- +goose Down
ALTER TABLE tasks DISABLE ROW LEVEL SECURITY;
DROP INDEX tasks_user_id_idx;
ALTER TABLE tasks DROP COLUMN user_id;
