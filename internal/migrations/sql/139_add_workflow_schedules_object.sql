-- Migration 139: Let a schedule target a durable object's method, and name the
-- queue partition its runs are enqueued under.

ALTER TABLE %[1]s."workflow_schedules" ADD COLUMN IF NOT EXISTS "object_name" TEXT DEFAULT NULL;
ALTER TABLE %[1]s."workflow_schedules" ADD COLUMN IF NOT EXISTS "object_id" TEXT DEFAULT NULL;
ALTER TABLE %[1]s."workflow_schedules" ADD COLUMN IF NOT EXISTS "queue_partition_key" TEXT DEFAULT NULL;
