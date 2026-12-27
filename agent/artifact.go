//go:build windows

package main

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"golang.org/x/sys/windows"
	"io"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

var publicationMu sync.Mutex

func validDigest(h string) bool {
	b, e := hex.DecodeString(h)
	return e == nil && len(b) == sha256.Size && h == strings.ToLower(h)
}
func checkedFile(p, h string) error { return checkedFileContext(context.Background(), p, h) }
func checkedFileContext(ctx context.Context, p, h string) error {
	file, err := os.Open(p)
	if err != nil {
		return err
	}
	defer file.Close()
	hash := sha256.New()
	if _, err = io.Copy(hash, contextReader{ctx: ctx, reader: file}); err != nil {
		return err
	}
	if hex.EncodeToString(hash.Sum(nil)) != strings.ToLower(h) {
		return errors.New("managed crash digest mismatch")
	}
	return nil
}

func (c Crash) resolvePath() (string, error) {
	return c.resolvePathContext(context.Background())
}

func (c Crash) resolvePathContext(ctx context.Context) (string, error) {
	if !validDigest(c.SHA256) {
		return "", errors.New("invalid SHA-256")
	}
	j, _, e := project.GetJob(c.JobGUID.String())
	if e != nil {
		return "", e
	}
	p := joinPath(j.AFLDir, j.Output, "crashes", c.SHA256)
	return p, checkedFileContext(ctx, p, c.SHA256)
}
func originalIdentity(f *os.File, h string) (string, *time.Time) {
	var i windows.ByHandleFileInformation
	if windows.GetFileInformationByHandle(windows.Handle(f.Fd()), &i) != nil || (i.FileIndexHigh == 0 && i.FileIndexLow == 0) || (i.CreationTime.HighDateTime == 0 && i.CreationTime.LowDateTime == 0) {
		return "", nil
	}
	t := time.Unix(0, i.CreationTime.Nanoseconds()).UTC()
	return fmt.Sprintf("%08x:%08x%08x:%08x%08x:%s", i.VolumeSerialNumber, i.FileIndexHigh, i.FileIndexLow, i.CreationTime.HighDateTime, i.CreationTime.LowDateTime, h), &t
}
func collectArtifact(j Job, source string) (Crash, error) {
	return collectArtifactContext(context.Background(), j, source)
}

type contextReader struct {
	ctx    context.Context
	reader io.Reader
}

func (r contextReader) Read(p []byte) (int, error) {
	if err := r.ctx.Err(); err != nil {
		return 0, err
	}
	return r.reader.Read(p)
}

func collectArtifactContext(ctx context.Context, j Job, source string) (Crash, error) {
	c := newCrash(j.GUID, filepath.Base(filepath.Dir(filepath.Dir(source))), getFuncAddr(source), "")
	in, e := os.Open(source)
	if e != nil {
		return c, e
	}
	defer in.Close()
	dir := joinPath(j.AFLDir, j.Output, "crashes")
	if e = os.MkdirAll(dir, 0755); e != nil {
		return c, e
	}
	out, e := os.CreateTemp(dir, ".publish-*")
	if e != nil {
		return c, e
	}
	defer os.Remove(out.Name())
	h := sha256.New()
	size, e := io.Copy(io.MultiWriter(out, h), contextReader{ctx: ctx, reader: in})
	if e == nil {
		e = out.Sync()
	}
	ce := out.Close()
	if e == nil {
		e = ce
	}
	if e != nil {
		return c, e
	}
	digest := hex.EncodeToString(h.Sum(nil))
	c.SHA256, c.SizeBytes, c.SourcePath = digest, &size, source
	c.SourceID, c.ObservedAt = originalIdentity(in, digest)
	c.Args = filepath.Join(dir, digest)
	if err := ctx.Err(); err != nil {
		return c, err
	}
	publicationMu.Lock()
	defer publicationMu.Unlock()
	if checkedFileContext(ctx, c.Args, digest) == nil {
		return c, nil
	}
	if err := ctx.Err(); err != nil {
		return c, err
	}
	if e = os.Rename(out.Name(), c.Args); e != nil {
		return c, e
	}
	return c, checkedFileContext(ctx, c.Args, digest)
}
