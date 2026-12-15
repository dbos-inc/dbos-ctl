-- Migration 140: Index workflows by durable object type, to list one type's
-- workflows by date. Partial, so ordinary workflows add no entries.

CREATE INDEX %[1]s IF NOT EXISTS "idx_workflow_status_object" ON %[2]s."workflow_status" ("object_name", "created_at") INCLUDE ("application_name") WHERE "object_name" IS NOT NULL;
