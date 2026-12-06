package main

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"os/signal"
	"regexp"
	"strings"
	"time"
)

var version = "dev"

const help = `atomix [--format json|text|raw] [--timeout 60s] COMMAND
  kb <command> [args...]           Local help: atomix kb COMMAND --help
  run COMMAND | --command-file FILE | --stdin
  file upload --file FILE --path-name PATH
  file download --code CODE --save-to FILE [--extract-is true|false]
  file link --code CODE [--extract-is true|false]
  config show | validate
  capabilities list [--cursor C] | search QUERY [--cursor C] | describe NAME | schema NAME
  execute NAME --stdin            Read structured arguments as one JSON object
  version
Example: atomix kb search --query "信贷审批" --mode hybrid
Bind leading-dash values with --option=value. Use -- before literal positional arguments.`

type failure struct {
	code int
	msg  string
}

func (f failure) Error() string     { return f.msg }
func fail(code int, s string) error { return failure{code, s} }

var safe = regexp.MustCompile("^[A-Za-z0-9_./,:=@-]+$")

func encode(a []string) string {
	out := make([]string, len(a))
	for i, v := range a {
		if !safe.MatchString(v) {
			v = `"` + strings.NewReplacer(`\`, `\\`, `"`, `\"`).Replace(v) + `"`
		}
		out[i] = v
	}
	return strings.Join(out, " ")
}
func limited(r io.Reader, n int64) ([]byte, error) {
	b, e := io.ReadAll(io.LimitReader(r, n+1))
	if int64(len(b)) > n {
		return nil, errors.New("size limit exceeded")
	}
	return b, e
}

type client struct {
	http                                      *http.Client
	origin, base, header, token, mode, format string
}

func configure(timeout time.Duration, format string) (*client, error) {
	mode := os.Getenv("ATOMIX_MODE")
	if mode == "" {
		mode = "standalone"
	}
	c := &client{mode: mode, format: format, base: "/kb/atomix", header: "token"}
	endpoint, token := os.Getenv("KB_EXECUTE_URL"), os.Getenv("KB_TOKEN")
	transport := http.DefaultTransport.(*http.Transport).Clone()
	switch mode {
	case "managed":
		if endpoint != "" || token != "" {
			return nil, fail(3, "conflicting standalone configuration")
		}
		endpoint, token = os.Getenv("DSH_AIS_GATEWAY_URL"), os.Getenv("DSH_AIS_EXECUTION_TOKEN")
		transport.Proxy = nil
		c.base = "/kb/internal/atomix"
		c.header = "Authorization"
	case "standalone":
		if os.Getenv("DSH_AIS_EXECUTION_TOKEN") != "" || os.Getenv("DSH_AIS_GATEWAY_URL") != "" {
			return nil, fail(3, "conflicting managed configuration")
		}
	default:
		return nil, fail(3, "invalid ATOMIX_MODE")
	}
	u, e := url.Parse(endpoint)
	if e != nil || u.Hostname() == "" || (u.Scheme != "https" && u.Scheme != "http") || u.User != nil || u.RawQuery != "" || u.Fragment != "" || (u.Path != "" && u.Path != "/" && !(mode == "standalone" && u.Path == c.base+"/execute")) {
		return nil, fail(3, "invalid AIS endpoint")
	}
	token = strings.TrimSpace(token)
	if token == "" || strings.ContainsAny(token, "\r\n") {
		return nil, fail(3, "missing or invalid credential")
	}
	if mode == "managed" || strings.HasPrefix(token, "tk") {
		c.header = "Authorization"
		token = "Bearer " + token
	} else if strings.HasPrefix(token, "Bearer ") {
		c.header = "Authorization"
	}
	if path := os.Getenv("ATOMIX_CA_FILE"); path != "" {
		b, e := os.ReadFile(path)
		pool, pe := x509.SystemCertPool()
		if pe != nil || e != nil || !pool.AppendCertsFromPEM(b) {
			return nil, fail(3, "invalid enterprise CA")
		}
		transport.TLSClientConfig = &tls.Config{RootCAs: pool, MinVersion: tls.VersionTLS12}
	}
	c.origin = u.Scheme + "://" + u.Host
	c.token = token
	c.http = &http.Client{Timeout: timeout, Transport: transport, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	return c, nil
}
func (c *client) request(ctx context.Context, method, path, ct string, body io.Reader) (*http.Response, error) {
	req, e := http.NewRequestWithContext(ctx, method, c.origin+path, body)
	if e != nil {
		return nil, fail(2, "invalid request")
	}
	var id [16]byte
	if _, e = rand.Read(id[:]); e != nil {
		return nil, e
	}
	req.Header.Set("X-Request-Id", fmt.Sprintf("%x", id))
	req.Header.Set(c.header, c.token)
	if c.mode == "standalone" {
		for k, h := range map[string]string{"KB_APP_ID": "appId", "KB_THREAD_ID": "threadId", "KB_TASK_ID": "taskId", "KB_ATOMIX_SCOPE_ID": "X-Atomix-Scope-Id"} {
			if v := os.Getenv(k); v != "" {
				req.Header.Set(h, v)
			}
		}
	}
	if ct != "" {
		req.Header.Set("Content-Type", ct)
	}
	res, e := c.http.Do(req)
	if e != nil {
		code := 7
		if errors.Is(e, context.Canceled) {
			code = 130
		} else if errors.Is(e, context.DeadlineExceeded) {
			code = 8
		}
		return nil, fail(code, fmt.Sprintf("transfer interrupted, check execution status (request %x)", id))
	}
	if res.StatusCode < 200 || res.StatusCode >= 300 {
		defer res.Body.Close()
		if res.StatusCode == http.StatusConflict && c.mode == "managed" && method == "POST" && path == c.base+"/files/upload" {
			return nil, c.uploadConflict(res.Body)
		}
		code := 7
		switch res.StatusCode {
		case 401:
			code = 4
		case 403:
			code = 5
		}
		return nil, fail(code, fmt.Sprintf("HTTP %d (request %x)", res.StatusCode, id))
	}
	return res, nil
}

type obj = map[string]any

func (c *client) result(r io.Reader, kind string) error {
	b, e := limited(r, 16<<20)
	if e != nil {
		if errors.Is(e, context.DeadlineExceeded) {
			return fail(8, "response timed out; check execution status")
		}
		if errors.Is(e, context.Canceled) {
			return fail(130, "response interrupted")
		}
		return fail(9, "incomplete or oversized response")
	}
	var env struct {
		Code *int
		Data json.RawMessage
	}
	if json.Unmarshal(b, &env) != nil || env.Code == nil {
		return fail(9, "invalid AIS Result")
	}
	code := 0
	if *env.Code != 8200 {
		code = 6
		if *env.Code == 8302 {
			code = 4
		}
		if *env.Code == 8403 {
			code = 5
		}
	}
	var inner obj
	json.Unmarshal(env.Data, &inner)
	if code == 0 && kind == "command" {
		ok, valid := inner["success"].(bool)
		if !valid {
			return fail(9, "missing command success")
		}
		payload, _ := inner["data"].(map[string]any)
		if !ok || payload["partial"] == true {
			code = 6
		}
	}
	if code != 0 {
		if c.format == "json" {
			fmt.Println(string(b))
		} else {
			fmt.Fprintln(os.Stderr, string(b))
		}
		return fail(code, "AIS reported failure")
	}
	cacheDiscovery(kind, env.Data)
	if kind == "schema" || strings.HasPrefix(kind, "schema/") {
		return printSchema(env.Data)
	}
	if c.format == "raw" {
		p, _ := inner["data"].(map[string]any)
		v, ok := p["outputContent"].(string)
		if !ok || inner["command"] != "cat" || inner["msg"] != nil || p["truncated"] == true || p["has_more"] == true || inner["has_more"] == true || p["next_range"] != nil || p["msg"] != nil {
			return fail(2, "raw unavailable for this response; use JSON or file download")
		}
		fmt.Print(v)
		return nil
	}
	if c.format == "text" {
		var out bytes.Buffer
		json.Indent(&out, b, "", "  ")
		fmt.Println(out.String())
	} else {
		fmt.Println(string(b))
	}
	return nil
}
func (c *client) call(ctx context.Context, path string, payload any, kind string) error {
	var body io.Reader
	method := "GET"
	if payload != nil {
		b, e := json.Marshal(payload)
		if e != nil {
			return e
		}
		body = bytes.NewReader(b)
		method = "POST"
	}
	res, e := c.request(ctx, method, path, "application/json", body)
	if e != nil {
		return e
	}
	defer res.Body.Close()
	err := c.result(res.Body, kind)
	if err != nil && res.Request != nil {
		if errors.Is(ctx.Err(), context.Canceled) {
			return fail(130, "response interrupted")
		}
	}
	return err
}
func run(ctx context.Context, a []string) error {
	fs := flag.NewFlagSet("atomix", flag.ContinueOnError)
	format := fs.String("format", "json", "output format")
	timeout := fs.Duration("timeout", 60*time.Second, "request deadline")
	fs.Usage = func() { fmt.Fprintln(os.Stderr, help) }
	if e := fs.Parse(a); e != nil {
		if e == flag.ErrHelp {
			return nil
		}
		return fail(2, e.Error())
	}
	a = fs.Args()
	if len(a) > 0 && wantsHelp(a) {
		return localHelp(a)
	}
	if len(a) == 0 || a[0] == "help" {
		fmt.Println(help)
		return nil
	}
	if a[0] == "version" {
		fmt.Println(version)
		return nil
	}
	if (*format != "json" && *format != "raw" && *format != "text") || *timeout <= 0 {
		return fail(2, "invalid format or timeout")
	}
	if *format == "raw" && !(len(a) >= 2 && a[0] == "kb" && a[1] == "cat") {
		return fail(2, "raw requires kb cat")
	}
	c, e := configure(*timeout, *format)
	if e != nil {
		return e
	}
	var command string
	switch a[0] {
	case "config":
		if len(a) != 2 || (a[1] != "show" && a[1] != "validate") {
			return fail(2, "expected config show or validate")
		}
		return json.NewEncoder(os.Stdout).Encode(map[string]string{"mode": c.mode, "endpoint": c.origin + c.base + "/execute"})
	case "capabilities":
		return c.catalog(ctx, a[1:])
	case "execute":
		return c.structured(ctx, a[1:])
	case "file":
		return c.file(ctx, a[1:])
	case "kb":
		command = encode(a)
	case "run":
		var reader io.Reader
		switch {
		case len(a) == 2 && a[1] == "--stdin":
			reader = os.Stdin
		case len(a) == 3 && a[1] == "--command-file":
			f, e := os.Open(a[2])
			if e != nil {
				return fail(10, "cannot open command file")
			}
			defer f.Close()
			reader = f
		case len(a) == 2 && !strings.HasPrefix(a[1], "--"):
			command = a[1]
		default:
			return fail(2, "expected one command or one input source")
		}
		if reader != nil {
			b, e := limited(reader, 1<<20)
			if e != nil {
				return fail(2, "command unreadable or oversized")
			}
			command = string(b)
		}
	default:
		return fail(2, "unknown command")
	}
	if strings.TrimSpace(command) == "" || len(command) > 1<<20 {
		return fail(2, "empty or oversized command")
	}
	return c.call(ctx, c.base+"/execute", obj{"command": command}, "command")
}
func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
	if e := run(ctx, os.Args[1:]); e != nil {
		fmt.Fprintln(os.Stderr, e)
		var f failure
		if errors.As(e, &f) {
			os.Exit(f.code)
		}
		os.Exit(10)
	}
}
