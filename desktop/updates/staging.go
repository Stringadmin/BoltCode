package updates

import (
	"archive/zip"
	"context"
	"crypto/sha256"
	"debug/pe"
	"errors"
	"io"
	"os"

	"github.com/wailsapp/wails/v3/pkg/updater"
)

func extractBinary(archive, target string) ([]byte, int64, error) {
	reader, err := zip.OpenReader(archive)
	if err != nil {
		return nil, 0, err
	}
	defer reader.Close()
	var binary *zip.File
	for _, file := range reader.File {
		if file.Name == "BoltCode.exe" {
			if binary != nil || !file.Mode().IsRegular() || file.UncompressedSize64 == 0 || file.UncompressedSize64 > packageMax {
				return nil, 0, errors.New("Windows 更新包中的可执行文件无效")
			}
			binary = file
		}
	}
	if binary == nil {
		return nil, 0, errors.New("Windows 更新包缺少 BoltCode.exe")
	}
	src, err := binary.Open()
	if err != nil {
		return nil, 0, err
	}
	defer src.Close()
	dst, err := os.OpenFile(target, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0700)
	if err != nil {
		return nil, 0, err
	}
	hash := sha256.New()
	n, err := io.Copy(io.MultiWriter(dst, hash), io.LimitReader(src, int64(binary.UncompressedSize64)+1))
	if err := errors.Join(err, dst.Close()); err != nil {
		return nil, 0, err
	}
	image, err := pe.Open(target)
	if err != nil {
		return nil, 0, err
	}
	defer image.Close()
	if uint64(n) != binary.UncompressedSize64 || image.Machine != pe.IMAGE_FILE_MACHINE_AMD64 || image.Characteristics&pe.IMAGE_FILE_DLL != 0 {
		return nil, 0, errors.New("Windows 更新包中的可执行文件无效")
	}
	return hash.Sum(nil), n, nil
}

// stagedProvider bridges a verified local executable to Wails. Its digest is
// derived only after the complete release ZIP matches GitHub's official digest.
type stagedProvider struct {
	path    string
	release updater.Release
}

func (*stagedProvider) Name() string { return "verified-boltcode-release" }

func (p *stagedProvider) Check(context.Context, updater.CheckRequest) (*updater.Release, error) {
	if p.path == "" {
		return nil, nil
	}
	release := p.release
	return &release, nil
}

func (p *stagedProvider) Download(ctx context.Context, rel *updater.Release, dst io.Writer, progress func(int64, int64)) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	file, err := os.Open(p.path)
	if err != nil {
		return err
	}
	defer file.Close()
	n, err := io.Copy(dst, io.LimitReader(file, rel.Artifact.Size+1))
	if err == nil && n != rel.Artifact.Size {
		return errors.New("暂存的可执行文件大小已变化")
	}
	progress(n, rel.Artifact.Size)
	return err
}
