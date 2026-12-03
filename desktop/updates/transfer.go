package updates

import (
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"time"
)

func (s source) download(ctx context.Context, dir string, next candidate, china bool, progress func(string, int64, int64)) (string, error) {
	if err := os.MkdirAll(dir, 0700); err != nil {
		return "", err
	}
	cached := filepath.Join(dir, next.asset.Name)
	if verify(cached, next.asset.Size, next.digest) == nil {
		if info, err := os.Stat(cached); err == nil {
			progress("cache", info.Size(), info.Size())
		}
		return cached, nil
	}
	if china {
		// The mirror serves bytes only. Version and checksum always come from GitHub.
		mirrorCtx, cancel := context.WithTimeout(ctx, 75*time.Second)
		err := s.transfer(mirrorCtx, cached, s.mirror+next.asset.URL, next, func(written, total int64) { progress("china", written, total) })
		cancel()
		if err == nil {
			return cached, nil
		}
		if ctx.Err() != nil {
			return "", ctx.Err()
		}
	}
	err := s.transfer(ctx, cached, next.asset.URL, next, func(written, total int64) { progress("github", written, total) })
	if err != nil {
		return "", fmt.Errorf("无法下载 GitHub 更新包：%w", err)
	}
	return cached, nil
}

func (s source) transfer(ctx context.Context, target, url string, next candidate, progress func(int64, int64)) error {
	progress(0, next.asset.Size)
	response, err := s.get(ctx, url, "application/octet-stream")
	if err != nil {
		return err
	}
	defer response.Body.Close()
	if response.ContentLength > packageMax || (next.asset.Size > 0 && response.ContentLength >= 0 && response.ContentLength != next.asset.Size) {
		return errors.New("更新包大小与发布记录不符")
	}
	file, err := os.CreateTemp(filepath.Dir(target), ".boltcode-download-*")
	if err != nil {
		return err
	}
	defer os.Remove(file.Name())
	hasher := sha256.New()
	total := next.asset.Size
	if total == 0 && response.ContentLength > 0 {
		total = response.ContentLength
	}
	counter := &progressWriter{update: func(written int64) { progress(written, total) }}
	written, err := io.Copy(io.MultiWriter(file, hasher, counter), io.LimitReader(response.Body, packageLimit(next.asset.Size)+1))
	closeErr := file.Close()
	if err != nil || closeErr != nil {
		return errors.Join(err, closeErr)
	}
	if !packageSizeOK(written, next.asset.Size) || [sha256.Size]byte(hasher.Sum(nil)) != next.digest {
		return errors.New("更新包未通过 GitHub SHA-256 校验")
	}
	progress(written, written)
	return os.Rename(file.Name(), target)
}

type progressWriter struct {
	written int64
	last    time.Time
	update  func(int64)
}

func (p *progressWriter) Write(bytes []byte) (int, error) {
	p.written += int64(len(bytes))
	if time.Since(p.last) >= 150*time.Millisecond {
		p.last = time.Now()
		p.update(p.written)
	}
	return len(bytes), nil
}

func verify(path string, size int64, digest [sha256.Size]byte) error {
	file, err := os.Open(path)
	if err != nil {
		return err
	}
	defer file.Close()
	hasher := sha256.New()
	n, err := io.Copy(hasher, io.LimitReader(file, packageLimit(size)+1))
	if err != nil {
		return err
	}
	if !packageSizeOK(n, size) || [sha256.Size]byte(hasher.Sum(nil)) != digest {
		return errors.New("更新包未通过 GitHub SHA-256 校验")
	}
	return nil
}

func packageLimit(size int64) int64 {
	if size > 0 {
		return size
	}
	return packageMax
}

func packageSizeOK(actual, declared int64) bool {
	return actual > 0 && actual <= packageMax && (declared == 0 || actual == declared)
}
