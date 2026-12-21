package main

import (
	"bytes"
	"os"
	"strings"
	"testing"
	"unicode"

	"github.com/eyotang/s3flow/internal/update"
)

func TestNativeCommandsAndGroupedHelp(t *testing.T) {
	for _, name := range []string{"get", "push", "s3get", "s3push", "unzip", "s3unzip"} {
		var out, errOut bytes.Buffer
		if code := run([]string{name, "--help"}, &out, &errOut); code != 0 || errOut.Len() != 0 {
			t.Fatalf("%s: code=%d stderr=%s", name, code, &errOut)
		}
		for _, heading := range []string{"Connection:", "Credentials:", "Transfer:", "Files:", "General:"} {
			if !strings.Contains(out.String(), heading) {
				t.Fatalf("%s: missing %s", name, heading)
			}
		}
		if !strings.Contains(out.String(), "--concurrency N") {
			t.Fatal(out.String())
		}
	}
}

func TestNativeVersionsDoNotStartTransfers(t *testing.T) {
	previous := update.Version
	update.Version = "v1.2.3"
	t.Cleanup(func() { update.Version = previous })
	for _, args := range [][]string{{"--version"}, {"get", "--version"}, {"push", "--version"}, {"unzip", "--version"}, {"tree", "--version"}, {"s3tree", "--version"}, {"du", "--version"}, {"s3du", "--version"}, {"md5sum", "--version"}, {"s3md5sum", "--version"}} {
		var out, errOut bytes.Buffer
		if code := run(args, &out, &errOut); code != 0 || errOut.Len() != 0 {
			t.Fatalf("%v: code=%d stderr=%s", args, code, &errOut)
		}
		if !strings.HasSuffix(out.String(), "v1.2.3\n") {
			t.Fatal(out.String())
		}
	}
}

func TestCobraRejectsBadArgumentsAndParsesFlagsAfterPaths(t *testing.T) {
	for _, tc := range []struct {
		args []string
		want string
	}{
		{[]string{"unknown"}, "unknown command"},
		{[]string{"get", "--unknown"}, "unknown flag"},
		{[]string{"get", "s3://bucket/key", "--concurrency", "129"}, "--concurrency must"},
		{[]string{"get", "-p", "example", "-r", "s3://bucket/", "--part-size", "0"}, "part-size"},
		{[]string{"push", "file", "s3://bucket/key", "--part-size", "1MiB"}, "upload part size"},
		{[]string{"push", t.TempDir(), "s3://bucket/prefix/", "-p", "example", "--force"}, "没有可上传的文件"},
		{[]string{"tree"}, "one S3 bucket or prefix is required"},
		{[]string{"du", "s3://bucket/", "--top", "-1"}, "--top must be zero or greater"},
		{[]string{"md5sum"}, "at least 1"},
		{[]string{"s3md5sum", "--plain", "--table", "file"}, "plain table"},
	} {
		var out, errOut bytes.Buffer
		code := run(tc.args, &out, &errOut)
		if code != 2 || !strings.Contains(errOut.String(), tc.want) || out.Len() != 0 {
			t.Fatalf("%v: code=%d stdout=%s stderr=%s", tc.args, code, &out, &errOut)
		}
	}
}

func TestAllNativeHelpIsEnglish(t *testing.T) {
	for _, args := range [][]string{nil, {"--help"}, {"help", "get"}, {"help", "push"}, {"get", "--help"}, {"push", "--help"}, {"s3get", "--help"}, {"s3push", "--help"}, {"unzip", "--help"}, {"s3unzip", "--help"}, {"tree", "--help"}, {"s3tree", "--help"}, {"du", "--help"}, {"s3du", "--help"}, {"md5sum", "--help"}, {"s3md5sum", "--help"}} {
		var out, errOut bytes.Buffer
		if code := run(args, &out, &errOut); code != 0 || errOut.Len() != 0 {
			t.Fatalf("%v: code=%d stderr=%s", args, code, &errOut)
		}
		if strings.ContainsFunc(out.String(), func(r rune) bool { return unicode.Is(unicode.Han, r) }) {
			t.Fatalf("non-English help for %v: %s", args, &out)
		}
	}
}

func TestMD5SumAliasesContinueAfterFailure(t *testing.T) {
	t.Chdir(t.TempDir())
	if err := os.WriteFile("first", []byte("abc"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile("second", nil, 0600); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"md5sum", "s3md5sum"} {
		var out, stderr bytes.Buffer
		code := run([]string{name, "first", "missing", "second"}, &out, &stderr)
		const want = "900150983cd24fb0d6963f7d28e17f72  first\nd41d8cd98f00b204e9800998ecf8427e  second\n"
		if code != 1 || out.String() != want || !strings.Contains(stderr.String(), "missing") {
			t.Fatalf("%s: code=%d stdout=%q stderr=%q", name, code, &out, &stderr)
		}
	}
}
