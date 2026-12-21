package objectcmd

import (
	"context"
	"crypto/md5"
	"errors"
	"fmt"
	"io"
	"os"
	"os/signal"
	"sync"
	"sync/atomic"
	"syscall"

	"github.com/aws/aws-sdk-go-v2/service/s3"
	"github.com/eyotang/s3flow/internal/pkg"
	"github.com/spf13/cobra"
)

func newMD5SumCommand() *cobra.Command {
	var connection pkg.Options
	var plain, table bool
	cmd := newObjectCommand("md5sum", "FILE...", "Print MD5 checksums of local files and S3 objects", &connection)
	cmd.Long = cmd.Short + ".\nRead each file in order, using its full contents regardless of the S3 ETag.\nShow a live table in a terminal or md5sum-compatible lines when redirected.\nAn error skips only that file and causes a nonzero exit status."
	cmd.Example = "  s3flow md5sum s3://bucket/path/file.zip ./file.zip\n  s3md5sum --plain a.bin b.bin > checksums.md5"
	cmd.Flags().BoolVar(&plain, "plain", false, "Write md5sum-compatible lines without progress")
	cmd.Flags().BoolVar(&table, "table", false, "Show a results table even when output is redirected")
	cmd.MarkFlagsMutuallyExclusive("plain", "table")
	cmd.Args = cobra.MinimumNArgs(1)
	cmd.RunE = func(c *cobra.Command, args []string) error {
		ctx, stop := signal.NotifyContext(c.Context(), os.Interrupt, syscall.SIGTERM)
		defer stop()
		display := newMD5Display(c.OutOrStdout(), c.ErrOrStderr(), plain, table)
		status, err := runMD5Sum(ctx, connection, args, display)
		if err != nil {
			fmt.Fprintln(c.ErrOrStderr(), "s3md5sum:", displayText(err.Error()))
			return pkg.ExitError(1)
		}
		if status != 0 {
			return pkg.ExitError(status)
		}
		return nil
	}
	return cmd
}

func parseMD5Source(input string) (location, error) {
	source, err := parseLocation(input)
	if err != nil {
		return location{}, err
	}
	if source.isPrefix() || source.stream() {
		return location{}, errors.New("prefixes and stdin are unsupported")
	}
	return source, nil
}

// Open just one stream at a time. Even a broken AWS configuration must not
// prevent subsequent local files from being read.
func runMD5Sum(ctx context.Context, connection pkg.Options, inputs []string, display *md5Display) (int, error) {
	status := 0
	getClient := sync.OnceValues(func() (*s3.Client, error) {
		cfg, err := pkg.ResolveConnectionConfig(connection, pkg.ConnectionConfig(connection))
		if err != nil {
			status = 2
			return nil, err
		}
		return pkg.NewS3Client(ctx, cfg)
	})
	if err := display.header(); err != nil {
		return 1, err
	}
	buffer := make([]byte, 128<<10)
	for i, input := range inputs {
		if ctx.Err() != nil {
			status = 130
			break
		}
		progress, stop := display.progress(i+1, len(inputs), input)
		var sum string
		var client *s3.Client
		source, err := parseMD5Source(input)
		if err != nil {
			status = 2
		} else if source.remote() {
			client, err = getClient()
		}
		if err == nil {
			sum, err = md5File(ctx, client, source, progress, buffer)
		}
		stop()
		if ctx.Err() != nil {
			sum, err = "", context.Canceled
			status = 130
		} else if err != nil {
			status = max(status, 1)
		}
		if writeErr := display.result(input, sum, err); writeErr != nil {
			return 1, writeErr
		}
		if status == 130 {
			break
		}
	}
	return status, display.footer(status == 130)
}

func openMD5Source(ctx context.Context, client *s3.Client, source location) (io.ReadCloser, int64, error) {
	if source.remote() {
		result, err := client.GetObject(ctx, &s3.GetObjectInput{Bucket: &source.bucket, Key: &source.path}, func(opts *s3.Options) {
			opts.DisableLogOutputChecksumValidationSkipped = true
		})
		if err != nil {
			return nil, 0, err
		}
		if result.ContentRange != nil {
			result.Body.Close()
			return nil, 0, errors.New("unexpected partial response")
		}
		if result.ContentLength == nil {
			return result.Body, -1, nil
		}
		return result.Body, *result.ContentLength, nil
	}
	// Check before opening so a named pipe cannot block waiting for a writer.
	info, err := os.Stat(source.path)
	if err != nil {
		return nil, 0, err
	}
	if _, err := localState(info); err != nil {
		return nil, 0, err
	}
	file, err := os.Open(source.path)
	return file, info.Size(), err
}

type md5Reader struct {
	ctx  context.Context
	r    io.Reader
	read *atomic.Int64
}

func (r md5Reader) Read(p []byte) (int, error) {
	if err := r.ctx.Err(); err != nil {
		return 0, err
	}
	n, err := r.r.Read(p)
	if r.read != nil {
		r.read.Add(int64(n))
	}
	return n, err
}

func md5File(ctx context.Context, client *s3.Client, source location, progress *atomic.Int64, buffer []byte) (string, error) {
	body, size, err := openMD5Source(ctx, client, source)
	if err != nil {
		return "", err
	}
	hash := md5.New()
	n, readErr := io.CopyBuffer(hash, md5Reader{ctx, body, progress}, buffer)
	if err := errors.Join(readErr, body.Close()); err != nil {
		return "", err
	}
	if err := ctx.Err(); err != nil {
		return "", err
	}
	if size >= 0 && n != size {
		return "", fmt.Errorf("expected %d bytes, got %d", size, n)
	}
	return fmt.Sprintf("%x", hash.Sum(nil)), nil
}
