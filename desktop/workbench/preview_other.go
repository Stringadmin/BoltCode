//go:build !windows

package workbench

import (
	"errors"
	"io"
)

const managedPreviewAvailable = false

type previewProcess struct{}

func launchPreview(string, string, []string, io.Writer) (*previewProcess, error) {
	return nil, errors.New("当前平台不支持托管预览")
}
func (*previewProcess) stop()                          {}
func (*previewProcess) wait() error                    { return nil }
func (*previewProcess) ownsListener(int) (bool, error) { return false, nil }
