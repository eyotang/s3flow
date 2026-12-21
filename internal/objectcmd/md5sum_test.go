package objectcmd

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/charmbracelet/x/ansi"
	"github.com/eyotang/s3flow/internal/pkg"
)

func TestMD5SumLocalWithoutAWSConfig(t *testing.T) {
	// An incomplete environment would fail S3 credential resolution.
	t.Setenv("AWS_ACCESS_KEY_ID", "incomplete")
	t.Setenv("AWS_SECRET_ACCESS_KEY", "")
	t.Setenv("AWS_SECRET_KEY", "")
	t.Chdir(t.TempDir())
	for _, tc := range []struct{ name, data, sum string }{
		{"empty", "", "d41d8cd98f00b204e9800998ecf8427e"},
		{"abc", "abc", "900150983cd24fb0d6963f7d28e17f72"},
		{"./中文 文件.bin", "\x00\xff\x80\n", "1f6d00cbabcca8fc08047742afdf6cf0"},
		{"million", strings.Repeat("a", 1_000_000), "7707d6ae4e027c70eea2a935c2296f21"},
	} {
		if err := os.WriteFile(tc.name, []byte(tc.data), 0600); err != nil {
			t.Fatal(err)
		}
		var out, stderr bytes.Buffer
		code := Run("md5sum", []string{tc.name}, &out, &stderr)
		if code != 0 || out.String() != tc.sum+"  "+tc.name+"\n" || stderr.Len() != 0 {
			t.Fatalf("code=%d stdout=%q stderr=%q", code, &out, &stderr)
		}
	}
}

func TestMD5SumRejectsInvalidInputs(t *testing.T) {
	dir := t.TempDir()
	for _, tc := range []struct {
		args []string
		code int
	}{
		{[]string{}, 2}, {[]string{""}, 2}, {[]string{"-"}, 2},
		{[]string{"s3://bucket"}, 2}, {[]string{"s3://bucket/path/"}, 2},
		{[]string{"s3://bucket/folder%2F"}, 2}, {[]string{"s3://bucket/bad%"}, 2},
		{[]string{"https://example.test/file"}, 2}, {[]string{"-r", dir}, 2},
		{[]string{dir}, 1}, {[]string{filepath.Join(dir, "missing")}, 1},
	} {
		var out, stderr bytes.Buffer
		code := Run("md5sum", tc.args, &out, &stderr)
		if code != tc.code || out.Len() != 0 || stderr.Len() == 0 {
			t.Fatalf("%q: code=%d stdout=%q stderr=%q", tc.args, code, &out, &stderr)
		}
	}
}

func TestMD5SumReadsStoredS3Bytes(t *testing.T) {
	const uri = "s3://bucket/报表/a%2Bb%20c%2520.gz"
	var gets atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gets.Add(1)
		if r.Method != "GET" || r.Header.Get("Range") != "" ||
			r.Header.Get("X-Amz-Security-Token") != "temp-token" || !strings.Contains(r.Header.Get("Authorization"), "Credential=test/") {
			t.Errorf("unexpected request: %s %s %v", r.Method, r.URL, r.Header)
			w.WriteHeader(400)
			return
		}
		switch r.URL.Path {
		case "/bucket/报表/a+b c%20.gz":
			w.Header().Set("ETag", `"00000000000000000000000000000000-2"`)
			w.Header().Set("Content-Encoding", "gzip")
			w.Write([]byte{0, 255, 128, 10})
		case "/bucket/empty":
			w.Header().Set("ETag", `"00000000000000000000000000000000"`)
		default:
			t.Errorf("unexpected key: %s", r.URL)
			w.WriteHeader(400)
		}
	}))
	defer server.Close()
	for _, tc := range []struct{ path, sum string }{
		{uri, "1f6d00cbabcca8fc08047742afdf6cf0"},
		{"s3://bucket/empty", "d41d8cd98f00b204e9800998ecf8427e"},
	} {
		gets.Store(0)
		got := cli(t, server.URL, "md5sum", 0, tc.path, "--session-token", "temp-token")
		if got != tc.sum+"  "+tc.path+"\n" || gets.Load() != 1 {
			t.Fatalf("%d requests, stdout=%q", gets.Load(), got)
		}
	}
}

func TestMD5SumNeverPrintsPartialResults(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/bucket/denied":
			w.WriteHeader(403)
			fmt.Fprint(w, "<Error><Code>AccessDenied</Code></Error>")
		case "/bucket/truncated":
			w.Header().Set("Content-Length", "10")
			fmt.Fprint(w, "abc")
		case "/bucket/range":
			w.Header().Set("Content-Range", "bytes 0-2/10")
			w.WriteHeader(206)
			fmt.Fprint(w, "abc")
		default:
			t.Errorf("unexpected request: %s", r.URL)
			w.WriteHeader(400)
		}
	}))
	defer server.Close()
	for _, key := range []string{"denied", "truncated", "range"} {
		var out, stderr bytes.Buffer
		uri := "s3://bucket/" + key
		args := []string{uri, "--Endpoint", server.URL, "--ak", "test", "--sk", "test-secret"}
		code := Run("md5sum", args, &out, &stderr)
		if code != 1 || out.Len() != 0 || !strings.Contains(stderr.String(), uri) {
			t.Fatalf("%s: code=%d stdout=%q stderr=%q", key, code, &out, &stderr)
		}
	}
}

func TestMD5SumCanceled(t *testing.T) {
	file := filepath.Join(t.TempDir(), "file")
	if err := os.WriteFile(file, []byte("abc"), 0600); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	sum, err := md5File(ctx, nil, location{path: file}, nil, nil)
	if !errors.Is(err, context.Canceled) || sum != "" {
		t.Fatalf("sum=%q error=%v", sum, err)
	}
}

func TestMD5SumMixedInputsKeepOrderAndDuplicates(t *testing.T) {
	t.Chdir(t.TempDir())
	if err := os.WriteFile("本地 文件", []byte("abc"), 0600); err != nil {
		t.Fatal(err)
	}
	var gets atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gets.Add(1)
		if r.Method != "GET" {
			t.Errorf("unexpected method: %s", r.Method)
		}
		switch r.URL.Path {
		case "/bucket/denied":
			w.WriteHeader(403)
			fmt.Fprint(w, "<Error><Code>AccessDenied</Code><Message>Forbidden</Message></Error>")
		case "/bucket/empty file":
			w.Header().Set("ETag", "multipart-2")
		default:
			t.Errorf("unexpected key: %s", r.URL)
			w.WriteHeader(400)
		}
	}))
	defer server.Close()

	args := []string{"本地 文件", "s3://bucket/denied", "missing", "s3://bucket/empty%20file", "本地 文件",
		"--endpoint", server.URL, "--ak", "test", "--sk", "test-secret"}
	var out, stderr bytes.Buffer
	code := Run("md5sum", args, &out, &stderr)
	const local = "900150983cd24fb0d6963f7d28e17f72  本地 文件\n"
	const remote = "d41d8cd98f00b204e9800998ecf8427e  s3://bucket/empty%20file\n"
	if code != 1 || gets.Load() != 2 || out.String() != local+remote+local ||
		!strings.Contains(stderr.String(), "AccessDenied") || !strings.Contains(stderr.String(), "missing") ||
		strings.Contains(stderr.String(), "\x1b") {
		t.Fatalf("code=%d requests=%d stdout=%q stderr=%q", code, gets.Load(), &out, &stderr)
	}
}

func TestMD5SumBadConfigurationOrPathKeepsLocalResults(t *testing.T) {
	t.Chdir(t.TempDir())
	if err := os.WriteFile("empty", nil, 0600); err != nil {
		t.Fatal(err)
	}
	for _, args := range [][]string{
		{"empty", "s3://bucket/object", "--ak", "incomplete", "empty"},
		{"empty", "s3://bucket/prefix/", "empty"},
		{"empty", "s3://bucket/bad%", "empty"},
	} {
		var out, stderr bytes.Buffer
		code := Run("md5sum", args, &out, &stderr)
		if code != 2 || out.String() != strings.Repeat("d41d8cd98f00b204e9800998ecf8427e  empty\n", 2) || stderr.Len() == 0 {
			t.Fatalf("%q: code=%d stdout=%q stderr=%q", args, code, &out, &stderr)
		}
	}
}

func TestMD5SumTableWidthsAndControlCharacters(t *testing.T) {
	const sum = "900150983cd24fb0d6963f7d28e17f72"
	path := strings.Repeat("报表 📦 ", 8) + "tail\n\t\x1b[31m"
	for _, width := range []int{20, 32, 37, 45, 57, 58, 80, 120} {
		var out bytes.Buffer
		display := &md5Display{out: &out, table: true, width: width}
		for _, err := range []error{
			display.header(),
			display.result(path, sum, nil),
			display.result("bad", "", errors.New("AccessDenied\n\x1b[0m")),
			display.footer(false),
		} {
			if err != nil {
				t.Fatal(err)
			}
		}
		got := out.String()
		if strings.ContainsAny(got, "\x1b\t\r") || !strings.Contains(got, "AccessDenied") ||
			!strings.Contains(got, "成功 1  ·  失败 1") || !strings.Contains(got, "MD5") {
			t.Fatalf("width %d: %q", width, got)
		}
		for _, line := range strings.Split(got, "\n") {
			if ansi.StringWidth(line) > width {
				t.Fatalf("width %d overflow: %q", width, line)
			}
			if left, _, ok := strings.Cut(line, "│"); ok && ansi.StringWidth(left) != width-md5FixedWidth+1 {
				t.Fatalf("misaligned column: %q", line)
			}
		}
		if width < 32 {
			got = strings.ReplaceAll(got, "\n", "")
		}
		if strings.Count(got, sum) != 1 {
			t.Fatalf("width %d digest: %q", width, got)
		}
	}
}

func TestMD5SumPlainEscapes(t *testing.T) {
	var out, stderr bytes.Buffer
	d := newMD5Display(&out, &stderr, true, false)
	const path = "dir\\name\nfile\r\t中文"
	const sum = "900150983cd24fb0d6963f7d28e17f72"
	if err := d.result(path, sum, nil); err != nil {
		t.Fatal(err)
	}
	if out.String() != "\\"+sum+"  dir\\\\name\\nfile\\r\t中文\n" {
		t.Fatalf("not a GNU escaped record: %q", &out)
	}
	if err := d.result("bad\x1b[2J\n", "", errors.New("fail\r\x1b[31m")); err != nil {
		t.Fatal(err)
	}
	if strings.ContainsAny(stderr.String(), "\x1b\r") || strings.Count(stderr.String(), "\n") != 1 {
		t.Fatalf("unsafe diagnostic: %q", &stderr)
	}
}

func TestMD5SumCanceledBatchKeepsCompletedRows(t *testing.T) {
	t.Chdir(t.TempDir())
	if err := os.WriteFile("first", []byte("abc"), 0600); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(200)
		w.(http.Flusher).Flush()
		cancel()
		<-r.Context().Done()
	}))
	defer server.Close()
	var out, stderr bytes.Buffer
	display := newMD5Display(&out, &stderr, false, true)
	connection := pkg.Options{Endpoint: server.URL, AccessKey: "test", SecretKey: "test-secret", PathStyle: true}
	code, err := runMD5Sum(ctx, connection, []string{"first", "s3://bucket/interrupted", "last"}, display)
	if err != nil || code != 130 || strings.Count(out.String(), "900150983cd24fb0d6963f7d28e17f72") != 1 ||
		!strings.Contains(out.String(), "已取消") || strings.Contains(out.String(), "last") {
		t.Fatalf("code=%d err=%v stdout=%q stderr=%q", code, err, &out, &stderr)
	}
}
