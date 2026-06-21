// sync_tracker applies canonical labels and assignees to BRT project issues.
// Usage: BEART_TOKEN=bt_... go run ./scripts/sync_tracker/
package main

import (
	"context"
	"fmt"
	"os"
	"time"

	"github.com/toman92/beart/internal/client"
	"github.com/toman92/beart/internal/proto"
)

var labels = map[string]string{
	"bug":      "019ee7f0-3e64-7288-bad7-c504219778d8",
	"ci":       "019ee7f0-3e63-779c-bd34-5b71bed91b95",
	"cli":      "019ee7f0-3e63-7390-9f17-745dc4c51695",
	"core":     "019ee7f0-3e62-7549-a08b-ad0121a3a3d8",
	"daemon":   "019ee7f0-3e63-75b1-a870-f673a9f552df",
	"docs":     "019ee7f0-3e62-7c35-a78c-5dd755d9177b",
	"feature":  "019ee80b-e426-76bf-bb60-8818eac64f5b",
	"frontend": "019ee80b-e427-73fc-8202-b3ba1e7a8257",
	"ipc":      "019ee7f0-3e63-7b33-832d-1f90c0348f9b",
	"mcp":      "019ee7f0-3e63-7c92-9621-9301bda845ac",
	"ops":      "019ee7f0-3e64-7f55-b74a-6956e1ce5012",
	"security": "019ee80b-e427-79cf-90da-c938573a6763",
	"tui":      "019ee7f0-3e63-7396-a6a8-95e0eb739b4a",
}

const (
	actorTomanator = "019ee780-23b1-7a2c-85f7-2646221c2836"
	actorCursor    = "019ee9f4-525a-79ab-88e3-f9d2d206faa8"
	actorKilocode  = "019ee9f4-e978-71eb-a179-cabc4cb50aeb"
)

var issueLabels = map[string][]string{
	"BRT-1":  {"ops"},
	"BRT-2":  {"ops"},
	"BRT-3":  {"cli", "bug"},
	"BRT-4":  {"cli", "bug"},
	"BRT-5":  {"core", "bug"},
	"BRT-6":  {"tui", "bug"},
	"BRT-7":  {"docs", "bug"},
	"BRT-11": {"ipc"},
	"BRT-12": {"ipc", "cli"},
	"BRT-13": {"daemon"},
	"BRT-14": {"mcp"},
	"BRT-15": {"tui"},
	"BRT-16": {"cli"},
	"BRT-17": {"ci"},
	"BRT-18": {"ci", "core"},
	"BRT-19": {"ops"},
	"BRT-20": {"docs"},
	"BRT-21": {"daemon", "ops"},
	"BRT-22": {"tui", "bug"},
	"BRT-23": {"cli", "core", "bug"},
	"BRT-24": {"mcp"},
	"BRT-25": {"mcp", "bug"},
	"BRT-26": {"daemon", "ops"},
	"BRT-27": {"core"},
	"BRT-28": {"core", "security"},
	"BRT-29": {"mcp", "daemon"},
	"BRT-30": {"core", "ipc"},
	"BRT-31": {"core"},
	"BRT-32": {"frontend", "feature"},
	"BRT-33": {"mcp", "feature"},
	"BRT-34": {"mcp"},
	"BRT-35": {"ops"},
	"BRT-36": {"ops"},
	"BRT-37": {"ops", "daemon"},
	"BRT-39": {"mcp", "bug", "ipc"},
	"BRT-40": {"mcp", "daemon"},
	"BRT-41": {"ipc", "core", "mcp", "bug"},
	"BRT-42": {"cli", "mcp", "ops"},
	"BRT-43": {"mcp"},
	"BRT-44": {"mcp", "ops", "bug"},
	"BRT-45": {"mcp"},
	"BRT-46": {"docs", "mcp"},
	"BRT-47": {"bug", "core", "mcp"},
	"BRT-48": {"mcp", "cli"},
	"BRT-49": {"tui", "feature"},
	"BRT-50": {"tui", "bug", "feature"},
	"BRT-51": {"tui", "feature", "bug"},
	"BRT-52": {"tui", "feature"},
	"BRT-53": {"tui", "feature", "docs"},
	"BRT-54": {"tui", "bug"},
	"BRT-55": {"tui", "bug"},
	"BRT-56": {"tui", "bug"},
	"BRT-57": {"tui", "bug"},
	"BRT-58": {"tui", "bug"},
	"BRT-59": {"tui", "bug"},
	"BRT-60": {"tui", "feature", "docs"},
}

var issueAssignees = map[string]string{
	"BRT-27": actorTomanator,
	"BRT-28": actorTomanator,
	"BRT-29": actorCursor,
	"BRT-30": actorTomanator,
	"BRT-31": actorTomanator,
	"BRT-32": actorKilocode,
	"BRT-33": actorCursor,
	"BRT-35": actorTomanator,
	"BRT-36": actorTomanator,
	"BRT-37": actorCursor,
	"BRT-49": actorCursor,
	"BRT-50": actorCursor,
	"BRT-51": actorCursor,
	"BRT-52": actorCursor,
	"BRT-53": actorCursor,
	"BRT-54": actorCursor,
	"BRT-55": actorCursor,
	"BRT-56": actorCursor,
	"BRT-57": actorCursor,
	"BRT-58": actorCursor,
	"BRT-59": actorCursor,
	"BRT-60": actorCursor,
}

func main() {
	socket := os.Getenv("BEART_SOCKET_PATH")
	if socket == "" {
		runtime := os.Getenv("XDG_RUNTIME_DIR")
		if runtime == "" {
			runtime = "/run/user/1000"
		}
		socket = runtime + "/local-tracker/core.sock"
	}
	token := os.Getenv("BEART_TOKEN")
	if token == "" {
		fmt.Fprintln(os.Stderr, "BEART_TOKEN required")
		os.Exit(1)
	}

	c, err := client.NewClient(socket, token)
	if err != nil {
		fmt.Fprintf(os.Stderr, "connect: %v\n", err)
		os.Exit(1)
	}
	defer c.Close()

	ctx, cancel := context.WithTimeout(context.Background(), 120*time.Second)
	defer cancel()

	var list proto.PageResponse[proto.Issue]
	if err := c.Call(ctx, proto.MethodIssueList, proto.IssueListParams{
		PageRequest: proto.PageRequest{Limit: 200},
	}, &list); err != nil {
		fmt.Fprintf(os.Stderr, "list: %v\n", err)
		os.Exit(1)
	}

	keyToID := make(map[string]string)
	for _, iss := range list.Items {
		keyToID[iss.IssueKey] = iss.ID
	}

	ok, fail := 0, 0
	for key, names := range issueLabels {
		id, found := keyToID[key]
		if !found {
			fmt.Printf("skip %s: not found\n", key)
			continue
		}
		var ids []string
		for _, n := range names {
			lid, ok := labels[n]
			if !ok {
				fmt.Printf("warn %s: unknown label %q\n", key, n)
				continue
			}
			ids = append(ids, lid)
		}
		if len(ids) == 0 {
			continue
		}
		if err := c.Call(ctx, proto.MethodLabelAssign, proto.LabelAssignParams{
			IssueID:  id,
			LabelIDs: ids,
		}, nil); err != nil {
			fmt.Printf("FAIL labels %s: %v\n", key, err)
			fail++
			continue
		}
		fmt.Printf("labels %s: %v\n", key, names)
		ok++
	}

	for key, assignee := range issueAssignees {
		id, found := keyToID[key]
		if !found {
			continue
		}
		aid := assignee
		if err := c.Call(ctx, proto.MethodIssueSetAssignee, proto.IssueSetAssigneeParams{
			IssueID: id,
			ActorID: &aid,
		}, nil); err != nil {
			fmt.Printf("FAIL assignee %s: %v\n", key, err)
			fail++
			continue
		}
		fmt.Printf("assignee %s -> %s\n", key, assigneeName(assignee))
		ok++
	}

	fmt.Printf("\ndone: %d ok, %d fail\n", ok, fail)
	if fail > 0 {
		os.Exit(1)
	}
}

func assigneeName(id string) string {
	switch id {
	case actorTomanator:
		return "tomanator"
	case actorCursor:
		return "cursor"
	case actorKilocode:
		return "kilocode"
	default:
		return id
	}
}
