package agent

import (
	"bytes"
	"path/filepath"

	"fmt"
	"github.com/Stringadmin/BoltCode/internal/fio"
	"strings"
)

func normalizeNewlines(text string) string {
	return strings.ReplaceAll(text, "\r\n", "\n")
}

// sourceOffset maps a normalized byte offset back to the original file.
func sourceOffset(source string, offset int) int {
	pos := 0
	for range offset {
		if source[pos] == '\r' && pos+1 < len(source) && source[pos+1] == '\n' {
			pos++
		}
		pos++
	}
	return pos
}

func localNewline(source string, at int) string {
	index := strings.IndexByte(source[at:], '\n')
	if index < 0 {
		index = strings.LastIndexByte(source[:at], '\n')
	} else {
		index += at
	}
	if index > 0 && source[index-1] == '\r' {
		return "\r\n"
	}
	return "\n"
}

type sourceEdit struct {
	start, end  int
	replacement string
}

// Match exactly apart from CRLF. Check normalized uniqueness even if one
// match happened to use the spelling the model sent.
func findSourceEdit(source, old, replacement string) (sourceEdit, error) {
	old = normalizeNewlines(old)
	if old == "" {
		return sourceEdit{}, fmt.Errorf("old_string must not be empty")
	}
	text := normalizeNewlines(source)
	offset := strings.Index(text, old)
	if offset < 0 {
		return sourceEdit{}, fmt.Errorf("old_string not found")
	}
	if strings.Contains(text[offset+1:], old) {
		return sourceEdit{}, fmt.Errorf("old_string matches multiple locations; include more context to make it unique")
	}
	start, end := offset, offset+len(old)
	if len(text) != len(source) {
		start, end = sourceOffset(source, start), sourceOffset(source, end)
	}
	return sourceEdit{start, end, strings.ReplaceAll(normalizeNewlines(replacement), "\n", localNewline(source, start))}, nil
}

// Save only against the bytes we inspected. On disk, replace the source
// atomically so a failed write cannot leave a truncated file.
func (a *Agent) saveSourceEdit(full string, before []byte, after string) error {
	current, err := a.fileSystem().ReadFile(full)
	if err != nil {
		return err
	}
	if !bytes.Equal(before, current) {
		return fmt.Errorf("source changed during edit; read it again")
	}
	if string(before) == after {
		return nil
	}
	if a.FS != nil {
		return a.FS.WriteFile(full, []byte(after), 0o644)
	}
	if _, err := safeJoin(a.Workdir, full); err != nil {
		return err
	}
	destination, err := filepath.EvalSymlinks(full)
	if err != nil {
		return err
	}
	info, err := a.fileSystem().Stat(destination)
	if err != nil {
		return err
	}
	return fio.WriteFileAtomic(destination, []byte(after), info.Mode().Perm())
}
