package cli

import (
	"bytes"
	"net/http"
	"strings"
	"testing"

	"github.com/spf13/cobra"
)

func newWorkflowRewindCmd(t *testing.T, url string) (*cobra.Command, *bytes.Buffer) {
	t.Helper()
	cmd, out := workflowCmdAt(t, url)
	f := cmd.Flags()
	f.Int32("from-step", 0, "")
	f.String("from-step-name", "", "")
	f.Bool("from-last-step", false, "")
	f.Bool("from-last-failure", false, "")
	f.String("queue", "", "")
	f.String("queue-partition-key", "", "")
	f.String("app-version", "", "")
	return cmd, out
}

func TestRunWorkflowRewindSingle(t *testing.T) {
	isolateConfig(t)
	srv, rec := mutationServer(t)

	cmd, out := newWorkflowRewindCmd(t, srv.URL)
	_ = cmd.Flags().Set("from-step", "3")
	_ = cmd.Flags().Set("queue-partition-key", "tenant-1")
	if err := runWorkflowRewind(cmd, []string{"wf-1"}); err != nil {
		t.Fatal(err)
	}
	if rec.method != http.MethodPost || rec.path != "/v2/orgs/local/apps/myapp/workflows/wf-1/rewind" {
		t.Errorf("single rewind = %s %s, want POST on the per-workflow path", rec.method, rec.path)
	}
	if rec.body["startStep"] != float64(3) || rec.body["queuePartitionKey"] != "tenant-1" {
		t.Errorf("single rewind body = %v", rec.body)
	}
	if !strings.Contains(out.String(), "rewound 1 workflow(s)") {
		t.Errorf("unexpected output %q", out.String())
	}
}

// A single rewind with no --from-* flag sends no startStep: the server
// defaults to the beginning.
func TestRunWorkflowRewindSingleDefault(t *testing.T) {
	isolateConfig(t)
	srv, rec := mutationServer(t)

	cmd, _ := newWorkflowRewindCmd(t, srv.URL)
	if err := runWorkflowRewind(cmd, []string{"wf-1"}); err != nil {
		t.Fatal(err)
	}
	if _, ok := rec.body["startStep"]; ok {
		t.Errorf("unset --from-step sent startStep: %v", rec.body)
	}
}

// Bulk insists on exactly one starting point, so several workflows with no
// --from-* flag get the beginning explicitly, as a single rewind would.
func TestRunWorkflowRewindBulkDefaultsToTheBeginning(t *testing.T) {
	isolateConfig(t)
	srv, rec := mutationServer(t)

	cmd, _ := newWorkflowRewindCmd(t, srv.URL)
	if err := runWorkflowRewind(cmd, []string{"wf-1", "wf-2"}); err != nil {
		t.Fatal(err)
	}
	if rec.path != "/v2/orgs/local/apps/myapp/workflows/bulk-rewind" {
		t.Errorf("multi rewind hit %q, want bulk-rewind", rec.path)
	}
	if rec.body["fromStep"] != float64(0) {
		t.Errorf("bulk rewind without a starting point sent fromStep %v, want 0", rec.body["fromStep"])
	}
	if ids, _ := rec.body["workflowIds"].([]any); len(ids) != 2 {
		t.Errorf("bulk rewind workflowIds = %v", rec.body["workflowIds"])
	}
}

// --from-last-failure has no single-workflow form, so even one ID goes bulk.
func TestRunWorkflowRewindBulkOnlyFlagGoesBulk(t *testing.T) {
	isolateConfig(t)
	srv, rec := mutationServer(t)

	cmd, _ := newWorkflowRewindCmd(t, srv.URL)
	_ = cmd.Flags().Set("from-last-failure", "true")
	if err := runWorkflowRewind(cmd, []string{"wf-1"}); err != nil {
		t.Fatal(err)
	}
	if rec.path != "/v2/orgs/local/apps/myapp/workflows/bulk-rewind" {
		t.Errorf("--from-last-failure hit %q, want bulk-rewind", rec.path)
	}
	if rec.body["fromLastFailure"] != true {
		t.Errorf("fromLastFailure not sent: %v", rec.body)
	}
	if _, ok := rec.body["fromStep"]; ok {
		t.Errorf("fromStep sent alongside fromLastFailure: %v", rec.body)
	}
}

func newWorkflowAttrsCmd(t *testing.T, url string) (*cobra.Command, *bytes.Buffer) {
	t.Helper()
	cmd, out := workflowCmdAt(t, url)
	cmd.Flags().StringArray("set", nil, "")
	cmd.Flags().StringArray("remove", nil, "")
	return cmd, out
}

func TestRunWorkflowUpdateAttributesSingle(t *testing.T) {
	isolateConfig(t)
	srv, rec := mutationServer(t)

	cmd, _ := newWorkflowAttrsCmd(t, srv.URL)
	for _, kv := range []string{"retries=3", "owner=alice", `tags=["a","b"]`, `build="42"`} {
		_ = cmd.Flags().Set("set", kv)
	}
	_ = cmd.Flags().Set("remove", "stale")
	if err := runWorkflowUpdateAttributes(cmd, []string{"wf-1"}); err != nil {
		t.Fatal(err)
	}
	if rec.method != http.MethodPatch || rec.path != "/v2/orgs/local/apps/myapp/workflows/wf-1/attributes" {
		t.Errorf("single update = %s %s, want PATCH on the attributes path", rec.method, rec.path)
	}
	set, _ := rec.body["set"].(map[string]any)
	if set["retries"] != float64(3) || set["owner"] != "alice" || set["build"] != "42" {
		t.Errorf("set = %v: want JSON values parsed and bare words kept as strings", set)
	}
	if tags, _ := set["tags"].([]any); len(tags) != 2 {
		t.Errorf("a JSON array with commas was split: tags = %v", set["tags"])
	}
	if rm, _ := rec.body["remove"].([]any); len(rm) != 1 || rm[0] != "stale" {
		t.Errorf("remove = %v", rec.body["remove"])
	}
}

func TestRunWorkflowUpdateAttributesBulk(t *testing.T) {
	isolateConfig(t)
	srv, rec := mutationServer(t)

	cmd, _ := newWorkflowAttrsCmd(t, srv.URL)
	_ = cmd.Flags().Set("remove", "stale")
	if err := runWorkflowUpdateAttributes(cmd, []string{"wf-1", "wf-2"}); err != nil {
		t.Fatal(err)
	}
	if rec.path != "/v2/orgs/local/apps/myapp/workflows/bulk-update-attributes" {
		t.Errorf("multi update hit %q, want bulk-update-attributes", rec.path)
	}
	if _, ok := rec.body["set"]; ok {
		t.Errorf("no --set, but set was sent: %v", rec.body)
	}
}

func TestRunWorkflowUpdateAttributesRefusesBadInput(t *testing.T) {
	isolateConfig(t)
	for name, tc := range map[string]struct{ set, remove []string }{
		"nothing":         {},
		"no equals":       {set: []string{"retries"}},
		"empty key":       {set: []string{"=3"}},
		"key twice":       {set: []string{"a=1", "a=2"}},
		"set and removed": {set: []string{"a=1"}, remove: []string{"a"}},
	} {
		t.Run(name, func(t *testing.T) {
			cmd, _ := newWorkflowAttrsCmd(t, "http://127.0.0.1:0")
			for _, s := range tc.set {
				_ = cmd.Flags().Set("set", s)
			}
			for _, r := range tc.remove {
				_ = cmd.Flags().Set("remove", r)
			}
			if err := runWorkflowUpdateAttributes(cmd, []string{"wf-1"}); err == nil {
				t.Error("accepted; want a usage error before any request")
			}
		})
	}
}
