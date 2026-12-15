package cli

import (
	"encoding/json"
	"fmt"
	"strings"

	"github.com/spf13/cobra"

	"github.com/dbos-inc/dbos-ctl/internal/api"
)

var workflowRewindCmd = &cobra.Command{
	Use:   "rewind <workflow-id>...",
	Short: "Rewind one or more finished workflows in place, keeping their IDs",
	Long: `Rewind one or more finished workflows in place: each keeps its ID, drops its
history from the chosen step on, and runs again from there.

Without a --from-* flag a workflow rewinds from the beginning, discarding its
whole history. --from-step names a step ID; the other three are worked out per
workflow, and need the bulk endpoint, so they are not supported on a sharded
system database.

Several workflows rewind all or nothing: if any is unfinished, missing, or
lacks the named step, none is rewound.`,
	Args: cobra.MinimumNArgs(1),
	RunE: runWorkflowRewind,
}

var workflowUpdateAttributesCmd = &cobra.Command{
	Use:   "update-attributes <workflow-id>...",
	Short: "Set and remove attribute keys on one or more workflows",
	Long: `Set and remove attribute keys on one or more workflows, of any status, leaving
their other keys as they were.

--set key=value takes the value as JSON, so --set retries=3 stores a number and
--set 'tags=["a","b"]' an array; a value that is not valid JSON is stored as a
string, so --set owner=alice works unquoted. Quote a string that would parse as
JSON: --set 'build="42"'. A nested value replaces the key's whole value.

Keys starting with "dbos." are reserved and cannot be set or removed. Several
workflows update all or nothing: if any is missing, none is updated.`,
	Args: cobra.MinimumNArgs(1),
	RunE: runWorkflowUpdateAttributes,
}

// rewindBulkOnlyFlags pick a starting step the single-workflow endpoint cannot
// express, so passing any of them sends even one workflow through bulk-rewind.
var rewindBulkOnlyFlags = []string{"from-step-name", "from-last-step", "from-last-failure"}

func init() {
	addRequestFlags(workflowRewindCmd, "profile", "url", "org", "app", "output")
	rf := workflowRewindCmd.Flags()
	rf.Int32("from-step", 0, "rewind from this step ID (0 is the beginning)")
	rf.String("from-step-name", "", "rewind each workflow from the last occurrence of this named step")
	rf.Bool("from-last-step", false, "rewind each workflow from its own last step")
	rf.Bool("from-last-failure", false, "rewind each workflow from its last failed step, or its last step if none failed")
	rf.String("queue", "", "queue the rewound workflows run on (default: each workflow's own)")
	rf.String("queue-partition-key", "", "partition the rewound workflows run under (default: each workflow's own)")
	rf.String("app-version", "", "application version the rewound workflows run under (default: each workflow's own)")
	workflowRewindCmd.MarkFlagsMutuallyExclusive(append([]string{"from-step"}, rewindBulkOnlyFlags...)...)

	addRequestFlags(workflowUpdateAttributesCmd, "profile", "url", "org", "app", "output")
	// StringArray, not StringSlice: a JSON value such as [1,2] has commas in it.
	workflowUpdateAttributesCmd.Flags().StringArray("set", nil, "set key=value, the value as JSON or else a string (repeatable)")
	workflowUpdateAttributesCmd.Flags().StringArray("remove", nil, "remove this key (repeatable)")

	workflowCmd.AddCommand(workflowRewindCmd, workflowUpdateAttributesCmd)
}

func runWorkflowRewind(cmd *cobra.Command, args []string) error {
	format, err := resolvedFormat(cmd)
	if err != nil {
		return err
	}
	ids, err := collectWorkflowIDs(cmd, args)
	if err != nil {
		return err
	}
	c, org, app, err := appScopedTarget(cmd)
	if err != nil {
		return err
	}
	var fromStep *int32
	if cmd.Flags().Changed("from-step") {
		v, _ := cmd.Flags().GetInt32("from-step")
		fromStep = &v
	}
	queue := optString(cmd, "queue")
	partition := optString(cmd, "queue-partition-key")
	version := optString(cmd, "app-version")

	bulk := len(ids) > 1
	for _, f := range rewindBulkOnlyFlags {
		bulk = bulk || cmd.Flags().Changed(f)
	}
	if !bulk {
		resp, err := c.RewindWorkflowWithResponse(cmd.Context(), org, app, ids[0], api.RewindWorkflowJSONRequestBody{
			StartStep: fromStep, QueueName: queue, QueuePartitionKey: partition, AppVersion: version,
		})
		if err != nil {
			return err
		}
		if err := checkStatus(resp.StatusCode(), resp.HTTPResponse, resp.ApplicationproblemJSONDefault, resp.Body); err != nil {
			return err
		}
		return reportMutation(cmd, format, "rewound", ids)
	}

	body := api.BulkRewindWorkflowsJSONRequestBody{
		WorkflowIds:     ids,
		FromStep:        fromStep,
		FromStepName:    optString(cmd, "from-step-name"),
		FromLastStep:    optBool(cmd, "from-last-step"),
		FromLastFailure: optBool(cmd, "from-last-failure"),
		QueueName:       queue, QueuePartitionKey: partition, AppVersion: version,
	}
	// Bulk insists on exactly one starting point, where a single rewind defaults
	// to the beginning. Send that default explicitly so the two agree.
	if body.FromStep == nil && body.FromStepName == nil && body.FromLastStep == nil && body.FromLastFailure == nil {
		zero := int32(0)
		body.FromStep = &zero
	}
	resp, err := c.BulkRewindWorkflowsWithResponse(cmd.Context(), org, app, body)
	if err != nil {
		return err
	}
	if err := checkStatus(resp.StatusCode(), resp.HTTPResponse, resp.ApplicationproblemJSONDefault, resp.Body); err != nil {
		return err
	}
	return reportMutation(cmd, format, "rewound", ids)
}

func runWorkflowUpdateAttributes(cmd *cobra.Command, args []string) error {
	format, err := resolvedFormat(cmd)
	if err != nil {
		return err
	}
	set, remove, err := attributeChanges(cmd)
	if err != nil {
		return err
	}
	ids, err := collectWorkflowIDs(cmd, args)
	if err != nil {
		return err
	}
	c, org, app, err := appScopedTarget(cmd)
	if err != nil {
		return err
	}
	if len(ids) == 1 {
		resp, err := c.UpdateWorkflowAttributesWithResponse(cmd.Context(), org, app, ids[0],
			api.UpdateWorkflowAttributesJSONRequestBody{Set: set, Remove: remove})
		if err != nil {
			return err
		}
		if err := checkStatus(resp.StatusCode(), resp.HTTPResponse, resp.ApplicationproblemJSONDefault, resp.Body); err != nil {
			return err
		}
	} else {
		resp, err := c.BulkUpdateWorkflowAttributesWithResponse(cmd.Context(), org, app,
			api.BulkUpdateWorkflowAttributesJSONRequestBody{WorkflowIds: ids, Set: set, Remove: remove})
		if err != nil {
			return err
		}
		if err := checkStatus(resp.StatusCode(), resp.HTTPResponse, resp.ApplicationproblemJSONDefault, resp.Body); err != nil {
			return err
		}
	}
	return reportMutation(cmd, format, "updated attributes of", ids)
}

// attributeChanges reads --set and --remove into the request's set map and
// remove list, nil where the flag was not passed so it is omitted.
func attributeChanges(cmd *cobra.Command) (*map[string]any, *[]string, error) {
	sets, _ := cmd.Flags().GetStringArray("set")
	removes, _ := cmd.Flags().GetStringArray("remove")
	if len(sets) == 0 && len(removes) == 0 {
		return nil, nil, fmt.Errorf("nothing to update: pass --set key=value or --remove key")
	}
	var set *map[string]any
	if len(sets) > 0 {
		m := make(map[string]any, len(sets))
		for _, kv := range sets {
			key, raw, ok := strings.Cut(kv, "=")
			if !ok || key == "" {
				return nil, nil, fmt.Errorf("invalid --set %q (want key=value)", kv)
			}
			if _, dup := m[key]; dup {
				return nil, nil, fmt.Errorf("--set names %q twice", key)
			}
			var v any
			if err := json.Unmarshal([]byte(raw), &v); err != nil {
				v = raw
			}
			m[key] = v
		}
		set = &m
	}
	var remove *[]string
	if len(removes) > 0 {
		for _, k := range removes {
			if set != nil {
				if _, both := (*set)[k]; both {
					return nil, nil, fmt.Errorf("%q is both set and removed", k)
				}
			}
		}
		remove = &removes
	}
	return set, remove, nil
}
