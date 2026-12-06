package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"net/url"
	"os"
	"regexp"
	"strings"
)

var capabilityName = regexp.MustCompile(`^[A-Za-z0-9_][A-Za-z0-9_.-]{0,255}$`)

func (c *client) catalog(ctx context.Context, args []string) error {
	if len(args) < 1 {
		return fail(2, "expected list, search, describe or schema")
	}
	path := c.base + "/capabilities"
	switch args[0] {
	case "describe", "schema":
		if len(args) != 2 || !capabilityName.MatchString(args[1]) {
			return fail(2, "expected capability name")
		}
		return c.call(ctx, path+"/"+url.PathEscape(args[1]), nil, args[0]+"/"+args[1])
	case "list", "search":
		q := url.Values{}
		rest := args[1:]
		if args[0] == "search" {
			if len(rest) == 0 || strings.TrimSpace(rest[0]) == "" {
				return fail(2, "expected search query")
			}
			q.Set("query", rest[0])
			rest = rest[1:]
		}
		fs := flag.NewFlagSet("catalog", flag.ContinueOnError)
		cursor := fs.String("cursor", "", "pagination cursor")
		if fs.Parse(rest) != nil || fs.NArg() != 0 {
			return fail(2, "invalid catalog options")
		}
		if *cursor != "" {
			q.Set("cursor", *cursor)
		}
		if len(q) > 0 {
			path += "?" + q.Encode()
		}
		return c.call(ctx, path, nil, "catalog")
	default:
		return fail(2, "unknown capabilities command")
	}
}
func (c *client) structured(ctx context.Context, args []string) error {
	if len(args) != 2 || !capabilityName.MatchString(args[0]) || args[1] != "--stdin" {
		return fail(2, "expected execute NAME --stdin")
	}
	b, e := limited(os.Stdin, 1<<20)
	var arguments map[string]json.RawMessage
	if e != nil || json.Unmarshal(b, &arguments) != nil || arguments == nil {
		return fail(2, "expected one JSON arguments object within 1 MiB")
	}
	return c.call(ctx, c.base+"/execute-structured", obj{"name": args[0], "arguments": arguments}, "command")
}
func printSchema(data json.RawMessage) error {
	var detail struct {
		Schema json.RawMessage `json:"inputSchema"`
	}
	if json.Unmarshal(data, &detail) != nil || len(detail.Schema) == 0 || detail.Schema[0] != '{' {
		return fail(9, "missing capability inputSchema")
	}
	_, e := fmt.Println(string(detail.Schema))
	return e
}
