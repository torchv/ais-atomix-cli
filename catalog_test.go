package main

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"testing"
	"time"
)

func TestCatalogAndStructured(t *testing.T) {
	t.Setenv("ATOMIX_HELP_CACHE_DIR", t.TempDir())
	const name = "kb.new_capability"
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer fixture" {
			t.Error("missing managed authorization")
		}
		switch r.URL.Path {
		case "/kb/internal/atomix/capabilities":
			if r.URL.Query().Get("query") != "支付 & 结算" || r.URL.Query().Get("cursor") != "+/=" {
				t.Error("incorrect query")
			}
			w.Write([]byte(`{"code":8200,"data":{"items":[{"name":"kb.new_capability"}]}}`))
		case "/kb/internal/atomix/capabilities/" + name:
			w.Write([]byte(`{"code":8200,"data":{"inputSchema":{"type":"object"}}}`))
		case "/kb/internal/atomix/execute-structured":
			var payload struct {
				Name      string
				Arguments map[string]json.RawMessage
			}
			if r.Method != "POST" || json.NewDecoder(r.Body).Decode(&payload) != nil || payload.Name != name || string(payload.Arguments["id"]) != "9007199254740993" {
				t.Error("structured request lost data")
			}
			w.Write([]byte(`{"code":8200,"data":{"success":true}}`))
		default:
			t.Errorf("unexpected route %s", r.URL.Path)
		}
	}))
	defer srv.Close()
	t.Setenv("ATOMIX_MODE", "managed")
	t.Setenv("KB_TOKEN", "")
	t.Setenv("KB_EXECUTE_URL", "")
	t.Setenv("DSH_AIS_GATEWAY_URL", srv.URL)
	t.Setenv("DSH_AIS_EXECUTION_TOKEN", "fixture")
	ctx := context.Background()
	for _, args := range [][]string{{"search", "支付 & 结算", "--cursor", "+/="}, {"schema", name}, {"describe", name}} {
		if e := run(ctx, append([]string{"capabilities"}, args...)); e != nil {
			t.Fatal(e)
		}
	}
	r, w, e := os.Pipe()
	if e != nil {
		t.Fatal(e)
	}
	old := os.Stdin
	os.Stdin = r
	defer func() { os.Stdin = old; r.Close() }()
	w.WriteString(`{"id":9007199254740993}`)
	w.Close()
	if e = run(ctx, []string{"execute", name, "--stdin"}); e != nil {
		t.Fatal(e)
	}
}
func TestRedirectPolicy(t *testing.T) {
	dest := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { t.Error("followed redirect") }))
	defer dest.Close()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { http.Redirect(w, r, dest.URL, 307) }))
	defer srv.Close()
	t.Setenv("ATOMIX_MODE", "standalone")
	t.Setenv("KB_TOKEN", "fixture")
	t.Setenv("KB_EXECUTE_URL", srv.URL)
	t.Setenv("DSH_AIS_GATEWAY_URL", "")
	t.Setenv("DSH_AIS_EXECUTION_TOKEN", "")
	c, e := configure(time.Second, "json")
	if e != nil {
		t.Fatal(e)
	}
	assertCode(t, c.call(context.Background(), c.base+"/execute", obj{"command": "kb ls"}, "command"), 7)
}
