package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"os"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/toman92/beart/internal/client"
	"github.com/toman92/beart/internal/proto"
)

type commentListOpts struct {
	IssueID string
	Limit   int
	Cursor  string
}

type commentAddOpts struct {
	IssueID  string
	Body     string
	BodyFile string
	HasBody  bool
}

type commentItemJSON struct {
	ID        string `json:"id"`
	Author    string `json:"author"`
	Body      string `json:"body"`
	CreatedAt string `json:"created_at"`
}

type commentListPageJSON struct {
	Items      []commentItemJSON `json:"items"`
	NextCursor *string           `json:"next_cursor"`
}

func parseCommentListArgs(args []string) (commentListOpts, error) {
	fs := flag.NewFlagSet("comment list", flag.ContinueOnError)
	fs.SetOutput(new(strings.Builder))
	limit := fs.Int("limit", 50, "max results (1-200)")
	cursor := fs.String("cursor", "", "pagination cursor from the previous page's next_cursor")
	issueID, flagArgs := splitLeadingIssue(args)
	if err := fs.Parse(flagArgs); err != nil {
		return commentListOpts{}, err
	}
	if issueID == "" {
		if fs.NArg() == 0 {
			return commentListOpts{}, fmt.Errorf("usage: beart comment list ISSUE [--limit N] [--cursor C]")
		}
		issueID = fs.Arg(0)
		if fs.NArg() > 1 {
			return commentListOpts{}, fmt.Errorf("unexpected argument %q", fs.Arg(1))
		}
	} else if fs.NArg() != 0 {
		return commentListOpts{}, fmt.Errorf("unexpected argument %q", fs.Arg(0))
	}
	if issueID == "" {
		return commentListOpts{}, fmt.Errorf("usage: beart comment list ISSUE [--limit N] [--cursor C]")
	}
	return commentListOpts{IssueID: issueID, Limit: *limit, Cursor: *cursor}, nil
}

func parseCommentAddArgs(args []string) (commentAddOpts, error) {
	fs := flag.NewFlagSet("comment add", flag.ContinueOnError)
	fs.SetOutput(new(strings.Builder))
	body := fs.String("body", "", "comment body in markdown")
	bodyFile := fs.String("body-file", "", "read comment body from file")
	issueID, flagArgs := splitLeadingIssue(args)
	if err := fs.Parse(flagArgs); err != nil {
		return commentAddOpts{}, err
	}
	if issueID == "" {
		if fs.NArg() == 0 {
			return commentAddOpts{}, fmt.Errorf("usage: beart comment add ISSUE --body TEXT|--body-file F")
		}
		issueID = fs.Arg(0)
		if fs.NArg() > 1 {
			return commentAddOpts{}, fmt.Errorf("unexpected argument %q", fs.Arg(1))
		}
	} else if fs.NArg() != 0 {
		return commentAddOpts{}, fmt.Errorf("unexpected argument %q", fs.Arg(0))
	}
	bodySet := false
	fileSet := false
	fs.Visit(func(f *flag.Flag) {
		switch f.Name {
		case "body":
			bodySet = true
		case "body-file":
			fileSet = true
		}
	})
	if bodySet && fileSet {
		return commentAddOpts{}, fmt.Errorf("--body and --body-file cannot be combined")
	}
	if !bodySet && !fileSet {
		return commentAddOpts{}, fmt.Errorf("usage: beart comment add ISSUE --body TEXT|--body-file F")
	}
	return commentAddOpts{
		IssueID:  issueID,
		Body:     *body,
		BodyFile: *bodyFile,
		HasBody:  bodySet,
	}, nil
}

// splitLeadingIssue lets `comment list ISSUE --limit 1` work with flag.FlagSet,
// which otherwise stops parsing at the first positional argument.
func splitLeadingIssue(args []string) (issueID string, flagArgs []string) {
	if len(args) == 0 || strings.HasPrefix(args[0], "-") {
		return "", args
	}
	return args[0], args[1:]
}

func commentBody(opts commentAddOpts) (string, error) {
	if opts.HasBody {
		if opts.Body == "" {
			return "", fmt.Errorf("--body is empty")
		}
		if !utf8.ValidString(opts.Body) {
			return "", fmt.Errorf("comment body is not valid UTF-8")
		}
		return opts.Body, nil
	}
	data, err := os.ReadFile(opts.BodyFile)
	if err != nil {
		return "", fmt.Errorf("read --body-file: %w", err)
	}
	text := string(data)
	if !utf8.ValidString(text) {
		return "", fmt.Errorf("comment body is not valid UTF-8")
	}
	if text == "" {
		return "", fmt.Errorf("--body-file is empty")
	}
	return text, nil
}

func commentAuthor(c proto.IssueComment) string {
	if c.AuthorName != "" {
		return c.AuthorName
	}
	return c.AuthorID
}

func commentItem(c proto.IssueComment) commentItemJSON {
	return commentItemJSON{
		ID:        c.ID,
		Author:    commentAuthor(c),
		Body:      c.Body,
		CreatedAt: c.CreatedAt,
	}
}

func commentListJSON(result proto.PageResponse[proto.IssueComment]) commentListPageJSON {
	items := make([]commentItemJSON, 0, len(result.Items))
	for _, c := range result.Items {
		items = append(items, commentItem(c))
	}
	out := commentListPageJSON{Items: items}
	if result.NextCursor != "" {
		cur := result.NextCursor
		out.NextCursor = &cur
	}
	return out
}

func handleComment(args []string, jsonOut bool) {
	if len(args) == 0 {
		fmt.Fprintln(os.Stderr, "usage: beart comment list|add")
		os.Exit(2)
	}
	switch args[0] {
	case "list":
		handleCommentList(args[1:], jsonOut)
	case "add":
		handleCommentAdd(args[1:], jsonOut)
	default:
		fmt.Fprintf(os.Stderr, "unknown comment subcommand: %s\n", args[0])
		os.Exit(2)
	}
}

func handleCommentList(args []string, jsonOut bool) {
	opts, err := parseCommentListArgs(args)
	if err != nil {
		fmt.Fprintf(os.Stderr, "error: %v\n", err)
		os.Exit(2)
	}

	c, err := connectDaemon()
	if err != nil {
		fmt.Fprintf(os.Stderr, "error: %v\n", err)
		os.Exit(1)
	}
	defer c.Close()

	var result proto.PageResponse[proto.IssueComment]
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	if err := c.Call(ctx, proto.MethodCommentList, proto.CommentListParams{
		IssueID: opts.IssueID,
		PageRequest: proto.PageRequest{
			Limit:  opts.Limit,
			Cursor: opts.Cursor,
		},
	}, &result); err != nil {
		fmt.Fprintf(os.Stderr, "error: %s\n", formatCLIError(err))
		os.Exit(1)
	}

	if jsonOut {
		printJSON(commentListJSON(result))
		return
	}
	printTable(
		[]string{"ID", "Author", "Created", "Body"},
		collect(result.Items, func(item proto.IssueComment) []string {
			return []string{item.ID, commentAuthor(item), item.CreatedAt, item.Body}
		}),
	)
}

func handleCommentAdd(args []string, jsonOut bool) {
	opts, err := parseCommentAddArgs(args)
	if err != nil {
		fmt.Fprintf(os.Stderr, "error: %v\n", err)
		os.Exit(2)
	}
	body, err := commentBody(opts)
	if err != nil {
		fmt.Fprintf(os.Stderr, "error: %v\n", err)
		os.Exit(2)
	}

	c, err := connectDaemon()
	if err != nil {
		fmt.Fprintf(os.Stderr, "error: %v\n", err)
		os.Exit(1)
	}
	defer c.Close()

	var result proto.IssueComment
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	if err := c.Call(ctx, proto.MethodCommentAdd, proto.CommentAddParams{
		IssueID:  opts.IssueID,
		AuthorID: c.Actor().ID,
		Body:     body,
	}, &result); err != nil {
		fmt.Fprintf(os.Stderr, "error: %s\n", formatCLIError(err))
		os.Exit(1)
	}

	if jsonOut {
		printJSON(commentItem(result))
		return
	}
	fmt.Printf("Added comment %s\n", result.ID)
}

func formatCLIError(err error) string {
	var clientErr *client.ClientError
	if !errors.As(err, &clientErr) {
		return err.Error()
	}
	m, _ := clientErr.Data.(map[string]any)
	switch clientErr.Code {
	case proto.CodeNotFound:
		entity, _ := m["entity"].(string)
		id, _ := m["id"].(string)
		if entity != "" && id != "" {
			return fmt.Sprintf("%s %s not found", entity, id)
		}
	case proto.CodeValidation:
		field, _ := m["field"].(string)
		reason, _ := m["reason"].(string)
		if reason != "" {
			if field != "" {
				return fmt.Sprintf("validation error (%s): %s", field, reason)
			}
			return reason
		}
	case proto.CodeConflict:
		if clientErr.Message != "" && clientErr.Message != "version conflict" {
			return clientErr.Message
		}
	case proto.CodeCycleDetected:
		return "cycle detected"
	}
	if clientErr.Message != "" {
		return clientErr.Message
	}
	return err.Error()
}
