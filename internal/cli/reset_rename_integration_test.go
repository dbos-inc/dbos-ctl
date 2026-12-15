//go:build integration

package cli

import (
	"context"
	"fmt"
	"io"
	"slices"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5"

	"github.com/dbos-inc/dbos-ctl/internal/migrations"
)

func runResetOrFail(t *testing.T, args ...string) string {
	t.Helper()
	cmd, out := newResetCmd(t, append(args, "--force")...)
	if err := cmd.Execute(); err != nil {
		t.Fatalf("dbosctl reset %s: %v\n%s", strings.Join(args, " "), err, out)
	}
	return out.String()
}

func runRenameOrFail(t *testing.T, args ...string) string {
	t.Helper()
	cmd, out := newRenameCmd(t, append(args, "--force")...)
	if err := cmd.Execute(); err != nil {
		t.Fatalf("dbosctl rename-application %s: %v\n%s", strings.Join(args, " "), err, out)
	}
	return out.String()
}

// seedWorkflow inserts a workflow, one step for it, and its input and output
// payloads, owned by application (empty inserts NULL, i.e. a row no application
// owns). The payload rows carry no owner of their own: since migration 109 they
// are keyed only by the workflow, which is the whole reason a scoped reset has
// to reach them through workflow_status.
func seedWorkflow(t *testing.T, conn *pgx.Conn, id, status, application string) {
	t.Helper()
	var owner any
	if application != "" {
		owner = application
	}
	exec(t, conn, `INSERT INTO dbos.workflow_status (workflow_uuid, status, name, application_name)
	               VALUES ($1, $2, 'test.workflow', $3)`, id, status, owner)
	exec(t, conn, `INSERT INTO dbos.operation_outputs (workflow_uuid, function_id, function_name, application_name)
	               VALUES ($1, 0, 'step', $2)`, id, owner)
	exec(t, conn, `INSERT INTO dbos.workflow_input (workflow_uuid, inputs) VALUES ($1, '{}')`, id)
	exec(t, conn, `INSERT INTO dbos.workflow_output (workflow_uuid, output) VALUES ($1, '{}')`, id)
}

func seedOwnedRows(t *testing.T, conn *pgx.Conn, suffix, application string) {
	t.Helper()
	var owner any
	if application != "" {
		owner = application
	}
	exec(t, conn, `INSERT INTO dbos.queues (queue_id, name, application_name) VALUES ($1, $2, $3)`,
		"q-"+suffix, "queue-"+suffix, owner)
	exec(t, conn, `INSERT INTO dbos.workflow_schedules (schedule_id, schedule_name, workflow_name, schedule, context, application_name)
	               VALUES ($1, $2, 'test.scheduled', '* * * * *', '{}', $3)`,
		"s-"+suffix, "schedule-"+suffix, owner)
	exec(t, conn, `INSERT INTO dbos.application_versions (version_id, version_name, application_name) VALUES ($1, $2, $3)`,
		"v-"+suffix, "version-"+suffix, owner)
	// Object state is never unclaimed: application_name is NOT NULL there.
	if application != "" {
		exec(t, conn, `INSERT INTO dbos.durable_object_state (application_name, object_name, object_id, key, value)
		               VALUES ($1, 'Counter', $2, 'count', '1')`, application, "obj-"+suffix)
	}
}

func exec(t *testing.T, conn *pgx.Conn, query string, args ...any) {
	t.Helper()
	if _, err := conn.Exec(context.Background(), query, args...); err != nil {
		t.Fatalf("exec %q: %v", query, err)
	}
}

func countRows(t *testing.T, conn *pgx.Conn, table string) int64 {
	t.Helper()
	return scalar[int64](t, conn, "SELECT count(*) FROM dbos."+table)
}

// TestResetEmptiesWithoutUnmigratingIntegration is the whole argument for the
// default: after a reset the database is empty *and still migrated*, so an
// application can start against it without anyone running migrate again.
func TestResetEmptiesWithoutUnmigratingIntegration(t *testing.T) {
	t.Parallel()
	e := startEngine(t)
	dbURL := e.url(e.migratedDatabase(t))

	conn := connect(t, dbURL)
	seedWorkflow(t, conn, "wf-1", "SUCCESS", "app")
	seedWorkflow(t, conn, "wf-2", "PENDING", "app")
	seedOwnedRows(t, conn, "1", "app")

	runResetOrFail(t, "--db-url", dbURL)

	for _, table := range []string{"workflow_status", "operation_outputs", "queues", "workflow_schedules", "application_versions", "durable_object_state"} {
		if n := countRows(t, conn, table); n != 0 {
			t.Errorf("%s still holds %d row(s) after reset", table, n)
		}
	}
	// The two things that make this a reset rather than a teardown.
	if got := scalar[int64](t, conn, `SELECT version FROM dbos.dbos_migrations`); got != migrations.LatestVersion() {
		t.Errorf("migration version is %d after reset, want %d: the schema was un-migrated", got, migrations.LatestVersion())
	}
	if !scalar[bool](t, conn, `SELECT EXISTS(SELECT 1 FROM information_schema.tables WHERE table_schema='dbos' AND table_name='workflow_status')`) {
		t.Error("workflow_status no longer exists after reset")
	}
}

// TestResetReportsWhatEachTableLostIntegration pins the ordering rule. Every
// foreign key in the schema cascades from workflow_status, so emptying it first
// would clear the child tables and leave their own DELETE reporting zero rows
// for a table it had just emptied. The counts are the only thing that notices,
// which is exactly why it needs a test rather than a comment.
func TestResetReportsWhatEachTableLostIntegration(t *testing.T) {
	t.Parallel()
	e := startEngine(t)
	dbURL := e.url(e.migratedDatabase(t))

	conn := connect(t, dbURL)
	seedWorkflow(t, conn, "wf-1", "SUCCESS", "app")
	seedWorkflow(t, conn, "wf-2", "SUCCESS", "app")

	out := runResetOrFail(t, "--db-url", dbURL)

	// Two workflows and their two steps: both lines must show 2, not the 0 a
	// cascade would leave behind.
	for _, want := range []string{"Emptied workflow_status (2 rows)", "Emptied operation_outputs (2 rows)"} {
		if !strings.Contains(out, want) {
			t.Errorf("reset did not report %q; a cascade emptied the table before its own delete:\n%s", want, out)
		}
	}
	// The child has to be reported before the parent, since that ordering is
	// what makes the number above true.
	if strings.Index(out, "Emptied operation_outputs") > strings.Index(out, "Emptied workflow_status") {
		t.Errorf("workflow_status was emptied before the tables that reference it:\n%s", out)
	}
	// The same counts go to stdout, as a table by default: the log lines above
	// are progress on stderr, the table is the result.
	if !strings.Contains(out, "TABLE") || !strings.Contains(out, "ROWS") {
		t.Errorf("reset did not write its per-table counts as a table:\n%s", out)
	}

	// And as JSON on request, so a scripted reset reads them without parsing
	// anything. Re-run against the now-empty schema: the shape is what is under
	// test, not the numbers.
	jsonOut := runResetOrFail(t, "--db-url", dbURL, "-o", "json")
	if !strings.Contains(jsonOut, `"table": "workflow_status"`) || !strings.Contains(jsonOut, `"rows":`) {
		t.Errorf("reset -o json did not write its per-table counts as JSON:\n%s", jsonOut)
	}
}

// TestSystemTablesMatchTheMigratedSchemaIntegration is what makes naming the
// tables safe instead of merely convenient. The list is compiled in so a reset
// can never touch a table DBOS did not create; the risk it takes on is going
// stale, and a migration that added a table would then leave it full while the
// command reported success. Compare the list against a real migrated schema so
// that adding a migration without adding its table fails here.
func TestSystemTablesMatchTheMigratedSchemaIntegration(t *testing.T) {
	t.Parallel()
	e := startEngine(t)
	dbURL := e.url(database(t))
	runMigrateOrFail(t, "--db-url", dbURL)

	conn := connect(t, dbURL)
	rows, err := conn.Query(context.Background(),
		`SELECT table_name FROM information_schema.tables
		 WHERE table_schema = 'dbos' AND table_type = 'BASE TABLE'`)
	if err != nil {
		t.Fatalf("list tables: %v", err)
	}
	defer rows.Close()

	actual, spared := map[string]bool{}, map[string]bool{}
	for rows.Next() {
		var name string
		if err := rows.Scan(&name); err != nil {
			t.Fatal(err)
		}
		// The tables a reset spares are deliberately not in the list.
		if slices.Contains(migrations.SparedTables, name) {
			spared[name] = true
		} else {
			actual[name] = true
		}
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	for _, table := range migrations.SparedTables {
		if !spared[table] {
			t.Errorf("SparedTables names %q, which a migrated schema does not have", table)
		}
	}

	named := map[string]bool{}
	for _, table := range migrations.SystemTables {
		named[table] = true
		if !actual[table] {
			t.Errorf("SystemTables names %q, which a migrated schema does not have", table)
		}
	}
	for table := range actual {
		if !named[table] {
			t.Errorf("a migrated schema has %q, which SystemTables does not name: a reset would leave it full", table)
		}
	}
}

// A second reset must be as safe as the first: nothing to delete is not an
// error, which is what makes this usable between test runs.
func TestResetIsRepeatableIntegration(t *testing.T) {
	t.Parallel()
	e := startEngine(t)
	dbURL := e.url(e.migratedDatabase(t))

	runResetOrFail(t, "--db-url", dbURL)
	runResetOrFail(t, "--db-url", dbURL)
}

// A schema migrated past what this build knows may carry tables neither command
// names, and both work from compiled-in lists. Reset would leave such a table
// full and report success; rename would leave its rows under the old name and
// report success, which is the half-renamed application the whole design avoids.
// Both must refuse, and refuse before doing anything.
func TestSysdbCommandsRefuseASchemaAheadOfTheBinaryIntegration(t *testing.T) {
	t.Parallel()
	e := startEngine(t)
	dbURL := e.url(e.migratedDatabase(t))

	conn := connect(t, dbURL)
	seedWorkflow(t, conn, "wf-1", "SUCCESS", "old-app")
	seedOwnedRows(t, conn, "old", "old-app")
	// Stand in for a newer SDK having migrated this schema.
	exec(t, conn, `UPDATE dbos.dbos_migrations SET version = $1`, migrations.LatestVersion()+1)

	resetCmd, resetOut := newResetCmd(t, "--db-url", dbURL, "--force")
	if err := resetCmd.Execute(); err == nil {
		t.Errorf("reset emptied a schema ahead of the binary:\n%s", resetOut)
	} else if !strings.Contains(err.Error(), "upgrade dbosctl") {
		t.Errorf("reset refusal does not name the fix: %v", err)
	}

	renameCmd, renameOut := newRenameCmd(t, "--db-url", dbURL, "--from", "old-app", "--to", "new-app", "--force")
	if err := renameCmd.Execute(); err == nil {
		t.Errorf("rename re-owned rows in a schema ahead of the binary:\n%s", renameOut)
	} else if !strings.Contains(err.Error(), "upgrade dbosctl") {
		t.Errorf("rename refusal does not name the fix: %v", err)
	}

	// Refusing has to mean nothing moved. A rename that renamed the tables it
	// knows and then reported a version error would leave exactly the split
	// ownership the refusal exists to prevent.
	if n := scalar[int64](t, conn, `SELECT count(*) FROM dbos.workflow_status WHERE application_name = 'old-app'`); n != 1 {
		t.Errorf("the refused rename moved workflow rows anyway: %d left under the old name", n)
	}
	if n := scalar[int64](t, conn, `SELECT count(*) FROM dbos.queues WHERE application_name = 'old-app'`); n != 1 {
		t.Errorf("the refused rename moved queue rows anyway: %d left under the old name", n)
	}
	if n := scalar[int64](t, conn, `SELECT count(*) FROM dbos.workflow_status WHERE application_name = 'new-app'`); n != 0 {
		t.Errorf("the refused rename created %d row(s) under the new name", n)
	}
}

// The other direction from the check above. Migrations 100-104 add
// application_name a table at a time and each commits on its own, so a migrate
// interrupted inside that range leaves a schema carrying some of the columns and
// not others. That is a migration to finish rather than a shape to work around:
// the rename must refuse, say which tables are short, and move nothing.
func TestRenameRefusesAHalfMigratedSchemaIntegration(t *testing.T) {
	t.Parallel()
	e := startEngine(t)
	dbURL := e.url(e.migratedDatabase(t))

	conn := connect(t, dbURL)
	seedWorkflow(t, conn, "wf-1", "SUCCESS", "old-app")
	seedOwnedRows(t, conn, "old", "old-app")
	// Stand in for a migrate that stopped at 103, before the steps column. Only
	// operation_outputs is dropped, which nothing else references -- the columns
	// with dependants are what the pre-100 test below builds a real schema for.
	exec(t, conn, `ALTER TABLE dbos.operation_outputs DROP COLUMN application_name`)

	cmd, out := newRenameCmd(t, "--db-url", dbURL, "--from", "old-app", "--to", "new-app", "--force")
	err := cmd.Execute()
	if err == nil {
		t.Fatalf("rename proceeded across a half-migrated schema:\n%s", out)
	}
	if !strings.Contains(err.Error(), "operation_outputs") {
		t.Errorf("refusal does not name the table that is short: %v", err)
	}
	if !strings.Contains(err.Error(), "sysdb migrate") {
		t.Errorf("refusal does not name the fix: %v", err)
	}

	// Refusing has to mean nothing moved: a rename that took the four tables it
	// could and then reported an error would leave the split ownership it exists
	// to prevent.
	if n := scalar[int64](t, conn, `SELECT count(*) FROM dbos.workflow_status WHERE application_name = 'old-app'`); n != 1 {
		t.Errorf("the refused rename moved workflow rows anyway: %d left under the old name", n)
	}
	if n := scalar[int64](t, conn, `SELECT count(*) FROM dbos.queues WHERE application_name = 'old-app'`); n != 1 {
		t.Errorf("the refused rename moved queue rows anyway: %d left under the old name", n)
	}
}

// A schema older than migration 100 records no ownership anywhere, so a rename
// has nothing it could move. Say that, rather than report a successful rename of
// nothing.
func TestRenameRefusesASchemaWithNoOwnershipColumnsIntegration(t *testing.T) {
	t.Parallel()
	e := startEngine(t)
	dbURL := e.url(e.migratedDatabase(t))

	conn := connect(t, dbURL)

	// Build a genuine pre-100 schema rather than hacking the columns off a
	// current one. Demolition runs into everything else that references
	// application_name, and the list is engine-specific: CockroachDB refuses
	// over the partial indexes from migrations 106 and 107, and again over the
	// enqueue_workflow function. Applying only the migrations that predate the
	// column is both portable and the thing actually being described.
	const oldSchema = "dbos_pre100"
	exec(t, conn, `CREATE SCHEMA `+oldSchema)
	for _, m := range migrations.BuildMigrations(oldSchema, e.cockroach, e.listenNotify) {
		if m.Version >= migrations.SharedMigrationBase {
			break
		}
		exec(t, conn, m.SQL)
	}

	cmd, out := newRenameCmd(t, "--db-url", dbURL, "--schema", oldSchema, "--from", "old-app", "--to", "new-app", "--force")
	err := cmd.Execute()
	if err == nil {
		t.Fatalf("rename reported success against a schema that records no ownership:\n%s", out)
	}
	if !strings.Contains(err.Error(), "predates migration 100") {
		t.Errorf("refusal does not explain why: %v", err)
	}
}

// TestResetScopedToApplicationIntegration covers the shared system database:
// one application's history goes, its neighbour's stays, and everything hanging
// off the deleted workflows goes with them.
func TestResetScopedToApplicationIntegration(t *testing.T) {
	t.Parallel()
	e := startEngine(t)
	dbURL := e.url(e.migratedDatabase(t))

	conn := connect(t, dbURL)
	seedWorkflow(t, conn, "billing-1", "SUCCESS", "billing")
	seedWorkflow(t, conn, "orders-1", "SUCCESS", "orders")
	seedWorkflow(t, conn, "unclaimed-1", "SUCCESS", "")
	seedOwnedRows(t, conn, "billing", "billing")
	seedOwnedRows(t, conn, "orders", "orders")

	runResetOrFail(t, "--db-url", dbURL, "--app", "billing")

	if n := scalar[int64](t, conn, `SELECT count(*) FROM dbos.workflow_status WHERE application_name = 'billing'`); n != 0 {
		t.Errorf("billing still has %d workflow(s)", n)
	}
	// By its own application_name, not by a cascade: migration 112 dropped the
	// foreign key operation_outputs used to be reachable through.
	if n := scalar[int64](t, conn, `SELECT count(*) FROM dbos.operation_outputs WHERE workflow_uuid = 'billing-1'`); n != 0 {
		t.Errorf("billing's steps survived its workflows: %d row(s)", n)
	}
	// The payload tables have neither an application_name nor a cascade, so a
	// scoped reset reaches them only by naming the workflows they belong to,
	// before workflow_status is emptied. Getting that order wrong leaves them
	// orphaned with no owner left to identify them by.
	for _, table := range []string{"workflow_input", "workflow_output"} {
		if n := scalar[int64](t, conn, `SELECT count(*) FROM dbos.`+table+` WHERE workflow_uuid = 'billing-1'`); n != 0 {
			t.Errorf("billing's %s row survived its workflows: %d row(s)", table, n)
		}
		if n := scalar[int64](t, conn, `SELECT count(*) FROM dbos.`+table+` WHERE workflow_uuid = 'orders-1'`); n != 1 {
			t.Errorf("orders lost its %s row to billing's reset: %d row(s), want 1", table, n)
		}
		if n := scalar[int64](t, conn, `SELECT count(*) FROM dbos.`+table+` WHERE workflow_uuid = 'unclaimed-1'`); n != 1 {
			t.Errorf("an unclaimed %s row was taken by a scoped reset: %d row(s), want 1", table, n)
		}
	}
	// Object state has no foreign key either, so only its own application_name
	// scopes it.
	if n := scalar[int64](t, conn, `SELECT count(*) FROM dbos.durable_object_state WHERE application_name = 'billing'`); n != 0 {
		t.Errorf("billing still has %d object state row(s)", n)
	}
	if n := scalar[int64](t, conn, `SELECT count(*) FROM dbos.durable_object_state WHERE application_name = 'orders'`); n != 1 {
		t.Errorf("orders lost object state to billing's reset: %d row(s), want 1", n)
	}
	if n := scalar[int64](t, conn, `SELECT count(*) FROM dbos.workflow_status WHERE application_name = 'orders'`); n != 1 {
		t.Errorf("orders lost workflows to billing's reset: %d row(s), want 1", n)
	}
	if n := scalar[int64](t, conn, `SELECT count(*) FROM dbos.operation_outputs WHERE workflow_uuid = 'orders-1'`); n != 1 {
		t.Errorf("orders lost steps to billing's reset: %d row(s), want 1", n)
	}
	// Unclaimed rows belong to no application, so a scoped reset is not the
	// thing that should decide their fate.
	if n := scalar[int64](t, conn, `SELECT count(*) FROM dbos.workflow_status WHERE application_name IS NULL`); n != 1 {
		t.Errorf("unclaimed workflows were taken by a scoped reset: %d row(s), want 1", n)
	}
	if n := scalar[int64](t, conn, `SELECT count(*) FROM dbos.queues WHERE application_name = 'orders'`); n != 1 {
		t.Error("orders lost its queue to billing's reset")
	}
}

func TestResetDropDatabaseIntegration(t *testing.T) {
	t.Parallel()
	e := startEngine(t)
	name := e.migratedDatabase(t)
	dbURL := e.url(name)

	runResetOrFail(t, "--db-url", dbURL, "--drop-database")

	admin := connect(t, e.url("postgres"))
	if scalar[bool](t, admin, `SELECT EXISTS(SELECT 1 FROM pg_database WHERE datname = $1)`, name) {
		t.Error("the database still exists after --drop-database")
	}
}

// TestRenameMovesEveryOwnedKindIntegration checks the six row kinds the counts
// report, and that a rename leaves nothing behind under the old name.
func TestRenameMovesEveryOwnedKindIntegration(t *testing.T) {
	t.Parallel()
	e := startEngine(t)
	dbURL := e.url(e.migratedDatabase(t))

	conn := connect(t, dbURL)
	seedWorkflow(t, conn, "wf-terminal", "SUCCESS", "old-app")
	seedWorkflow(t, conn, "wf-pending", "PENDING", "old-app")
	seedWorkflow(t, conn, "wf-enqueued", "ENQUEUED", "old-app")
	// DELAYED counts as in-flight: it is scheduled to run, not finished, so it
	// must move with the version rows rather than in the batched tail.
	seedWorkflow(t, conn, "wf-delayed", "DELAYED", "old-app")
	// SUSPENDED likewise: a recv parked in the database, waiting on a send.
	seedWorkflow(t, conn, "wf-suspended", "SUSPENDED", "old-app")
	seedOwnedRows(t, conn, "old", "old-app")
	seedWorkflow(t, conn, "wf-other", "SUCCESS", "other-app")

	// -o json: the assertions below are about the counts a script reads, which
	// is the JSON rendering. The default table is covered where reset's counts
	// are.
	out := runRenameOrFail(t, "--db-url", dbURL, "--from", "old-app", "--to", "new-app", "-o", "json")

	if n := scalar[int64](t, conn, `SELECT count(*) FROM dbos.workflow_status WHERE application_name = 'old-app'`); n != 0 {
		t.Errorf("%d workflow(s) left under the old name", n)
	}
	if n := scalar[int64](t, conn, `SELECT count(*) FROM dbos.workflow_status WHERE application_name = 'new-app'`); n != 5 {
		t.Errorf("new-app owns %d workflow(s), want 5", n)
	}
	if n := scalar[int64](t, conn, `SELECT count(*) FROM dbos.operation_outputs WHERE application_name = 'new-app'`); n != 5 {
		t.Errorf("new-app owns %d step(s), want 5", n)
	}
	for _, table := range []string{"queues", "workflow_schedules", "application_versions", "durable_object_state"} {
		n := scalar[int64](t, conn, fmt.Sprintf(`SELECT count(*) FROM dbos.%s WHERE application_name = 'new-app'`, table))
		if n != 1 {
			t.Errorf("new-app owns %d row(s) in %s, want 1", n, table)
		}
	}
	// A rename is scoped to the application named, not to everything present.
	if n := scalar[int64](t, conn, `SELECT count(*) FROM dbos.workflow_status WHERE application_name = 'other-app'`); n != 1 {
		t.Errorf("another application's workflows were re-owned: %d row(s), want 1", n)
	}
	for _, want := range []string{`"workflows": 5`, `"steps": 5`, `"queues": 1`, `"schedules": 1`, `"versions": 1`, `"object_state": 1`} {
		if !strings.Contains(out, want) {
			t.Errorf("reported counts are missing %s:\n%s", want, out)
		}
	}
}

// TestRenameReportsNothingWhenTheFirstTransactionRollsBackIntegration forces a
// failure partway through the opening transaction. Queues and schedules have
// already been updated at that point, so the counts would happily report them —
// but the rollback takes them back, and a count of rows that did not move is
// worse than no count at all.
func TestRenameReportsNothingWhenTheFirstTransactionRollsBackIntegration(t *testing.T) {
	t.Parallel()
	e := startEngine(t)
	dbURL := e.url(e.migratedDatabase(t))

	conn := connect(t, dbURL)
	seedWorkflow(t, conn, "wf-1", "SUCCESS", "old-app")
	seedOwnedRows(t, conn, "old", "old-app")
	// Make the third table the transaction touches reject the write, so the
	// first two succeed and then it fails with work already done.
	//
	// A constraint rather than dropping the table, which is what this used to
	// do: a missing application_versions is now caught by the precondition
	// check before the transaction opens, so the rename would fail without ever
	// reaching the rollback this is about — passing the test for the wrong
	// reason. The column has to be there and the UPDATE has to fail.
	exec(t, conn, `ALTER TABLE dbos.application_versions
	               ADD CONSTRAINT reject_the_rename CHECK (application_name <> 'new-app')`)

	// Called directly rather than through the command: the CLI discards the
	// counts when it gets an error, so the contract this is about — what the
	// counts say alongside a failure — is only visible here.
	counts, err := migrations.RenameApplication(context.Background(), dbURL, migrations.RenameInput{
		OldName: "old-app",
		NewName: "new-app",
	}, io.Discard)
	if err == nil {
		t.Fatal("rename succeeded against a schema missing application_versions")
	}

	// The rollback: the queue and schedule updates that did run must be gone.
	for _, table := range []string{"queues", "workflow_schedules"} {
		n := scalar[int64](t, conn, fmt.Sprintf(`SELECT count(*) FROM dbos.%s WHERE application_name = 'new-app'`, table))
		if n != 0 {
			t.Errorf("%s kept %d row(s) re-owned by a transaction that rolled back", table, n)
		}
	}
	// And nothing may be reported as moved, since nothing was.
	if counts != (migrations.ApplicationRowCounts{}) {
		t.Errorf("counts report %+v after a rollback that moved nothing", counts)
	}
}

// Unclaimed rows are never implied. They move only when asked for, because
// claiming rows that predate system-database sharing is a decision.
func TestRenameAdoptsUnclaimedRowsOnlyWhenAskedIntegration(t *testing.T) {
	t.Parallel()
	e := startEngine(t)
	dbURL := e.url(e.migratedDatabase(t))

	conn := connect(t, dbURL)
	seedWorkflow(t, conn, "wf-owned", "SUCCESS", "old-app")
	seedWorkflow(t, conn, "wf-unclaimed", "SUCCESS", "")

	runRenameOrFail(t, "--db-url", dbURL, "--from", "old-app", "--to", "new-app")
	if n := scalar[int64](t, conn, `SELECT count(*) FROM dbos.workflow_status WHERE application_name IS NULL`); n != 1 {
		t.Fatalf("unclaimed rows were adopted without --adopt-unclaimed-rows: %d left, want 1", n)
	}

	runRenameOrFail(t, "--db-url", dbURL, "--to", "new-app", "--adopt-unclaimed-rows")
	if n := scalar[int64](t, conn, `SELECT count(*) FROM dbos.workflow_status WHERE application_name IS NULL`); n != 0 {
		t.Errorf("--adopt-unclaimed-rows left %d unclaimed row(s)", n)
	}
	if n := scalar[int64](t, conn, `SELECT count(*) FROM dbos.workflow_status WHERE application_name = 'new-app'`); n != 2 {
		t.Errorf("new-app owns %d workflow(s), want 2", n)
	}
}

// A batch size below the row count drives the watermark loop through several
// passes. If ranges were mis-bounded this either loops forever or leaves rows,
// and both show up here.
func TestRenameBatchesTerminalWorkflowsIntegration(t *testing.T) {
	t.Parallel()
	e := startEngine(t)
	dbURL := e.url(e.migratedDatabase(t))

	conn := connect(t, dbURL)
	const total = 7
	for i := 0; i < total; i++ {
		seedWorkflow(t, conn, fmt.Sprintf("wf-%02d", i), "SUCCESS", "old-app")
	}

	out := runRenameOrFail(t, "--db-url", dbURL, "--from", "old-app", "--to", "new-app", "--batch-size", "2", "-o", "json")

	if n := scalar[int64](t, conn, `SELECT count(*) FROM dbos.workflow_status WHERE application_name = 'new-app'`); n != total {
		t.Errorf("batched rename moved %d workflow(s), want %d", n, total)
	}
	if n := scalar[int64](t, conn, `SELECT count(*) FROM dbos.operation_outputs WHERE application_name = 'new-app'`); n != total {
		t.Errorf("batched rename moved %d step(s), want %d", n, total)
	}
	if !strings.Contains(out, fmt.Sprintf(`"workflows": %d`, total)) {
		t.Errorf("counts do not add up across batches:\n%s", out)
	}
}

// The name check informs a prompt, so what matters is that it finds a name
// wherever an application can have left one — including in the history tables,
// which it only reaches for a name the small ones do not carry — and that it
// stays quiet rather than failing when the schema records no ownership at all.
func TestRenameApplicationNameInUseIntegration(t *testing.T) {
	t.Parallel()
	e := startEngine(t)
	dbURL := e.url(e.migratedDatabase(t))

	conn := connect(t, dbURL)
	// Registered but with no history, which is what a freshly started
	// application looks like.
	seedOwnedRows(t, conn, "registered", "registered-app")
	// The opposite: history left behind by an application that no longer runs,
	// found only in the two tables the probe reaches last.
	seedWorkflow(t, conn, "wf-history", "SUCCESS", "retired-app")
	// Unclaimed rows belong to no name, so no name is in use because of them.
	seedWorkflow(t, conn, "wf-unclaimed", "SUCCESS", "")

	for _, tc := range []struct {
		name   string
		schema string
		want   bool
	}{
		{name: "registered-app", schema: "dbos", want: true},
		{name: "retired-app", schema: "dbos", want: true},
		{name: "free-app", schema: "dbos", want: false},
		// A schema holding no application_name columns is not an error here: the
		// rename refuses it afterwards with a message that says which kind of
		// unmigrated it is, and failing first would replace that with a worse one.
		{name: "registered-app", schema: "dbos_missing", want: false},
	} {
		t.Run(tc.name+"/"+tc.schema, func(t *testing.T) {
			inUse, err := migrations.ApplicationNameInUse(context.Background(), dbURL, tc.schema, tc.name)
			if err != nil {
				t.Fatalf("ApplicationNameInUse(%q, %q): %v", tc.schema, tc.name, err)
			}
			if inUse != tc.want {
				t.Errorf("%q in use in %s = %v, want %v", tc.name, tc.schema, inUse, tc.want)
			}
		})
	}
}

// End to end at the prompt: the two questions are asked in front of the
// confirmation, and answering it still renames.
func TestRenameWarnsAboutTheNewNameBeforeConfirmingIntegration(t *testing.T) {
	t.Parallel()
	e := startEngine(t)
	dbURL := e.url(e.migratedDatabase(t))

	conn := connect(t, dbURL)
	seedWorkflow(t, conn, "wf-old", "SUCCESS", "old-app")
	seedOwnedRows(t, conn, "taken", "Taken App")

	asTerminal(t)
	cmd, out := newRenameCmd(t, "--db-url", dbURL, "--from", "old-app", "--to", "Taken App")
	cmd.SetIn(strings.NewReader("y\n"))
	if err := cmd.Execute(); err != nil {
		t.Fatalf("rename: %v\n%s", err, out)
	}
	for _, want := range []string{"is not a valid DBOS application name", "already owns rows"} {
		if !strings.Contains(out.String(), want) {
			t.Errorf("the prompt did not mention %q:\n%s", want, out)
		}
	}
	if n := scalar[int64](t, conn, `SELECT count(*) FROM dbos.workflow_status WHERE application_name = 'Taken App'`); n != 1 {
		t.Errorf("a confirmed rename moved %d workflow(s), want 1", n)
	}
}

// Declining leaves the rows where they were, which is the whole point of
// putting the warnings in front of the question.
func TestRenameDecliningTheWarningMovesNothingIntegration(t *testing.T) {
	t.Parallel()
	e := startEngine(t)
	dbURL := e.url(e.migratedDatabase(t))

	conn := connect(t, dbURL)
	seedWorkflow(t, conn, "wf-old", "SUCCESS", "old-app")

	asTerminal(t)
	cmd, out := newRenameCmd(t, "--db-url", dbURL, "--from", "old-app", "--to", "New App")
	cmd.SetIn(strings.NewReader("n\n"))
	if err := cmd.Execute(); err != nil {
		t.Fatalf("declining a rename is not an error: %v\n%s", err, out)
	}
	if !strings.Contains(out.String(), "is not a valid DBOS application name") {
		t.Errorf("the prompt did not question the name:\n%s", out)
	}
	if n := scalar[int64](t, conn, `SELECT count(*) FROM dbos.workflow_status WHERE application_name = 'old-app'`); n != 1 {
		t.Errorf("a declined rename moved %d workflow(s) anyway", 1-n)
	}
}
