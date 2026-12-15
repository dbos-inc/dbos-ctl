package cli

import (
	"bytes"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/spf13/cobra"
)

const archivePath = "/v2/orgs/local/apps/myapp/archive/workflows"

const oneArchivedWorkflowJSON = `{"workflowId":"wf-1","status":"SUCCESS","workflowName":"myWf","createdAt":"2026-07-30T10:00:00Z","updatedAt":"2026-07-30T10:00:05Z","completedAt":"2026-07-30T10:00:05.123Z","priority":0,"wasForkedFrom":false}`

func newArchiveListCmd(t *testing.T, url string) (*cobra.Command, *bytes.Buffer) {
	t.Helper()
	cmd, out := workflowCmdAt(t, url)
	f := cmd.Flags()
	f.Int64P("limit", "l", 100, "")
	f.Int64("offset", 0, "")
	for _, s := range []string{"id", "user", "status", "name", "app-version", "queue", "object-name", "object-id"} {
		f.StringSlice(s, nil, "")
	}
	for _, s := range []string{"since", "until", "completed-after", "completed-before"} {
		f.String(s, "", "")
	}
	return cmd, out
}

func TestRunWorkflowArchiveList(t *testing.T) {
	isolateConfig(t)
	srv, body := searchServer(t, archivePath+"/search", "["+oneArchivedWorkflowJSON+"]")

	cmd, out := newArchiveListCmd(t, srv.URL)
	_ = cmd.Flags().Set("object-name", "Counter")
	_ = cmd.Flags().Set("completed-after", "24h")
	if err := runWorkflowArchiveList(cmd, nil); err != nil {
		t.Fatal(err)
	}
	// Limit is required by the archive, so the default is always sent.
	if (*body)["limit"] != float64(100) {
		t.Errorf("limit = %v, want the default 100", (*body)["limit"])
	}
	if n, _ := (*body)["objectName"].([]any); len(n) != 1 || n[0] != "Counter" {
		t.Errorf("objectName not sent: %v", (*body)["objectName"])
	}
	if _, ok := (*body)["completedAfter"]; !ok {
		t.Errorf("--completed-after not sent: %v", *body)
	}
	// Milliseconds, so the printed time can be passed back as --completed-at.
	if got := out.String(); !strings.Contains(got, "2026-07-30T10:00:05.123Z") {
		t.Errorf("archive list should print completion times to the millisecond:\n%s", got)
	}
}

func archiveReadCmd(t *testing.T, url, completedAt string) (*cobra.Command, *bytes.Buffer) {
	t.Helper()
	cmd, out := workflowCmdAt(t, url)
	cmd.Flags().String("completed-at", "", "")
	_ = cmd.Flags().Set("completed-at", completedAt)
	return cmd, out
}

func TestRunWorkflowArchiveGet(t *testing.T) {
	isolateConfig(t)
	srv, query := appReadServer(t, archivePath+"/wf-1", oneArchivedWorkflowJSON)

	cmd, out := archiveReadCmd(t, srv.URL, "2026-07-30T10:00:05.123Z")
	if err := runWorkflowArchiveGet(cmd, []string{"wf-1"}); err != nil {
		t.Fatal(err)
	}
	if got := query.Get("completedAt"); !strings.HasPrefix(got, "2026-07-30T10:00:05.123") {
		t.Errorf("completedAt = %q, want the millisecond-exact time", got)
	}
	if !strings.Contains(out.String(), "myWf") {
		t.Errorf("archive get detail missing the workflow:\n%s", out.String())
	}
}

// Epoch milliseconds are how the archive keys a workflow, so they are accepted
// as well as RFC3339.
func TestRunWorkflowArchiveStepsEpochMillis(t *testing.T) {
	isolateConfig(t)
	srv, query := appReadServer(t, archivePath+"/wf-1/steps", `[{"stepId":0,"stepName":"step1"}]`)

	cmd, out := archiveReadCmd(t, srv.URL, "1785405605123")
	if err := runWorkflowArchiveSteps(cmd, []string{"wf-1"}); err != nil {
		t.Fatal(err)
	}
	if got := query.Get("completedAt"); !strings.HasPrefix(got, "2026-07-30T10:00:05.123") {
		t.Errorf("completedAt = %q, want epoch ms 1785405605123 as RFC3339", got)
	}
	if !strings.Contains(out.String(), "step1") {
		t.Errorf("archive steps missing the step:\n%s", out.String())
	}
}

func TestRunWorkflowArchiveImport(t *testing.T) {
	isolateConfig(t)
	var method, path string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		method, path = r.Method, r.URL.Path
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(oneArchivedWorkflowJSON))
	}))
	t.Cleanup(srv.Close)

	cmd, out := archiveReadCmd(t, srv.URL, "2026-07-30T10:00:05.123Z")
	if err := runWorkflowArchiveImport(cmd, []string{"wf-1"}); err != nil {
		t.Fatal(err)
	}
	if method != http.MethodPost || path != archivePath+"/wf-1/import" {
		t.Errorf("import = %s %s, want POST on the import path", method, path)
	}
	if !strings.Contains(out.String(), "wf-1") {
		t.Errorf("import should show the restored workflow:\n%s", out.String())
	}
}

func TestRunWorkflowArchiveBadCompletedAt(t *testing.T) {
	isolateConfig(t)
	cmd, _ := archiveReadCmd(t, "http://127.0.0.1:0", "yesterday")
	if err := runWorkflowArchiveGet(cmd, []string{"wf-1"}); err == nil || !strings.Contains(err.Error(), "--completed-at") {
		t.Errorf("want a bad --completed-at error, got %v", err)
	}
}
