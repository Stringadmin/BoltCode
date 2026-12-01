package workbench

import (
	"bytes"
	"encoding/base64"
	"errors"
	"image/jpeg"
	"os"
	"path/filepath"

	"github.com/Stringadmin/BoltCode/internal/fio"
	"github.com/Stringadmin/BoltCode/internal/idgen"
)

func validBrowserResult(r BrowserCheckResult, count int) bool {
	if len(r.Steps) > count+1 {
		return false
	}
	for i, step := range r.Steps {
		if step.Status == "passed" {
			continue
		}
		if i != len(r.Steps)-1 || step.Status != r.Status || (step.Status != "failed" && step.Status != "error") {
			return false
		}
	}
	switch r.Status {
	case "passed":
		return len(r.Steps) == count+1
	case "failed":
		return len(r.Steps) >= 2 && r.Steps[len(r.Steps)-1].Status == "failed"
	case "error":
		return r.Error != "" || len(r.Steps) > 0 && r.Steps[len(r.Steps)-1].Status == "error"
	}
	return false
}

func (s *Service) browserImageDir(chatID string) string {
	return filepath.Join(s.root, "browser-evidence", chatID)
}

func (s *Service) storeBrowserScreenshot(chatID, encoded string) (string, error) {
	const limit = 128 << 10
	if !idgen.Validate(chatID) || len(encoded) > base64.StdEncoding.EncodedLen(limit) {
		return "", errors.New("截图无效")
	}
	data, err := base64.StdEncoding.DecodeString(encoded)
	if err != nil || len(data) > limit {
		return "", errors.New("截图无效")
	}
	config, err := jpeg.DecodeConfig(bytes.NewReader(data))
	if err != nil || config.Width < 1 || config.Width > 2048 || config.Height < 1 || config.Height > 1536 {
		return "", errors.New("截图尺寸无效")
	}
	id := idgen.New("img")
	if err := fio.WriteFileAtomic(filepath.Join(s.browserImageDir(chatID), id+".jpg"), data, 0600); err != nil {
		return "", err
	}
	return id, nil
}

func (s *Service) removeBrowserScreenshot(chatID, id string) {
	if idgen.Validate(chatID) && idgen.Validate(id) {
		_ = os.Remove(filepath.Join(s.browserImageDir(chatID), id+".jpg"))
	}
}

// BrowserScreenshot reads only evidence currently attached to this check.
func (s *Service) BrowserScreenshot(chatID, checkID, imageID string) (string, error) {
	if !idgen.Validate(chatID) || !idgen.Validate(imageID) {
		return "", errors.New("截图编号无效")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	thread, err := s.chat(chatID)
	if err != nil {
		return "", err
	}
	index := findBrowserCheck(thread, checkID)
	if index < 0 {
		return "", errors.New("找不到网页验收")
	}
	check := thread.Messages[index].BrowserCheck
	if check.First.Screenshot != imageID && (check.Latest == nil || check.Latest.Screenshot != imageID) {
		return "", errors.New("截图已更新")
	}
	data, err := os.ReadFile(filepath.Join(s.browserImageDir(chatID), imageID+".jpg"))
	if err != nil {
		return "", errors.New("本地截图不可用")
	}
	return "data:image/jpeg;base64," + base64.StdEncoding.EncodeToString(data), nil
}
