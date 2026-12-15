-- Migration 142: Index workflows by durable object ID, to list an object's
-- workflows with or without its type. Partial, so ordinary workflows add no
-- entries.

CREATE INDEX %[1]s IF NOT EXISTS "idx_workflow_status_object_id" ON %[2]s."workflow_status" ("object_id", "created_at") INCLUDE ("application_name") WHERE "object_id" IS NOT NULL;
