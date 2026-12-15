//go:build integration

package cli

import (
	"context"
	"io"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/dbos-inc/dbos-transact-golang/dbos"

	"github.com/dbos-inc/dbos-ctl/internal/migrations"
)

// TestMigrateCreatesSystemDatabaseIntegration proves the whole first run: the
// database does not exist, and afterwards it holds a fully migrated schema. The
// second run proves re-running is safe, which is what makes this usable from a
// deploy script.
//
// On CockroachDB the same assertions carry more: the dialect differences are
// spread across a dozen migrations — no CONCURRENTLY, a different migration 10
// and 28, no ALTER FUNCTION, no DROP TRIGGER — and reaching the latest version
// is what says every one of them was rendered for the engine that is actually
// there.
func TestMigrateCreatesSystemDatabaseIntegration(t *testing.T) {
	t.Parallel()
	e := startEngine(t)
	dbURL := e.url(database(t))

	out := runMigrateOrFail(t, "--db-url", dbURL)

	if e.cockroach {
		// Detection, not configuration: nobody passed a flag.
		if !strings.Contains(out, "Detected CockroachDB") {
			t.Errorf("CockroachDB was not detected:\n%s", out)
		}
		if !strings.Contains(out, "no LISTEN/NOTIFY") {
			t.Errorf("LISTEN/NOTIFY was not turned off for CockroachDB:\n%s", out)
		}
	} else if strings.Contains(out, "Detected CockroachDB") {
		t.Errorf("PostgreSQL was detected as CockroachDB:\n%s", out)
	}

	conn := connect(t, dbURL)
	latest := migrations.LatestVersion()
	if got := scalar[int64](t, conn, `SELECT version FROM dbos.dbos_migrations`); got != latest {
		t.Errorf("recorded migration version %d, want %d", got, latest)
	}
	if !scalar[bool](t, conn, `SELECT EXISTS(SELECT 1 FROM information_schema.tables WHERE table_schema='dbos' AND table_name='workflow_status')`) {
		t.Error("workflow_status was not created")
	}
	// A column from the shared cross-SDK range: its absence would mean the
	// migration set stopped short of what other SDKs assume.
	if !scalar[bool](t, conn, `SELECT EXISTS(SELECT 1 FROM information_schema.columns WHERE table_schema='dbos' AND table_name='workflow_status' AND column_name='application_name')`) {
		t.Error("workflow_status.application_name is missing: the shared migrations did not run")
	}

	// Second run: nothing pending, and it says so rather than reapplying.
	second := runMigrateOrFail(t, "--db-url", dbURL)
	if !strings.Contains(second, "already up to date") {
		t.Errorf("re-running did not report an up-to-date database:\n%s", second)
	}
	if got := scalar[int64](t, conn, `SELECT version FROM dbos.dbos_migrations`); got != latest {
		t.Errorf("version moved to %d on a no-op run, want %d", got, latest)
	}
}

// TestMigrateNotificationTriggersIntegration is the one place the two engines
// are expected to differ. PostgreSQL gets the notifications trigger migration 1
// installs; CockroachDB gets nothing, because it has no LISTEN/NOTIFY on any
// version. Either way the triggers migrations 43 and 44 drop must be gone.
func TestMigrateNotificationTriggersIntegration(t *testing.T) {
	t.Parallel()
	e := startEngine(t)
	dbURL := e.url(database(t))

	runMigrateOrFail(t, "--db-url", dbURL)
	conn := connect(t, dbURL)

	if e.listenNotify {
		if n := userTriggers(t, conn, "dbos"); n != 1 {
			t.Errorf("found %d triggers, want exactly the notifications trigger", n)
		}
		if !scalar[bool](t, conn, `SELECT EXISTS(SELECT 1 FROM pg_trigger WHERE tgname = 'dbos_notifications_trigger' AND NOT tgisinternal)`) {
			t.Error("dbos_notifications_trigger was not installed")
		}
	} else if n := userTriggers(t, conn, "dbos"); n != 0 {
		t.Errorf("found %d triggers on an engine with no LISTEN/NOTIFY, want 0", n)
	}

	// Migrations 43 and 44 remove these two wherever they were created.
	for _, tg := range []string{"dbos_streams_trigger", "dbos_workflow_events_trigger"} {
		if scalar[bool](t, conn, `SELECT EXISTS(SELECT 1 FROM pg_trigger WHERE tgname = $1 AND NOT tgisinternal)`, tg) {
			t.Errorf("%s survived the migrations that drop it", tg)
		}
	}
	for _, fn := range []string{"workflow_events_function", "streams_function"} {
		if functionExists(t, conn, "dbos", fn) {
			t.Errorf("%s survived the migrations that drop it", fn)
		}
	}
}

// TestMigrateWithoutListenNotifyIntegration proves the flag reaches a real
// database: the schema comes out complete and at the latest version, but with
// none of the triggers that would fire pg_notify inside a write transaction.
// This is the shape a deployment behind a transaction-mode pooler needs, which
// nothing can detect and so has to be asked for. On CockroachDB the flag is
// redundant — that is what the engine gets anyway — and asking for it must not
// change anything else.
func TestMigrateWithoutListenNotifyIntegration(t *testing.T) {
	t.Parallel()
	e := startEngine(t)
	dbURL := e.url(database(t))

	runMigrateOrFail(t, "--db-url", dbURL, "--no-listen-notify")

	conn := connect(t, dbURL)
	if got := scalar[int64](t, conn, `SELECT version FROM dbos.dbos_migrations`); got != migrations.LatestVersion() {
		t.Errorf("recorded migration version %d, want %d", got, migrations.LatestVersion())
	}
	if n := userTriggers(t, conn, "dbos"); n != 0 {
		t.Errorf("%d trigger(s) installed with --no-listen-notify, want 0", n)
	}
	for _, fn := range []string{"notifications_function", "workflow_events_function", "streams_function"} {
		if functionExists(t, conn, "dbos", fn) {
			t.Errorf("%s exists with --no-listen-notify", fn)
		}
	}
	// The tables and functions that are not about notification are still there.
	if !scalar[bool](t, conn, `SELECT EXISTS(SELECT 1 FROM information_schema.tables WHERE table_schema='dbos' AND table_name='streams')`) {
		t.Error("streams table is missing: --no-listen-notify removed more than the triggers")
	}
	if !functionExists(t, conn, "dbos", "enqueue_workflow") {
		t.Error("enqueue_workflow is missing: --no-listen-notify removed more than the triggers")
	}
}

// TestMigrateCockroachIgnoresListenNotifyRequestIntegration proves detection
// wins over the flag. Asking for LISTEN/NOTIFY on CockroachDB is a mistake the
// command corrects rather than an instruction it follows — the migrations that
// install those triggers cannot be applied there at all.
func TestMigrateCockroachIgnoresListenNotifyRequestIntegration(t *testing.T) {
	t.Parallel()
	e := startEngine(t)
	e.onlyOn(t, engineCockroach)
	dbURL := e.url(database(t))

	// No --no-listen-notify: the default asks for the triggers.
	out := runMigrateOrFail(t, "--db-url", dbURL)
	if !strings.Contains(out, "migrating without the notification triggers") {
		t.Errorf("the request for LISTEN/NOTIFY was not corrected:\n%s", out)
	}
	if n := userTriggers(t, connect(t, dbURL), "dbos"); n != 0 {
		t.Errorf("%d trigger(s) installed on CockroachDB, want 0", n)
	}
}

// TestMigrateCustomSchemaIntegration proves --schema is honored everywhere, not
// just in the printed SQL: a second schema in the same database migrates
// independently of the default one.
func TestMigrateCustomSchemaIntegration(t *testing.T) {
	t.Parallel()
	e := startEngine(t)
	dbURL := e.url(database(t))

	runMigrateOrFail(t, "--db-url", dbURL, "--schema", "tenant_a")

	conn := connect(t, dbURL)
	if got := scalar[int64](t, conn, `SELECT version FROM tenant_a.dbos_migrations`); got != migrations.LatestVersion() {
		t.Errorf("tenant_a is at migration %d, want the latest", got)
	}
	if scalar[bool](t, conn, `SELECT EXISTS(SELECT 1 FROM information_schema.schemata WHERE schema_name='dbos')`) {
		t.Error("migrating tenant_a also created the default schema")
	}
}

// TestMigrateGrantsApplicationRoleIntegration proves --app-role produces a role
// that can actually use the system tables — the point of the flag is that the
// application need not own the database or hold DDL rights.
func TestMigrateGrantsApplicationRoleIntegration(t *testing.T) {
	t.Parallel()
	e := startEngine(t)
	dbURL := e.url(database(t))

	// No password: nothing here logs in as the role, and CockroachDB's insecure
	// mode — which is how the test container runs — refuses to set one. A role
	// belongs to the whole cluster, which every test shares, so it takes a name
	// as unique as the test's database.
	role := database(t) + "_role"
	admin := connect(t, e.url("postgres"))
	if _, err := admin.Exec(context.Background(), `CREATE ROLE `+role); err != nil {
		t.Fatalf("create role: %v", err)
	}

	runMigrateOrFail(t, "--db-url", dbURL, "--app-role", role)

	conn := connect(t, dbURL)
	if !scalar[bool](t, conn, `SELECT has_schema_privilege($1, 'dbos', 'USAGE')`, role) {
		t.Errorf("%s cannot use the dbos schema", role)
	}
	for _, priv := range []string{"SELECT", "INSERT", "UPDATE", "DELETE"} {
		if !scalar[bool](t, conn, `SELECT has_table_privilege($1, 'dbos.workflow_status', $2)`, role, priv) {
			t.Errorf("%s lacks %s on workflow_status", role, priv)
		}
	}
}

// TestMigratedDatabaseIsUsableBySDKIntegration is the compatibility claim that
// owning the migrations here rests on: a database dbosctl migrated is one a DBOS
// SDK will connect to and leave alone. The SDK pinned in go.mod ships the same
// migration set, so what this pins down is that two copies of one set do not
// fight over a database — the SDK finds nothing pending and does not touch the
// version row.
func TestMigratedDatabaseIsUsableBySDKIntegration(t *testing.T) {
	t.Parallel()
	e := startEngine(t)
	dbURL := e.url(database(t))

	runMigrateOrFail(t, "--db-url", dbURL)
	conn := connect(t, dbURL)
	before := scalar[int64](t, conn, `SELECT version FROM dbos.dbos_migrations`)

	client, err := dbos.NewClient(context.Background(), dbos.ClientConfig{DatabaseURL: dbURL})
	if err != nil {
		t.Fatalf("SDK client rejected a dbosctl-migrated database: %v", err)
	}
	// The SDK's Client methods take the client as their first argument.
	defer client.Shutdown(client, 5*time.Second)

	if _, err := client.ListWorkflows(client); err != nil {
		t.Errorf("SDK could not read the migrated schema: %v", err)
	}
	if after := scalar[int64](t, conn, `SELECT version FROM dbos.dbos_migrations`); after != before {
		t.Errorf("SDK moved the migration version from %d to %d", before, after)
	}
}

// legacyNotificationsPKClause is the fragment migration 10 exists because an
// earlier migration 1 lacked. Deriving the legacy schema by removing it, rather
// than checking in a copy of the old migration 1, keeps the fixture honest: it
// is today's migration 1 differing in exactly the one way that matters, and if
// the line ever changes shape the test says so instead of silently seeding a
// schema that no release ever produced.
const legacyNotificationsPKClause = " PRIMARY KEY, -- Built-in function"

// TestMigrateBackfillsLegacyNotificationsPrimaryKeyIntegration migrates a
// database that was created before migration 1 gained the notifications primary
// key, which is the only situation migration 10 was written for.
//
// Every other test here starts from nothing, so migration 1 creates the key and
// migration 10 has nothing to do — none of them can tell whether the backfill
// works, only that it is harmless. This one seeds the pre-fix schema, records
// it as version 1, and migrates the rest of the way, so the backfill is
// actually exercised and the whole history above it is proven to apply to a
// database that did not start today.
func TestMigrateBackfillsLegacyNotificationsPrimaryKeyIntegration(t *testing.T) {
	t.Parallel()
	e := startEngine(t)
	dbURL := e.url(database(t))

	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()

	// migrate would create the database itself, but it would migrate it too, so
	// the seed has to go in first.
	pool, err := pgxpool.New(ctx, dbURL)
	if err != nil {
		t.Fatalf("pool for %s: %v", dbURL, err)
	}
	if err := migrations.EnsureDatabase(ctx, pool, io.Discard); err != nil {
		t.Fatalf("create database: %v", err)
	}
	pool.Close()

	// Today's migration 1 for this engine, minus the primary key clause.
	var migration1 string
	for _, m := range migrations.BuildMigrations("dbos", e.cockroach, e.listenNotify) {
		if m.Version == 1 {
			migration1 = m.SQL
		}
	}
	if n := strings.Count(migration1, legacyNotificationsPKClause); n != 1 {
		t.Fatalf("migration 1 contains %d copies of %q, want 1: the fixture no longer removes what it thinks it does",
			n, legacyNotificationsPKClause)
	}
	legacy := strings.Replace(migration1, legacyNotificationsPKClause, ", -- Built-in function", 1)

	conn := connect(t, dbURL)
	for _, stmt := range []string{
		`CREATE SCHEMA IF NOT EXISTS "dbos"`,
		`CREATE TABLE IF NOT EXISTS "dbos".dbos_migrations (version BIGINT NOT NULL PRIMARY KEY)`,
		legacy,
		`INSERT INTO "dbos".dbos_migrations (version) VALUES (1)`,
	} {
		if _, err := conn.Exec(ctx, stmt); err != nil {
			t.Fatalf("seed the pre-fix schema: %v\n%s", err, stmt)
		}
	}

	// The seed is only a fixture for this test if the key is really missing.
	// "Missing" differs by engine: PostgreSQL leaves the table with no primary
	// key at all, while CockroachDB gives it an implicit one over its hidden
	// rowid column — under the very name migration 10 goes on to add. Both are
	// the pre-fix state, and neither keys the table by message_uuid, which is
	// what the assertion is really about.
	if pk := notificationsPrimaryKey(t, conn, "dbos"); strings.Contains(pk, "message_uuid") {
		t.Fatalf("the seeded schema is already keyed by message_uuid (%q), so the backfill would prove nothing", pk)
	}

	runMigrateOrFail(t, "--db-url", dbURL)

	if pk := notificationsPrimaryKey(t, conn, "dbos"); !strings.Contains(pk, "message_uuid") {
		t.Errorf("migrating a pre-fix database left the notifications primary key as %q, want it keyed by message_uuid", pk)
	}
	if got := scalar[int64](t, conn, `SELECT version FROM "dbos".dbos_migrations`); got != migrations.LatestVersion() {
		t.Errorf("recorded migration version %d, want %d", got, migrations.LatestVersion())
	}

	// An upgraded database has to be re-runnable for the same reason a fresh one
	// does: deploy scripts do not know which kind they are pointed at.
	runMigrateOrFail(t, "--db-url", dbURL)
	if got := scalar[int64](t, conn, `SELECT version FROM "dbos".dbos_migrations`); got != migrations.LatestVersion() {
		t.Errorf("re-running migrate moved the version to %d, want %d", got, migrations.LatestVersion())
	}
	if pk := notificationsPrimaryKey(t, conn, "dbos"); !strings.Contains(pk, "message_uuid") {
		t.Errorf("re-running migrate left the notifications primary key as %q", pk)
	}
}

// TestMigrateRenamesJavaSendMessageParameterIntegration migrates a database
// whose send_message names its fourth parameter idempotency_key, as the Java
// SDK's migration 14 always has, where every other implementation names it
// message_id. CREATE OR REPLACE cannot rename an input parameter, so migration
// 130 has to drop the function first; without that, a database the Java SDK
// created cannot be migrated past 129.
//
// The fixture is the migrated database rewound to 129, with send_message
// recreated from today's migration 130 under the Java parameter name. A real
// Java database also has migration 14's older body, but 130 drops the function
// whatever its body, so the name is the only difference that matters.
// Rewinding a second time, with message_id already in place, proves 130 is
// still safe on the databases every other test starts from.
func TestMigrateRenamesJavaSendMessageParameterIntegration(t *testing.T) {
	t.Parallel()
	e := startEngine(t)
	dbURL := e.url(e.migratedDatabase(t))
	conn := connect(t, dbURL)

	var migration130 string
	for _, m := range migrations.BuildMigrations("dbos", e.cockroach, e.listenNotify) {
		if m.Version == 130 {
			migration130 = m.SQL
		}
	}
	javaForm := migration130
	for _, rename := range []struct{ from, to string }{
		{"message_id TEXT DEFAULT NULL", "idempotency_key TEXT DEFAULT NULL"},
		{"COALESCE(message_id,", "COALESCE(idempotency_key,"},
	} {
		if n := strings.Count(javaForm, rename.from); n != 1 {
			t.Fatalf("migration 130 contains %d copies of %q, want 1: the fixture no longer renames what it thinks it does",
				n, rename.from)
		}
		javaForm = strings.Replace(javaForm, rename.from, rename.to, 1)
	}

	argNames := func() string {
		t.Helper()
		return scalar[string](t, conn, `SELECT string_agg(array_to_string(p.proargnames, ','), ';') FROM pg_proc p
			JOIN pg_namespace n ON n.oid = p.pronamespace
			WHERE n.nspname = 'dbos' AND p.proname = 'send_message'`)
	}
	const javaArgs = "destination_id,message,topic,idempotency_key"
	const sharedArgs = "destination_id,message,topic,message_id"

	// Dropped here rather than by the rendered migration, so the seed does not
	// depend on the fix it is there to test.
	exec(t, conn, `DROP FUNCTION "dbos".send_message(TEXT, JSON, TEXT, TEXT)`)
	exec(t, conn, javaForm)
	if got := argNames(); got != javaArgs {
		t.Fatalf("seeded send_message has parameters %q, want %q", got, javaArgs)
	}

	for _, from := range []string{javaArgs, sharedArgs} {
		exec(t, conn, `UPDATE "dbos".dbos_migrations SET version = 129`)
		runMigrateOrFail(t, "--db-url", dbURL)

		if got := argNames(); got != sharedArgs {
			t.Errorf("migrating from %q left send_message with parameters %q, want %q", from, got, sharedArgs)
		}
		if got := scalar[int64](t, conn, `SELECT version FROM "dbos".dbos_migrations`); got != migrations.LatestVersion() {
			t.Errorf("migrating from %q recorded version %d, want %d", from, got, migrations.LatestVersion())
		}
		// Dropping the function discards its settings, so the hardening has to
		// be reapplied, not inherited.
		if !e.cockroach {
			config := scalar[string](t, conn, `SELECT COALESCE(array_to_string(p.proconfig, ','), '') FROM pg_proc p
				JOIN pg_namespace n ON n.oid = p.pronamespace
				WHERE n.nspname = 'dbos' AND p.proname = 'send_message'`)
			if !strings.Contains(config, "search_path=pg_catalog, pg_temp") {
				t.Errorf("migrating from %q left send_message without its search_path setting: %q", from, config)
			}
		}
	}
}

// TestMigrateTimestampsEnqueuedWorkflowsAtStatementTimeIntegration checks
// migration 132: enqueue_workflow stamps a workflow when the row is written,
// not when the enqueuing transaction began, so a transaction that starts first
// but enqueues after another has committed sorts behind it. Before 132 the
// function wrote now(), the transaction's start time, and the order inverted.
func TestMigrateTimestampsEnqueuedWorkflowsAtStatementTimeIntegration(t *testing.T) {
	t.Parallel()
	e := startEngine(t)
	dbURL := e.url(e.migratedDatabase(t))
	early, late := connect(t, dbURL), connect(t, dbURL)
	ctx := context.Background()

	// Positional, because CockroachDB does not parse named-argument notation
	// (name => value). The parameters are workflow_name, queue_name,
	// positional_args, named_args, class_name, config_name and workflow_id;
	// the rest take their defaults.
	const enqueue = `SELECT "dbos".enqueue_workflow(
		'wf', 'unserved_queue', ARRAY[]::JSON[], '{}'::JSON, NULL, NULL, $1::TEXT)`
	const clockMs = `SELECT (EXTRACT(epoch FROM clock_timestamp()) * 1000)::bigint`

	tx, err := early.Begin(ctx)
	if err != nil {
		t.Fatalf("begin: %v", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	var earlyStart int64
	if err := tx.QueryRow(ctx, `SELECT (EXTRACT(epoch FROM now()) * 1000)::bigint`).Scan(&earlyStart); err != nil {
		t.Fatalf("read transaction start: %v", err)
	}
	// Let the clock pass the early transaction's start, so the two
	// timestamps cannot tie.
	for deadline := time.Now().Add(5 * time.Second); scalar[int64](t, late, clockMs) <= earlyStart; {
		if time.Now().After(deadline) {
			t.Fatal("the database clock did not advance past the transaction start")
		}
		time.Sleep(10 * time.Millisecond)
	}

	exec(t, late, enqueue, "late")
	if _, err := tx.Exec(ctx, enqueue, "early"); err != nil {
		t.Fatalf("enqueue in the early transaction: %v", err)
	}
	if err := tx.Commit(ctx); err != nil {
		t.Fatalf("commit: %v", err)
	}

	order := scalar[string](t, late, `SELECT string_agg(workflow_uuid, ',' ORDER BY created_at, workflow_uuid)
		FROM "dbos".workflow_status WHERE workflow_uuid IN ('early', 'late')`)
	if order != "late,early" {
		t.Errorf("workflows ordered by created_at are %q, want %q", order, "late,early")
	}
	if n := scalar[int64](t, late, `SELECT count(*) FROM "dbos".workflow_input
		WHERE workflow_uuid IN ('early', 'late')`); n != 2 {
		t.Errorf("%d of 2 enqueued workflows have their inputs recorded", n)
	}
}

// TestMigrateEnqueuesWorkflowsOnDurableObjectsIntegration checks migration 141:
// enqueue_workflow takes object_name and object_id, records them on the
// workflow, and refuses one without the other. The old signature is dropped,
// so a call naming only the leading parameters still resolves to one function.
func TestMigrateEnqueuesWorkflowsOnDurableObjectsIntegration(t *testing.T) {
	t.Parallel()
	e := startEngine(t)
	conn := connect(t, e.url(e.migratedDatabase(t)))
	ctx := context.Background()

	// Positional, because CockroachDB does not parse named-argument notation.
	// object_name and object_id are the last two of nineteen parameters.
	const enqueue = `SELECT "dbos".enqueue_workflow(
		'wf', 'unserved_queue', ARRAY[]::JSON[], '{}'::JSON, NULL, NULL, $1::TEXT,
		NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, $2::TEXT, $3::TEXT)`

	exec(t, conn, enqueue, "on-object", "Counter", "c-1")
	var objectName, objectID string
	if err := conn.QueryRow(ctx, `SELECT object_name, object_id FROM "dbos".workflow_status
		WHERE workflow_uuid = 'on-object'`).Scan(&objectName, &objectID); err != nil {
		t.Fatalf("read the enqueued workflow: %v", err)
	}
	if objectName != "Counter" || objectID != "c-1" {
		t.Errorf("workflow recorded object %s/%s, want Counter/c-1", objectName, objectID)
	}

	if _, err := conn.Exec(ctx, enqueue, "half-object", "Counter", nil); err == nil {
		t.Error("enqueue_workflow accepted an object_name without an object_id")
	}

	// The seven-argument form the SDKs' SQL clients use must stay unambiguous.
	exec(t, conn, `SELECT "dbos".enqueue_workflow(
		'wf', 'unserved_queue', ARRAY[]::JSON[], '{}'::JSON, NULL, NULL, $1::TEXT)`, "plain")
	if n := scalar[int64](t, conn, `SELECT count(*) FROM pg_proc p JOIN pg_namespace n ON n.oid = p.pronamespace
		WHERE n.nspname = 'dbos' AND p.proname = 'enqueue_workflow'`); n != 1 {
		t.Errorf("%d enqueue_workflow overloads exist, want 1", n)
	}
}
