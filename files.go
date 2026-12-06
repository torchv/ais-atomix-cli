package main

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"mime"
	"mime/multipart"
	"net/url"
	"os"
	"path/filepath"
	"strings"
)

const fileLimit = 256 << 20

func (c *client) file(ctx context.Context, args []string) error {
	if len(args) == 0 {
		return fail(2, "expected file operation")
	}
	fs := flag.NewFlagSet("file", flag.ContinueOnError)
	var source, name, target, remote, code, extract string
	route := args[0]
	switch route {
	case "upload":
		fs.StringVar(&source, "file", "", "source")
		fs.StringVar(&name, "file-name", "", "uploaded filename")
		fs.StringVar(&remote, "path-name", "", "AIS destination")
	case "download", "link":
		fs.StringVar(&code, "code", "", "document code")
		fs.StringVar(&extract, "extract-is", "", "true or false")
		if route == "download" {
			fs.StringVar(&target, "save-to", "", "destination")
		} else {
			route = "downloadLink"
		}
	default:
		return fail(2, "unknown file operation")
	}
	if fs.Parse(args[1:]) != nil || fs.NArg() != 0 {
		return fail(2, "invalid file arguments")
	}
	base := "/openapi/partner/sage/file/"
	if c.mode == "managed" {
		base = c.base + "/files/"
	}
	root, e := os.OpenRoot(".")
	if e != nil {
		return e
	}
	defer root.Close()
	if route == "upload" {
		if remote == "" || !filepath.IsLocal(source) {
			return fail(2, "expected workspace file and path-name")
		}
		f, e := root.Open(source)
		if e != nil {
			return e
		}
		defer f.Close()
		s, e := f.Stat()
		if e != nil || !s.Mode().IsRegular() || s.Size() > fileLimit {
			return fail(10, "invalid upload source or size")
		}
		if name == "" {
			name = filepath.Base(source)
		}
		if name != filepath.Base(name) || strings.ContainsAny(name, "\r\n\\") || name == "." || name == ".." {
			return fail(2, "invalid filename")
		}
		reader, writer := io.Pipe()
		defer reader.Close()
		m := multipart.NewWriter(writer)
		go func() {
			e := m.WriteField("fileName", name)
			if e == nil {
				e = m.WriteField("pathName", remote)
			}
			if e == nil {
				var part io.Writer
				part, e = m.CreateFormFile("file", name)
				if e == nil {
					var n int64
					n, e = io.CopyN(part, f, s.Size())
					if n != s.Size() {
						e = io.ErrUnexpectedEOF
					}
				}
			}
			if e == nil {
				e = m.Close()
			}
			writer.CloseWithError(e)
		}()
		res, e := c.request(ctx, "POST", base+route, m.FormDataContentType(), reader)
		if e != nil {
			return e
		}
		defer res.Body.Close()
		return c.result(res.Body, "file")
	}
	if code == "" || (extract != "" && extract != "true" && extract != "false") {
		return fail(2, "invalid code or extract-is")
	}
	q := url.Values{"code": {code}}
	if extract != "" {
		q.Set("extractIs", extract)
	}
	path := base + route + "?" + q.Encode()
	if route == "downloadLink" {
		return c.call(ctx, path, nil, "file")
	}
	if !filepath.IsLocal(target) || filepath.Clean(target) == "." {
		return fail(2, "expected workspace destination file")
	}
	res, e := c.request(ctx, "GET", path, "", nil)
	if e != nil {
		return e
	}
	defer res.Body.Close()
	mt, _, _ := mime.ParseMediaType(res.Header.Get("Content-Type"))
	disp, _, _ := mime.ParseMediaType(res.Header.Get("Content-Disposition"))
	if disp != "attachment" && (mt == "application/json" || strings.HasSuffix(mt, "+json")) {
		b, e := limited(res.Body, 16<<20)
		if e != nil {
			return e
		}
		if e = c.result(bytes.NewReader(b), "file"); e != nil {
			return e
		}
		return fail(9, "expected download attachment")
	}
	if disp != "attachment" && (mt == "text/html" || mt == "") {
		return fail(9, "unexpected download response")
	}
	if res.ContentLength > fileLimit {
		return fail(10, "download exceeds limit")
	}
	dir, e := root.OpenRoot(filepath.Dir(target))
	if e != nil {
		return e
	}
	defer dir.Close()
	var id [16]byte
	if _, e = rand.Read(id[:]); e != nil {
		return e
	}
	tmp := fmt.Sprintf(".atomix-%x", id)
	f, e := dir.OpenFile(tmp, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if e != nil {
		return e
	}
	defer dir.Remove(tmp)
	defer f.Close()
	n, e := io.Copy(f, io.LimitReader(res.Body, fileLimit+1))
	if e != nil || n > fileLimit || (res.ContentLength >= 0 && n != res.ContentLength) {
		return fail(10, "incomplete or oversized download")
	}
	if e = f.Close(); e != nil {
		return e
	}
	if e = dir.Link(tmp, filepath.Base(target)); e != nil {
		return e
	}
	return json.NewEncoder(os.Stdout).Encode(obj{"path": target, "size": n})
}

// ManagedFileUpload returns this conflict before it creates a knowledge element.
func (c *client) uploadConflict(body io.Reader) error {
	b, err := limited(body, 1<<20)
	var outcome struct {
		Code int
		Data struct {
			ApprovalID string `json:"approvalId"`
		}
	}
	if err != nil || json.Unmarshal(b, &outcome) != nil || outcome.Code != 409 || outcome.Data.ApprovalID == "" {
		return fail(9, "invalid managed upload conflict response")
	}
	output := os.Stdout
	if c.format != "json" {
		output = os.Stderr
	}
	fmt.Fprintln(output, string(b))
	return fail(5, "upload awaits approval; retry the same upload after approval")
}
