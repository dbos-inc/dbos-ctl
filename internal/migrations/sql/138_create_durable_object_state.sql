-- Migration 138: Create durable_object_state, the key-value state each durable
-- object keeps. Rows outlive the workflows that write them, so there is no
-- foreign key to workflow_status: deleting workflows never touches it.

CREATE TABLE IF NOT EXISTS %[1]s."durable_object_state" (
    "application_name" TEXT NOT NULL,
    "object_name" TEXT NOT NULL,
    "object_id" TEXT NOT NULL,
    "key" TEXT NOT NULL,
    "value" TEXT NOT NULL,
    "serialization" TEXT,
    "updated_at" BIGINT NOT NULL DEFAULT (EXTRACT(EPOCH FROM clock_timestamp()) * 1000.0)::bigint,
    PRIMARY KEY ("application_name", "object_name", "object_id", "key")
);
