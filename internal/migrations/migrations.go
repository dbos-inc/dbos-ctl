package migrations

import (
	_ "embed"
	"fmt"

	"github.com/jackc/pgx/v5"
)

//go:embed sql/1_initial_dbos_schema.sql
var migration1SQL string

//go:embed sql/1_initial_dbos_schema_listen_notify.sql
var migration1ListenNotifySQL string

//go:embed sql/2_add_queue_partition_key.sql
var migration2SQL string

//go:embed sql/3_add_workflow_status_index.sql
var migration3SQL string

//go:embed sql/4_add_forked_from.sql
var migration4SQL string

//go:embed sql/5_add_step_timestamps.sql
var migration5SQL string

//go:embed sql/6_add_workflow_events_history.sql
var migration6SQL string

//go:embed sql/7_add_owner_xid.sql
var migration7SQL string

//go:embed sql/8_add_parent_workflow_id.sql
var migration8SQL string

//go:embed sql/9_add_workflow_schedules.sql
var migration9SQL string

//go:embed sql/10_add_notifications_pkey.sql
var migration10SQL string

//go:embed sql/10_add_notifications_pkey_cockroach.sql
var migration10AddCockroachSQL string

//go:embed sql/11_add_serialization_columns.sql
var migration11SQL string

//go:embed sql/12_add_notifications_consumed.sql
var migration12SQL string

//go:embed sql/13_add_application_versions.sql
var migration13SQL string

//go:embed sql/14_add_pgsql_client_functions.sql
var migration14SQL string

//go:embed sql/15_add_workflow_schedule_columns.sql
var migration15SQL string

//go:embed sql/16_add_delay_until.sql
var migration16SQL string

//go:embed sql/17_add_workflow_schedule_queue_name.sql
var migration17SQL string

//go:embed sql/18_add_was_forked_from.sql
var migration18SQL string

//go:embed sql/19_add_operation_outputs_completed_at_index.sql
var migration19SQL string

//go:embed sql/20_set_function_search_path.sql
var migration20SQL string

//go:embed sql/20_set_function_search_path_listen_notify.sql
var migration20ListenNotifySQL string

//go:embed sql/21_create_queues_table.sql
var migration21SQL string

//go:embed sql/22_drop_forked_from_index.sql
var migration22SQL string

//go:embed sql/23_create_partial_forked_from_index.sql
var migration23SQL string

//go:embed sql/24_drop_parent_workflow_id_index.sql
var migration24SQL string

//go:embed sql/25_create_partial_parent_workflow_id_index.sql
var migration25SQL string

//go:embed sql/26_drop_executor_id_index.sql
var migration26SQL string

//go:embed sql/27_create_partial_dedup_id_index.sql
var migration27SQL string

//go:embed sql/28_drop_dedup_id_constraint.sql
var migration28SQL string

//go:embed sql/28_drop_dedup_id_constraint_cockroach.sql
var migration28CockroachSQL string

//go:embed sql/29_create_pending_index.sql
var migration29SQL string

//go:embed sql/30_create_failed_index.sql
var migration30SQL string

//go:embed sql/31_drop_status_index.sql
var migration31SQL string

//go:embed sql/32_create_in_flight_index.sql
var migration32SQL string

//go:embed sql/33_add_rate_limited.sql
var migration33SQL string

//go:embed sql/34_create_rate_limited_index.sql
var migration34SQL string

//go:embed sql/35_drop_queue_status_started_index.sql
var migration35SQL string

//go:embed sql/36_add_completed_at.sql
var migration36SQL string

//go:embed sql/37_create_started_at_index.sql
var migration37SQL string

//go:embed sql/38_update_enqueue_workflow.sql
var migration38SQL string

//go:embed sql/38_set_enqueue_workflow_search_path.sql
var migration38SearchPathSQL string

//go:embed sql/39_create_streams_trigger.sql
var migration39SQL string

//go:embed sql/40_add_attributes.sql
var migration40SQL string

//go:embed sql/41_add_schedule_name.sql
var migration41SQL string

//go:embed sql/42_add_debounce_columns.sql
var migration42SQL string

//go:embed sql/43_drop_streams_trigger.sql
var migration43SQL string

//go:embed sql/44_drop_workflow_events_trigger.sql
var migration44SQL string

//go:embed sql/45_create_partition_dequeue_index.sql
var migration45SQL string

//go:embed sql/46_create_partition_dequeue_index_v2.sql
var migration46SQL string

//go:embed sql/47_drop_partition_dequeue_index.sql
var migration47SQL string

//go:embed sql/100_add_workflow_status_application_name.sql
var migration100SQL string

//go:embed sql/101_add_queues_application_name.sql
var migration101SQL string

//go:embed sql/102_add_workflow_schedules_application_name.sql
var migration102SQL string

//go:embed sql/103_add_application_versions_application_name.sql
var migration103SQL string

//go:embed sql/104_add_operation_outputs_application_name.sql
var migration104SQL string

//go:embed sql/105_update_enqueue_workflow.sql
var migration105SQL string

//go:embed sql/105_set_enqueue_workflow_search_path.sql
var migration105SearchPathSQL string

//go:embed sql/106_create_application_versions_owner_index.sql
var migration106SQL string

//go:embed sql/107_create_application_versions_unclaimed_index.sql
var migration107SQL string

//go:embed sql/108_add_queue_partition_limits.sql
var migration108SQL string

//go:embed sql/109_create_workflow_payload_tables.sql
var migration109SQL string

//go:embed sql/110_add_operation_outputs_retention_timestamp.sql
var migration110SQL string

//go:embed sql/111_create_operation_outputs_retention_index.sql
var migration111SQL string

//go:embed sql/112_drop_operation_outputs_foreign_key.sql
var migration112SQL string

//go:embed sql/113_update_enqueue_workflow.sql
var migration113SQL string

//go:embed sql/113_set_enqueue_workflow_search_path.sql
var migration113SearchPathSQL string

//go:embed sql/114_drop_notifications_index.sql
var migration114SQL string

//go:embed sql/115_create_in_flight_index_v2.sql
var migration115SQL string

//go:embed sql/116_drop_in_flight_index.sql
var migration116SQL string

//go:embed sql/117_create_partition_dequeue_index_v3.sql
var migration117SQL string

//go:embed sql/118_drop_partition_dequeue_index_v2.sql
var migration118SQL string

//go:embed sql/119_create_operation_outputs_completed_at_index_v2.sql
var migration119SQL string

//go:embed sql/120_drop_operation_outputs_completed_at_index.sql
var migration120SQL string

//go:embed sql/121_add_notifications_consumed_by_function_id.sql
var migration121SQL string

//go:embed sql/122_create_deadline_index.sql
var migration122SQL string

//go:embed sql/123_add_workflow_status_creator_xid.sql
var migration123SQL string

//go:embed sql/124_create_application_versions_timestamp_index.sql
var migration124SQL string

//go:embed sql/125_create_application_versions_owner_timestamp_index.sql
var migration125SQL string

//go:embed sql/126_add_workflow_status_suspend_key.sql
var migration126SQL string

//go:embed sql/127_create_suspended_index.sql
var migration127SQL string

//go:embed sql/128_create_deadline_index_v2.sql
var migration128SQL string

//go:embed sql/129_drop_deadline_index.sql
var migration129SQL string

//go:embed sql/130_update_send_message.sql
var migration130SQL string

//go:embed sql/130_set_send_message_search_path.sql
var migration130SearchPathSQL string

//go:embed sql/131_create_external_objects.sql
var migration131SQL string

//go:embed sql/132_update_enqueue_workflow.sql
var migration132SQL string

//go:embed sql/132_set_enqueue_workflow_search_path.sql
var migration132SearchPathSQL string

//go:embed sql/132_set_workflow_status_clock_defaults.sql
var migration132ClockDefaultsSQL string

//go:embed sql/133_set_workflow_input_retention_clock_default.sql
var migration133SQL string

//go:embed sql/134_add_workflow_status_archive_pending.sql
var migration134SQL string

//go:embed sql/135_create_archive_pending_index.sql
var migration135SQL string

//go:embed sql/136_add_workflow_status_result_waiter_ids.sql
var migration136SQL string

//go:embed sql/137_add_workflow_status_object.sql
var migration137SQL string

//go:embed sql/138_create_durable_object_state.sql
var migration138SQL string

//go:embed sql/139_add_workflow_schedules_object.sql
var migration139SQL string

//go:embed sql/140_create_object_index.sql
var migration140SQL string

//go:embed sql/141_update_enqueue_workflow.sql
var migration141SQL string

//go:embed sql/141_set_enqueue_workflow_search_path.sql
var migration141SearchPathSQL string

//go:embed sql/142_create_object_id_index.sql
var migration142SQL string

type MigrationFile struct {
	Version int64
	SQL     string
	Online  bool
}

const SharedMigrationBase = 100

// MigrationTable is the one-row table in the DBOS schema that records the
// highest migration version applied.
const MigrationTable = "dbos_migrations"

// returns the CONCURRENTLY keyword for online index DDL.
func concurrentlyKw(isCockroach bool) string {
	if isCockroach {
		return ""
	}
	return "CONCURRENTLY"
}

// BuildMigrations renders the full list of migrations against the target schema.
//
// Two independent switches shape the result. isCockroach picks the dialect:
// CockroachDB takes different SQL for a few catalog operations and rejects
// CONCURRENTLY. listenNotify decides whether the triggers that fire pg_notify
// are installed at all — false for CockroachDB, which has no LISTEN/NOTIFY, and
// false by request for a PostgreSQL deployment that cannot use it, a connection
// pooler in transaction mode being the usual reason.
//
// A migration that renders empty is still returned with its version: the runner
// advances past it, so version numbers mean the same thing on every deployment
// regardless of which switches were set.
func BuildMigrations(schema string, isCockroach, listenNotify bool) []MigrationFile {
	sanitizedSchema := pgx.Identifier{schema}.Sanitize()

	migration1SQLProcessed := fmt.Sprintf(migration1SQL, sanitizedSchema)
	if listenNotify {
		migration1ListenNotifySQLProcessed := fmt.Sprintf(migration1ListenNotifySQL, sanitizedSchema)
		migration1SQLProcessed = migration1SQLProcessed + "\n" + migration1ListenNotifySQLProcessed
	}

	c := concurrentlyKw(isCockroach)

	// Migration 20 is a Postgres-only function-hardening pass; on CockroachDB
	// it is a no-op (the version row still advances). Its trailing half pins the
	// trigger functions from migration 1's LISTEN/NOTIFY block, so it is
	// appended only where that block ran — the functions do not otherwise exist.
	migration20SQLProcessed := ""
	if !isCockroach {
		migration20SQLProcessed = fmt.Sprintf(migration20SQL, sanitizedSchema)
		if listenNotify {
			migration20SQLProcessed = migration20SQLProcessed + "\n" + fmt.Sprintf(migration20ListenNotifySQL, sanitizedSchema)
		}
	}

	// Migration 10 backfills the notifications primary key that a pre-fix
	// migration 1 did not create. Each dialect gets the only form it can run,
	// and both are idempotent, so neither path needs to check first.
	//
	// PostgreSQL takes a DO block that consults pg_constraint. CockroachDB
	// cannot: the block is a syntax error on v24.1 and an unimplemented
	// feature on v26.2. It takes ADD CONSTRAINT ... IF NOT EXISTS, which
	// PostgreSQL in turn has no equivalent of.
	//
	// The PostgreSQL form takes the schema twice: once sanitized as an
	// identifier, and once raw inside a string literal, because it compares
	// against pg_namespace.nspname, which stores the bare name.
	migration10SQLProcessed := fmt.Sprintf(migration10SQL, schema, sanitizedSchema)
	if isCockroach {
		migration10SQLProcessed = fmt.Sprintf(migration10AddCockroachSQL, sanitizedSchema)
	}

	// Migration 28 drops the legacy uq_workflow_status_queue_name_dedup_id
	// constraint. CockroachDB exposes it as an index (DROP INDEX ... CASCADE);
	// Postgres exposes it as a table constraint (ALTER TABLE DROP CONSTRAINT).
	// This is a fast catalog op, so CONCURRENTLY is not used in either path.
	migration28File := migration28SQL
	if isCockroach {
		migration28File = migration28CockroachSQL
	}
	migration28SQLProcessed := fmt.Sprintf(migration28File, sanitizedSchema)

	// Migration 38 replaces enqueue_workflow with a signature adding
	// authenticated_user, authenticated_roles, and delay_until_epoch_ms. The
	// DROP/CREATE base runs everywhere; the trailing search_path hardening is
	// Postgres-only (CockroachDB rejects ALTER FUNCTION ... SET).
	migration38SQLProcessed := fmt.Sprintf(migration38SQL, sanitizedSchema)
	if !isCockroach {
		migration38SQLProcessed = migration38SQLProcessed + "\n" + fmt.Sprintf(migration38SearchPathSQL, sanitizedSchema)
	}

	// Migration 39 installs the streams notification trigger, so it is gated on
	// LISTEN/NOTIFY support exactly like the migration 1 triggers. Without it
	// the migration is a no-op (the version row still advances).
	migration39SQLProcessed := ""
	if listenNotify {
		migration39SQLProcessed = fmt.Sprintf(migration39SQL, sanitizedSchema)
	}

	// Migrations 43 and 44 drop the streams and workflow_events triggers
	// installed by migrations 39 and 1.
	//
	// Skipped on CockroachDB, which cannot always parse the statement: v24.1
	// has no DROP TRIGGER at all, and v24.3
	// answers "DROP TRIGGER is only implemented in the declarative schema
	// changer". Nothing is lost by skipping — CockroachDB never had
	// LISTEN/NOTIFY, so the triggers these drop were never created there.
	//
	// Deliberately NOT gated on listenNotify, which would look like the same
	// condition and is not. On PostgreSQL the statements parse whatever the flag
	// says, and gating them there leaves a hole: a database migrated with the
	// triggers, later migrated by a process passing --no-listen-notify, would
	// skip the drops while advancing the version past them. No later process
	// would retry, so the triggers would survive forever, still notifying inside
	// every write transaction — the cost these migrations exist to remove.
	migration43SQLProcessed, migration44SQLProcessed := "", ""
	if !isCockroach {
		migration43SQLProcessed = fmt.Sprintf(migration43SQL, sanitizedSchema)
		migration44SQLProcessed = fmt.Sprintf(migration44SQL, sanitizedSchema)
	}

	// Migration 105 replaces enqueue_workflow with a signature adding a
	// trailing application_name. Like migration 38, the DROP/CREATE base runs
	// everywhere and the search_path hardening is Postgres-only.
	migration105SQLProcessed := fmt.Sprintf(migration105SQL, sanitizedSchema)
	if !isCockroach {
		migration105SQLProcessed = migration105SQLProcessed + "\n" + fmt.Sprintf(migration105SearchPathSQL, sanitizedSchema)
	}

	// Migration 113 rewrites enqueue_workflow to write inputs to the
	// workflow_input table. The signature is the one migration 105 settled, so
	// only the body changes; the search_path hardening is Postgres-only, as it
	// was there.
	migration113SQLProcessed := fmt.Sprintf(migration113SQL, sanitizedSchema)
	if !isCockroach {
		migration113SQLProcessed = migration113SQLProcessed + "\n" + fmt.Sprintf(migration113SearchPathSQL, sanitizedSchema)
	}

	// Migration 130 rewrites send_message to wake a SUSPENDED recv on its
	// topic. It drops the function and recreates it, because a database the
	// Java SDK created names the fourth parameter differently and CREATE OR
	// REPLACE cannot rename one. Like migration 105, the search_path hardening
	// is Postgres-only.
	migration130SQLProcessed := fmt.Sprintf(migration130SQL, sanitizedSchema)
	if !isCockroach {
		migration130SQLProcessed = migration130SQLProcessed + "\n" + fmt.Sprintf(migration130SearchPathSQL, sanitizedSchema)
	}

	// Migration 132 rewrites enqueue_workflow to take created_at and
	// updated_at from the column defaults, then moves those defaults to
	// clock_timestamp(). The signature is the one migration 105 settled, and
	// as in migration 113 the search_path hardening is Postgres-only. The
	// default change runs everywhere, after it.
	migration132SQLProcessed := fmt.Sprintf(migration132SQL, sanitizedSchema)
	if !isCockroach {
		migration132SQLProcessed = migration132SQLProcessed + "\n" + fmt.Sprintf(migration132SearchPathSQL, sanitizedSchema)
	}
	migration132SQLProcessed = migration132SQLProcessed + "\n" + fmt.Sprintf(migration132ClockDefaultsSQL, sanitizedSchema)

	// Migration 141 adds object_name and object_id to enqueue_workflow. A new
	// signature, so the old function is dropped rather than replaced, and as in
	// migration 132 the search_path hardening is Postgres-only.
	migration141SQLProcessed := fmt.Sprintf(migration141SQL, sanitizedSchema)
	if !isCockroach {
		migration141SQLProcessed = migration141SQLProcessed + "\n" + fmt.Sprintf(migration141SearchPathSQL, sanitizedSchema)
	}

	return []MigrationFile{
		{Version: 1, SQL: migration1SQLProcessed},
		{Version: 2, SQL: fmt.Sprintf(migration2SQL, sanitizedSchema)},
		{Version: 3, SQL: fmt.Sprintf(migration3SQL, sanitizedSchema)},
		{Version: 4, SQL: fmt.Sprintf(migration4SQL, sanitizedSchema)},
		{Version: 5, SQL: fmt.Sprintf(migration5SQL, sanitizedSchema)},
		{Version: 6, SQL: fmt.Sprintf(migration6SQL, sanitizedSchema)},
		{Version: 7, SQL: fmt.Sprintf(migration7SQL, sanitizedSchema)},
		{Version: 8, SQL: fmt.Sprintf(migration8SQL, sanitizedSchema)},
		{Version: 9, SQL: fmt.Sprintf(migration9SQL, sanitizedSchema)},
		{Version: 10, SQL: migration10SQLProcessed},
		{Version: 11, SQL: fmt.Sprintf(migration11SQL, sanitizedSchema)},
		{Version: 12, SQL: fmt.Sprintf(migration12SQL, sanitizedSchema)},
		{Version: 13, SQL: fmt.Sprintf(migration13SQL, sanitizedSchema)},
		{Version: 14, SQL: fmt.Sprintf(migration14SQL, sanitizedSchema)},
		{Version: 15, SQL: fmt.Sprintf(migration15SQL, sanitizedSchema)},
		{Version: 16, SQL: fmt.Sprintf(migration16SQL, sanitizedSchema)},
		{Version: 17, SQL: fmt.Sprintf(migration17SQL, sanitizedSchema)},
		{Version: 18, SQL: fmt.Sprintf(migration18SQL, sanitizedSchema)},
		{Version: 19, SQL: fmt.Sprintf(migration19SQL, sanitizedSchema)},
		{Version: 20, SQL: migration20SQLProcessed},
		{Version: 21, SQL: fmt.Sprintf(migration21SQL, sanitizedSchema)},
		{Version: 22, SQL: fmt.Sprintf(migration22SQL, c, sanitizedSchema), Online: !isCockroach},
		{Version: 23, SQL: fmt.Sprintf(migration23SQL, c, sanitizedSchema), Online: !isCockroach},
		{Version: 24, SQL: fmt.Sprintf(migration24SQL, c, sanitizedSchema), Online: !isCockroach},
		{Version: 25, SQL: fmt.Sprintf(migration25SQL, c, sanitizedSchema), Online: !isCockroach},
		{Version: 26, SQL: fmt.Sprintf(migration26SQL, c, sanitizedSchema), Online: !isCockroach},
		{Version: 27, SQL: fmt.Sprintf(migration27SQL, c, sanitizedSchema), Online: !isCockroach},
		{Version: 28, SQL: migration28SQLProcessed},
		{Version: 29, SQL: fmt.Sprintf(migration29SQL, c, sanitizedSchema), Online: !isCockroach},
		{Version: 30, SQL: fmt.Sprintf(migration30SQL, c, sanitizedSchema), Online: !isCockroach},
		{Version: 31, SQL: fmt.Sprintf(migration31SQL, c, sanitizedSchema), Online: !isCockroach},
		{Version: 32, SQL: fmt.Sprintf(migration32SQL, c, sanitizedSchema), Online: !isCockroach},
		{Version: 33, SQL: fmt.Sprintf(migration33SQL, sanitizedSchema)},
		{Version: 34, SQL: fmt.Sprintf(migration34SQL, c, sanitizedSchema), Online: !isCockroach},
		{Version: 35, SQL: fmt.Sprintf(migration35SQL, c, sanitizedSchema), Online: !isCockroach},
		{Version: 36, SQL: fmt.Sprintf(migration36SQL, sanitizedSchema)},
		{Version: 37, SQL: fmt.Sprintf(migration37SQL, c, sanitizedSchema), Online: !isCockroach},
		{Version: 38, SQL: migration38SQLProcessed},
		{Version: 39, SQL: migration39SQLProcessed},
		{Version: 40, SQL: fmt.Sprintf(migration40SQL, sanitizedSchema)},
		{Version: 41, SQL: fmt.Sprintf(migration41SQL, sanitizedSchema)},
		{Version: 42, SQL: fmt.Sprintf(migration42SQL, sanitizedSchema)},
		{Version: 43, SQL: migration43SQLProcessed},
		{Version: 44, SQL: migration44SQLProcessed},
		{Version: 45, SQL: fmt.Sprintf(migration45SQL, c, sanitizedSchema), Online: !isCockroach},
		{Version: 46, SQL: fmt.Sprintf(migration46SQL, c, sanitizedSchema), Online: !isCockroach},
		{Version: 47, SQL: fmt.Sprintf(migration47SQL, c, sanitizedSchema), Online: !isCockroach},
		// Versions from SharedMigrationBase on are defined identically by
		// every DBOS SDK; new migrations must be added to all of them.
		{Version: 100, SQL: fmt.Sprintf(migration100SQL, sanitizedSchema)},
		{Version: 101, SQL: fmt.Sprintf(migration101SQL, sanitizedSchema)},
		{Version: 102, SQL: fmt.Sprintf(migration102SQL, sanitizedSchema)},
		{Version: 103, SQL: fmt.Sprintf(migration103SQL, sanitizedSchema)},
		{Version: 104, SQL: fmt.Sprintf(migration104SQL, sanitizedSchema)},
		{Version: 105, SQL: migration105SQLProcessed},
		{Version: 106, SQL: fmt.Sprintf(migration106SQL, sanitizedSchema)},
		{Version: 107, SQL: fmt.Sprintf(migration107SQL, c, sanitizedSchema), Online: !isCockroach},
		{Version: 108, SQL: fmt.Sprintf(migration108SQL, sanitizedSchema)},
		{Version: 109, SQL: fmt.Sprintf(migration109SQL, sanitizedSchema)},
		{Version: 110, SQL: fmt.Sprintf(migration110SQL, sanitizedSchema)},
		{Version: 111, SQL: fmt.Sprintf(migration111SQL, c, sanitizedSchema), Online: !isCockroach},
		{Version: 112, SQL: fmt.Sprintf(migration112SQL, sanitizedSchema)},
		{Version: 113, SQL: migration113SQLProcessed},
		{Version: 114, SQL: fmt.Sprintf(migration114SQL, c, sanitizedSchema), Online: !isCockroach},
		{Version: 115, SQL: fmt.Sprintf(migration115SQL, c, sanitizedSchema), Online: !isCockroach},
		{Version: 116, SQL: fmt.Sprintf(migration116SQL, c, sanitizedSchema), Online: !isCockroach},
		{Version: 117, SQL: fmt.Sprintf(migration117SQL, c, sanitizedSchema), Online: !isCockroach},
		{Version: 118, SQL: fmt.Sprintf(migration118SQL, c, sanitizedSchema), Online: !isCockroach},
		{Version: 119, SQL: fmt.Sprintf(migration119SQL, c, sanitizedSchema), Online: !isCockroach},
		{Version: 120, SQL: fmt.Sprintf(migration120SQL, c, sanitizedSchema), Online: !isCockroach},
		{Version: 121, SQL: fmt.Sprintf(migration121SQL, sanitizedSchema)},
		{Version: 122, SQL: fmt.Sprintf(migration122SQL, c, sanitizedSchema), Online: !isCockroach},
		{Version: 123, SQL: fmt.Sprintf(migration123SQL, sanitizedSchema)},
		{Version: 124, SQL: fmt.Sprintf(migration124SQL, c, sanitizedSchema), Online: !isCockroach},
		{Version: 125, SQL: fmt.Sprintf(migration125SQL, c, sanitizedSchema), Online: !isCockroach},
		{Version: 126, SQL: fmt.Sprintf(migration126SQL, sanitizedSchema)},
		{Version: 127, SQL: fmt.Sprintf(migration127SQL, c, sanitizedSchema), Online: !isCockroach},
		{Version: 128, SQL: fmt.Sprintf(migration128SQL, c, sanitizedSchema), Online: !isCockroach},
		{Version: 129, SQL: fmt.Sprintf(migration129SQL, c, sanitizedSchema), Online: !isCockroach},
		{Version: 130, SQL: migration130SQLProcessed},
		{Version: 131, SQL: fmt.Sprintf(migration131SQL, sanitizedSchema)},
		{Version: 132, SQL: migration132SQLProcessed},
		{Version: 133, SQL: fmt.Sprintf(migration133SQL, sanitizedSchema)},
		{Version: 134, SQL: fmt.Sprintf(migration134SQL, sanitizedSchema)},
		{Version: 135, SQL: fmt.Sprintf(migration135SQL, c, sanitizedSchema), Online: !isCockroach},
		{Version: 136, SQL: fmt.Sprintf(migration136SQL, sanitizedSchema)},
		{Version: 137, SQL: fmt.Sprintf(migration137SQL, sanitizedSchema)},
		{Version: 138, SQL: fmt.Sprintf(migration138SQL, sanitizedSchema)},
		{Version: 139, SQL: fmt.Sprintf(migration139SQL, sanitizedSchema)},
		{Version: 140, SQL: fmt.Sprintf(migration140SQL, c, sanitizedSchema), Online: !isCockroach},
		{Version: 141, SQL: migration141SQLProcessed},
		{Version: 142, SQL: fmt.Sprintf(migration142SQL, c, sanitizedSchema), Online: !isCockroach},
	}
}

// ShouldMigrate reports whether any migration work remains for the schema.
// Returns true if the schema is missing, the dbos_migrations table is missing,
// or the recorded version is behind the latest.
