package main

import (
	"context"
	"strings"
	"testing"
)

func TestOfflineHelp(t *testing.T) {
	t.Setenv("ATOMIX_MODE", "invalid")
	for topic, body := range helpTopics {
		if !strings.Contains(body, "示例") {
			t.Errorf("missing example: %s", topic)
		}
		if err := run(context.Background(), append(strings.Fields(topic), "--help")); err != nil {
			t.Errorf("%s: %v", topic, err)
		}
	}
	for _, alias := range []string{"dir", "s", "sum"} {
		if err := run(context.Background(), []string{"kb", alias, "-h"}); err != nil {
			t.Fatal(err)
		}
	}
	for _, args := range [][]string{{"kb", "search", "--query=--help"}, {"kb", "search", "--", "--help"}} {
		if wantsHelp(args) {
			t.Fatalf("literal dispatched to help: %v", args)
		}
	}
}

func TestOfflineDiscoveredCapability(t *testing.T) {
	t.Setenv("ATOMIX_HELP_CACHE_DIR", t.TempDir())
	c := client{format: "json"}
	ctx := context.Background()
	t.Setenv("ATOMIX_MODE", "invalid")
	args := []string{"execute", "kb.custom", "--help"}
	assertCode(t, run(ctx, args), 2)
	if err := c.result(strings.NewReader(`{"code":8200,"data":{"items":[{"name":"kb.custom","inputSchema":{"properties":{"query":{"type":"string"}}}}]}}`), "catalog"); err != nil {
		t.Fatal(err)
	}
	if err := run(ctx, args); err != nil {
		t.Fatal(err)
	}
	if err := run(ctx, []string{"kb", "custom", "--help"}); err != nil {
		t.Fatal(err)
	}
}
