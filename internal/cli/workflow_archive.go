package cli

import (
	"fmt"
	"strconv"
	"time"

	"github.com/spf13/cobra"

	"github.com/dbos-inc/dbos-ctl/internal/api"
	"github.com/dbos-inc/dbos-ctl/internal/output"
)

var workflowArchiveCmd = &cobra.Command{
	Use:   "archive",
	Short: "Inspect and restore archived workflows",
	Long: `Inspect and restore workflows the application has moved to its workflow
archive. Conductor relays these reads to an executor that has the archive
configured (see the ARCHIVE column of 'app executors'); without one they fail
with 409.

An archived workflow is named by its ID and its completion time together, so
every command but list takes --completed-at, exactly as list reports it.`,
}

var workflowArchiveListCmd = &cobra.Command{
	Use:   "list",
	Short: "List archived workflows, newest completion first",
	Long: `List archived workflows, newest completion first, a page at a time: --limit
(default 100) and --offset page through them. A listing that times out reads
fewer archive files with --completed-after/--completed-before.`,
	Args: cobra.NoArgs,
	RunE: runWorkflowArchiveList,
}

var workflowArchiveGetCmd = &cobra.Command{
	Use:   "get <workflow-id>",
	Short: "Show an archived workflow's details",
	Args:  cobra.ExactArgs(1),
	RunE:  runWorkflowArchiveGet,
}

var workflowArchiveStepsCmd = &cobra.Command{
	Use:   "steps <workflow-id>",
	Short: "List an archived workflow's steps",
	Args:  cobra.ExactArgs(1),
	RunE:  runWorkflowArchiveSteps,
}

var workflowArchiveEventsCmd = &cobra.Command{
	Use:   "events <workflow-id>",
	Short: "List an archived workflow's events",
	Args:  cobra.ExactArgs(1),
	RunE:  runWorkflowArchiveEvents,
}

var workflowArchiveImportCmd = &cobra.Command{
	Use:   "import <workflow-id>",
	Short: "Copy an archived workflow back into the system database",
	Long: `Copy an archived workflow back into the system database, where the other
workflow commands can reach it again. Fails if the system database already has
a workflow with its ID.`,
	Args: cobra.ExactArgs(1),
	RunE: runWorkflowArchiveImport,
}

// archiveTimeLayout is RFC3339 to the millisecond. An archived workflow is
// keyed by its completion time in epoch milliseconds, so a table that rounded
// to the second would print a --completed-at that finds nothing.
const archiveTimeLayout = "2006-01-02T15:04:05.000Z07:00"

func init() {
	addRequestFlags(workflowArchiveListCmd, "profile", "url", "org", "app", "output")
	lf := workflowArchiveListCmd.Flags()
	lf.Int64P("limit", "l", 100, "maximum results")
	lf.Int64("offset", 0, "results to skip")
	lf.StringSlice("id", nil, "filter by workflow ID (repeatable)")
	lf.StringSliceP("user", "u", nil, "filter by user (repeatable)")
	lf.StringSliceP("status", "s", nil, "filter by status (repeatable)")
	lf.StringSliceP("name", "n", nil, "filter by workflow name (repeatable)")
	lf.StringSlice("app-version", nil, "filter by application version (repeatable)")
	lf.StringSlice("queue", nil, "filter by queue name (repeatable)")
	lf.StringSlice("object-name", nil, "filter by durable object type (repeatable)")
	lf.StringSlice("object-id", nil, "filter by durable object ID (repeatable)")
	lf.String("since", "", "created at or after (RFC3339 or a duration like 1h)")
	lf.String("until", "", "created at or before (RFC3339 or a duration like 1h)")
	lf.String("completed-after", "", "completed at or after (RFC3339 or a duration like 24h)")
	lf.String("completed-before", "", "completed at or before (RFC3339 or a duration like 24h)")

	for _, c := range []*cobra.Command{workflowArchiveGetCmd, workflowArchiveStepsCmd, workflowArchiveEventsCmd, workflowArchiveImportCmd} {
		addRequestFlags(c, "profile", "url", "org", "app", "output")
		c.Flags().String("completed-at", "", "the workflow's completion time, as archive list reports it (RFC3339 or epoch milliseconds)")
		_ = c.MarkFlagRequired("completed-at")
	}

	workflowArchiveCmd.AddCommand(workflowArchiveListCmd, workflowArchiveGetCmd,
		workflowArchiveStepsCmd, workflowArchiveEventsCmd, workflowArchiveImportCmd)
	workflowCmd.AddCommand(workflowArchiveCmd)
}

func runWorkflowArchiveList(cmd *cobra.Command, _ []string) error {
	format, err := resolvedFormat(cmd)
	if err != nil {
		return err
	}
	body, err := archiveSearchBody(cmd)
	if err != nil {
		return err
	}
	c, org, app, err := appScopedTarget(cmd)
	if err != nil {
		return err
	}
	resp, err := c.SearchArchivedWorkflowsWithResponse(cmd.Context(), org, app, body)
	if err != nil {
		return err
	}
	if resp.JSON200 == nil {
		return apiError(resp.StatusCode(), resp.HTTPResponse.Header, resp.ApplicationproblemJSONDefault, resp.Body)
	}
	if format == output.FormatIDs {
		return output.WriteIDs(cmd.OutOrStdout(), workflowIDs(*resp.JSON200))
	}
	return output.List(cmd.OutOrStdout(), format, *resp.JSON200, archiveListColumns())
}

// archiveSearchBody builds the archive search from the filter flags. Unlike
// the live search, limit is required, so it is always sent.
func archiveSearchBody(cmd *cobra.Command) (api.SearchArchivedWorkflowsJSONRequestBody, error) {
	var b api.SearchArchivedWorkflowsJSONRequestBody
	b.Limit, _ = cmd.Flags().GetInt64("limit")
	if b.Limit < 1 {
		return b, fmt.Errorf("--limit must be at least 1")
	}
	if cmd.Flags().Changed("offset") {
		v, _ := cmd.Flags().GetInt64("offset")
		b.Offset = &v
	}
	searchSlice(cmd, "id", &b.WorkflowIds)
	searchSlice(cmd, "user", &b.User)
	searchSlice(cmd, "status", &b.Status)
	searchSlice(cmd, "name", &b.WorkflowName)
	searchSlice(cmd, "app-version", &b.AppVersion)
	searchSlice(cmd, "queue", &b.QueueName)
	searchSlice(cmd, "object-name", &b.ObjectName)
	searchSlice(cmd, "object-id", &b.ObjectId)
	for flag, dst := range map[string]**time.Time{
		"since":            &b.StartTime,
		"until":            &b.EndTime,
		"completed-after":  &b.CompletedAfter,
		"completed-before": &b.CompletedBefore,
	} {
		if !cmd.Flags().Changed(flag) {
			continue
		}
		t, err := parseSearchTime(cmd, flag)
		if err != nil {
			return b, err
		}
		*dst = &t
	}
	return b, nil
}

func archiveListColumns() []output.Column[api.Workflow] {
	return []output.Column[api.Workflow]{
		{Header: "WORKFLOW-ID", Value: func(w api.Workflow) string { return w.WorkflowId }},
		{Header: "NAME", Value: func(w api.Workflow) string { return deref(w.WorkflowName) }},
		{Header: "STATUS", Value: func(w api.Workflow) string { return w.Status }},
		{Header: "COMPLETED", Value: func(w api.Workflow) string { return fmtArchiveTime(w.CompletedAt) }},
	}
}

func fmtArchiveTime(t *time.Time) string {
	if t == nil || t.IsZero() {
		return ""
	}
	return t.UTC().Format(archiveTimeLayout)
}

// archiveCompletedAt reads --completed-at as RFC3339 or as epoch milliseconds,
// the two forms an archived workflow's completion time is seen in.
func archiveCompletedAt(cmd *cobra.Command) (time.Time, error) {
	s, _ := cmd.Flags().GetString("completed-at")
	if t, err := time.Parse(time.RFC3339Nano, s); err == nil {
		return t, nil
	}
	if ms, err := strconv.ParseInt(s, 10, 64); err == nil {
		return time.UnixMilli(ms).UTC(), nil
	}
	return time.Time{}, fmt.Errorf("invalid --completed-at %q (want an RFC3339 timestamp or epoch milliseconds)", s)
}

func runWorkflowArchiveGet(cmd *cobra.Command, args []string) error {
	return archivedWorkflowDetail(cmd, args[0], false)
}

func runWorkflowArchiveImport(cmd *cobra.Command, args []string) error {
	return archivedWorkflowDetail(cmd, args[0], true)
}

// archivedWorkflowDetail gets an archived workflow, or imports it, and shows
// the workflow either way: both answer with it.
func archivedWorkflowDetail(cmd *cobra.Command, id string, importIt bool) error {
	format, err := resolvedFormat(cmd)
	if err != nil {
		return err
	}
	completedAt, err := archiveCompletedAt(cmd)
	if err != nil {
		return err
	}
	c, org, app, err := appScopedTarget(cmd)
	if err != nil {
		return err
	}
	if importIt {
		resp, err := c.ImportArchivedWorkflowWithResponse(cmd.Context(), org, app, id,
			&api.ImportArchivedWorkflowParams{CompletedAt: completedAt})
		if err != nil {
			return err
		}
		if resp.JSON200 == nil {
			return apiError(resp.StatusCode(), resp.HTTPResponse.Header, resp.ApplicationproblemJSONDefault, resp.Body)
		}
		return output.Detail(cmd.OutOrStdout(), format, *resp.JSON200, workflowDetailFields())
	}
	resp, err := c.GetArchivedWorkflowWithResponse(cmd.Context(), org, app, id,
		&api.GetArchivedWorkflowParams{CompletedAt: completedAt})
	if err != nil {
		return err
	}
	if resp.JSON200 == nil {
		return apiError(resp.StatusCode(), resp.HTTPResponse.Header, resp.ApplicationproblemJSONDefault, resp.Body)
	}
	return output.Detail(cmd.OutOrStdout(), format, *resp.JSON200, workflowDetailFields())
}

func runWorkflowArchiveSteps(cmd *cobra.Command, args []string) error {
	format, err := resolvedFormat(cmd)
	if err != nil {
		return err
	}
	completedAt, err := archiveCompletedAt(cmd)
	if err != nil {
		return err
	}
	c, org, app, err := appScopedTarget(cmd)
	if err != nil {
		return err
	}
	resp, err := c.ListArchivedWorkflowStepsWithResponse(cmd.Context(), org, app, args[0],
		&api.ListArchivedWorkflowStepsParams{CompletedAt: completedAt})
	if err != nil {
		return err
	}
	if resp.JSON200 == nil {
		return apiError(resp.StatusCode(), resp.HTTPResponse.Header, resp.ApplicationproblemJSONDefault, resp.Body)
	}
	return output.List(cmd.OutOrStdout(), format, *resp.JSON200, stepColumns())
}

func runWorkflowArchiveEvents(cmd *cobra.Command, args []string) error {
	format, err := resolvedFormat(cmd)
	if err != nil {
		return err
	}
	completedAt, err := archiveCompletedAt(cmd)
	if err != nil {
		return err
	}
	c, org, app, err := appScopedTarget(cmd)
	if err != nil {
		return err
	}
	resp, err := c.ListArchivedWorkflowEventsWithResponse(cmd.Context(), org, app, args[0],
		&api.ListArchivedWorkflowEventsParams{CompletedAt: completedAt})
	if err != nil {
		return err
	}
	if resp.JSON200 == nil {
		return apiError(resp.StatusCode(), resp.HTTPResponse.Header, resp.ApplicationproblemJSONDefault, resp.Body)
	}
	return output.List(cmd.OutOrStdout(), format, *resp.JSON200, eventColumns())
}
