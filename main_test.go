package main

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func assertCode(t *testing.T, e error, want int) {
	t.Helper()
	var f failure
	if want == 0 && e == nil {
		return
	}
	if !errors.As(e, &f) || f.code != want {
		t.Fatalf("want %d got %v", want, e)
	}
}
func TestJavaTokenizer(t *testing.T) {
	src := os.Getenv("ATOMIX_TOKENIZER_SOURCE")
	if src == "" {
		t.Skip("set ATOMIX_TOKENIZER_SOURCE to AIS CommandLineTokenizer.java")
	}
	dir := t.TempDir()
	if b, e := exec.Command("javac", "-d", dir, src, "tests/TokenizerContract.java").CombinedOutput(); e != nil {
		t.Fatalf("%s %v", b, e)
	}
	args := []string{"kb", "edit", "--new-string=", "--old-string=中文 含 空格", "--", "-option", "", "<p>\"single'\\\nline\t</p>"}
	cmd := exec.Command("java", append([]string{"-cp", dir, "TokenizerContract", encode(args)}, args...)...)
	if b, e := cmd.CombinedOutput(); e != nil {
		t.Fatalf("%s %v", b, e)
	}
}
func TestEnvelope(t *testing.T) {
	for _, x := range []struct {
		s    string
		code int
	}{{`{"code":8200,"data":{"success":true}}`, 0}, {`{"code":8200,"data":{"success":false,"errorDetails":{"detail":42}}}`, 6}, {`{"code":8200,"data":{"success":true,"data":{"partial":true}}}`, 6}, {`{"code":8200}`, 9}, {`{"code":8302}`, 4}, {`{"code":8403}`, 5}, {"<html>", 9}} {
		assertCode(t, (&client{format: "json"}).result(strings.NewReader(x.s), "command"), x.code)
	}
	assertCode(t, (&client{format: "raw"}).result(strings.NewReader(`{"code":8200,"data":{"command":"cat","success":true,"data":{"outputContent":"x","has_more":true}}}`), "command"), 2)
}
func TestManagedFiles(t *testing.T) {
	t.Chdir(t.TempDir())
	os.WriteFile("source", []byte("sample"), 0600)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer fixture" || r.Header.Get("appId") != "" || r.Header.Get("X-Request-Id") == "" {
			t.Error("invalid managed headers")
		}
		switch r.URL.Path {
		case "/kb/internal/atomix/files/upload":
			f, _, e := r.FormFile("file")
			if e != nil {
				t.Error(e)
			} else {
				f.Close()
			}
			if r.FormValue("pathName") != "/test" || r.FormValue("fileName") != "source" {
				t.Error("multipart fields")
			}
			w.Write([]byte(`{"code":8200}`))
		case "/kb/internal/atomix/files/download":
			w.Header().Set("Content-Type", "application/octet-stream")
			w.Write([]byte("sample"))
		default:
			t.Errorf("unexpected route %s", r.URL.Path)
		}
	}))
	defer srv.Close()
	t.Setenv("ATOMIX_MODE", "managed")
	t.Setenv("DSH_AIS_GATEWAY_URL", srv.URL)
	t.Setenv("DSH_AIS_EXECUTION_TOKEN", "fixture")
	t.Setenv("KB_EXECUTE_URL", "")
	t.Setenv("KB_TOKEN", "")
	t.Setenv("KB_APP_ID", "spoof")
	c, e := configure(time.Second, "json")
	if e != nil {
		t.Fatal(e)
	}
	ctx := context.Background()
	if e = c.file(ctx, []string{"upload", "--file", "source", "--path-name", "/test"}); e != nil {
		t.Fatal(e)
	}
	args := []string{"download", "--code", "X", "--save-to", "target"}
	if e = c.file(ctx, args); e != nil {
		t.Fatal(e)
	}
	if b, _ := os.ReadFile("target"); string(b) != "sample" {
		t.Fatal("corrupt download")
	}
	if c.file(ctx, args) == nil {
		t.Fatal("overwrite")
	}
	os.Symlink(filepath.Dir(t.TempDir()), "outside")
	args[4] = "outside/file"
	if c.file(ctx, args) == nil {
		t.Fatal("escaped workspace")
	}
	t.Setenv("KB_TOKEN", "other")
	_, e = configure(time.Second, "json")
	assertCode(t, e, 3)
}

func TestManagedUploadApproval(t *testing.T) {
	const result = `{"code":409,"message":"pending","data":{"approvalId":"upload-example"}}`
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusConflict)
		w.Write([]byte(result))
	}))
	defer srv.Close()
	c := client{http: srv.Client(), origin: srv.URL, base: "/kb/internal/atomix", mode: "managed", header: "Authorization", format: "json"}
	out, e := os.CreateTemp(t.TempDir(), "output")
	if e != nil {
		t.Fatal(e)
	}
	previous := os.Stdout
	os.Stdout = out
	defer func() { os.Stdout = previous; out.Close() }()
	_, e = c.request(context.Background(), "POST", c.base+"/files/upload", "multipart/form-data", strings.NewReader(""))
	assertCode(t, e, 5)
	b, e := os.ReadFile(out.Name())
	if e != nil || strings.TrimSpace(string(b)) != result {
		t.Fatalf("approval result lost: %v %s", e, b)
	}
	assertCode(t, c.uploadConflict(strings.NewReader(`{"code":409}`)), 9)
}
