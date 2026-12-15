package cli

import (
	"strings"
	"testing"
)

const oneScheduleJSON = `{"scheduleId":"sch-1","scheduleName":"nightly","status":"ACTIVE","cronExpression":"0 0 * * *","cronTimezone":"UTC","workflowName":"cleanup","automaticBackfill":false,"lastFiredAt":"2026-07-30T00:00:00Z"}`

func TestRunScheduleList(t *testing.T) {
	isolateConfig(t)
	srv, _ := appReadServer(t, "/v2/orgs/local/apps/myapp/schedules", "["+oneScheduleJSON+"]")

	cmd, out := workflowCmdAt(t, srv.URL)
	if err := runScheduleList(cmd, nil); err != nil {
		t.Fatal(err)
	}
	got := out.String()
	for _, want := range []string{"NAME", "STATUS", "CRON", "nightly", "ACTIVE", "cleanup"} {
		if !strings.Contains(got, want) {
			t.Errorf("schedule list missing %q:\n%s", want, got)
		}
	}
}

func TestRunScheduleGet(t *testing.T) {
	isolateConfig(t)
	srv, _ := appReadServer(t, "/v2/orgs/local/apps/myapp/schedules/nightly", oneScheduleJSON)

	cmd, out := workflowCmdAt(t, srv.URL)
	if err := runScheduleGet(cmd, []string{"nightly"}); err != nil {
		t.Fatal(err)
	}
	got := out.String()
	for _, want := range []string{"scheduleName", "nightly", "cronExpression", "workflowName", "cleanup"} {
		if !strings.Contains(got, want) {
			t.Errorf("schedule get detail missing %q:\n%s", want, got)
		}
	}
}

func TestRunSchedulePause(t *testing.T) {
	isolateConfig(t)
	srv, rec := mutationServer(t)

	cmd, out := workflowCmdAt(t, srv.URL)
	if err := runSchedulePause(cmd, []string{"nightly"}); err != nil {
		t.Fatal(err)
	}
	if rec.path != "/v2/orgs/local/apps/myapp/schedules/nightly/pause" {
		t.Errorf("pause hit %q, want the pause path", rec.path)
	}
	if !strings.Contains(out.String(), `paused schedule "nightly"`) {
		t.Errorf("unexpected pause output: %q", out.String())
	}
}

func TestRunScheduleTrigger(t *testing.T) {
	isolateConfig(t)
	srv, _ := forkServer(t, "/v2/orgs/local/apps/myapp/schedules/nightly/trigger", "wf-trig")

	cmd, out := workflowCmdAt(t, srv.URL)
	if err := runScheduleTrigger(cmd, []string{"nightly"}); err != nil {
		t.Fatal(err)
	}
	// scalar output: the bare started workflow ID.
	if got := out.String(); got != "wf-trig\n" {
		t.Errorf("trigger output = %q, want the bare workflow ID", got)
	}
}

func TestRunScheduleBackfill(t *testing.T) {
	isolateConfig(t)
	srv, body := searchServer(t, "/v2/orgs/local/apps/myapp/schedules/nightly/backfill", `{"workflowIds":["wf-1","wf-2"]}`)

	cmd, out := workflowCmdAt(t, srv.URL)
	cmd.Flags().String("since", "", "")
	cmd.Flags().String("until", "", "")
	_ = cmd.Flags().Set("since", "2026-07-01T00:00:00Z")
	_ = cmd.Flags().Set("until", "2026-07-02T00:00:00Z")
	if err := runScheduleBackfill(cmd, []string{"nightly"}); err != nil {
		t.Fatal(err)
	}
	// scalar-list output: the backfilled workflow IDs, one per line.
	if got := out.String(); got != "wf-1\nwf-2\n" {
		t.Errorf("backfill output = %q, want the bare IDs", got)
	}
	if _, ok := (*body)["startTime"]; !ok {
		t.Errorf("backfill did not send startTime: %v", *body)
	}
	if _, ok := (*body)["endTime"]; !ok {
		t.Errorf("backfill did not send endTime: %v", *body)
	}
}

func TestRunScheduleBackfillNeedsWindow(t *testing.T) {
	isolateConfig(t)
	cmd, _ := workflowCmdAt(t, "http://127.0.0.1:0")
	cmd.Flags().String("since", "", "")
	cmd.Flags().String("until", "", "")
	_ = cmd.Flags().Set("since", "1h") // only one bound
	err := runScheduleBackfill(cmd, []string{"nightly"})
	if err == nil || !strings.Contains(err.Error(), "since") {
		t.Errorf("want a missing-window error, got %v", err)
	}
}

// A schedule reports its owning application when several apps share one system
// database. The field is nullable, so the detail view shows it only when set.
func TestRunScheduleGetApplicationName(t *testing.T) {
	t.Run("set", func(t *testing.T) {
		isolateConfig(t)
		owned := `{"scheduleId":"sch-1","scheduleName":"nightly","status":"ACTIVE","cronExpression":"0 0 * * *","workflowName":"cleanup","automaticBackfill":false,"applicationName":"otherapp"}`
		srv, _ := appReadServer(t, "/v2/orgs/local/apps/myapp/schedules/nightly", owned)

		cmd, out := workflowCmdAt(t, srv.URL)
		if err := runScheduleGet(cmd, []string{"nightly"}); err != nil {
			t.Fatal(err)
		}
		if got := out.String(); !strings.Contains(got, "applicationName") || !strings.Contains(got, "otherapp") {
			t.Errorf("schedule get detail missing the owning application:\n%s", got)
		}
	})

	t.Run("null", func(t *testing.T) {
		isolateConfig(t)
		srv, _ := appReadServer(t, "/v2/orgs/local/apps/myapp/schedules/nightly", oneScheduleJSON)

		cmd, out := workflowCmdAt(t, srv.URL)
		if err := runScheduleGet(cmd, []string{"nightly"}); err != nil {
			t.Fatal(err)
		}
		if got := out.String(); strings.Contains(got, "applicationName") {
			t.Errorf("schedule get detail showed an empty applicationName row:\n%s", got)
		}
	})
}

func TestRunScheduleGetShowsQueueAndObject(t *testing.T) {
	isolateConfig(t)
	const body = `{"scheduleId":"s1","scheduleName":"tick","workflowName":"increment","cronExpression":"* * * * *","status":"ACTIVE","context":"{}","automaticBackfill":false,"queueName":"q","queuePartitionKey":"p","objectName":"Counter","objectId":"c-1"}`
	srv, _ := appReadServer(t, "/v2/orgs/local/apps/myapp/schedules/tick", body)

	cmd, out := workflowCmdAt(t, srv.URL)
	if err := runScheduleGet(cmd, []string{"tick"}); err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"queueName", "queuePartitionKey", "objectName", "Counter", "objectId", "c-1"} {
		if !strings.Contains(out.String(), want) {
			t.Errorf("schedule get detail missing %q:\n%s", want, out.String())
		}
	}
}
