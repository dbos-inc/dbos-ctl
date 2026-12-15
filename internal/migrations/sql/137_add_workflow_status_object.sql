-- Migration 137: Record the durable object a workflow method runs on. Both
-- columns are NULL for an ordinary workflow, and set together for one that
-- runs as a method of a durable object.

ALTER TABLE %[1]s."workflow_status" ADD COLUMN IF NOT EXISTS "object_name" TEXT DEFAULT NULL;
ALTER TABLE %[1]s."workflow_status" ADD COLUMN IF NOT EXISTS "object_id" TEXT DEFAULT NULL;
