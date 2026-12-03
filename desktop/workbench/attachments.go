package workbench

import (
	"archive/zip"
	"bytes"
	"encoding/base64"
	"encoding/json"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/Stringadmin/BoltCode/internal/agent"
	"github.com/Stringadmin/BoltCode/internal/fio"
	"github.com/Stringadmin/BoltCode/internal/idgen"
)

const attachmentBudget = 20 << 20
const attachmentTextLimit = 48 << 10

type Attachment struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	Kind string `json:"kind"`
	Size int    `json:"size"`
}

type storedAttachment struct {
	Attachment
	MIME string `json:"mime"`
	Data string `json:"data"`
}

func ConfigureAttachmentPicker(s *Service, picker func() ([]string, error)) {
	s.chooseAttachments = picker
}

func (s *Service) attachmentPath(id string) string {
	return filepath.Join(s.root, "attachments", id+".json")
}

func (s *Service) PickAttachments(remaining int, remainingBytes int) ([]Attachment, error) {
	if s.chooseAttachments == nil {
		return nil, errors.New("附件选择不可用")
	}
	if remaining < 1 || remaining > 4 || remainingBytes < 1 || remainingBytes > attachmentBudget {
		return nil, errors.New("一条消息最多添加 4 个附件，合计 20 MB")
	}
	paths, err := s.chooseAttachments()
	if err != nil || len(paths) == 0 {
		return []Attachment{}, err
	}
	if len(paths) > remaining {
		return nil, errors.New("一条消息最多添加 4 个附件")
	}
	created := make([]Attachment, 0, len(paths))
	complete := false
	defer func() {
		if !complete {
			for _, item := range created {
				_ = os.Remove(s.attachmentPath(item.ID))
			}
		}
	}()
	for _, path := range paths {
		file, err := os.Open(path)
		if err != nil {
			return nil, err
		}
		info, err := file.Stat()
		if err != nil || !info.Mode().IsRegular() || info.Size() <= 0 || info.Size() > int64(remainingBytes) {
			file.Close()
			return nil, errors.New("请添加非空的普通文件，且附件合计不超过 20 MB")
		}
		data, err := io.ReadAll(io.LimitReader(file, int64(remainingBytes)+1))
		file.Close()
		if err != nil || len(data) == 0 || len(data) > remainingBytes {
			return nil, errors.New("无法读取选中的附件或附件超过 20 MB")
		}
		name := filepath.Base(path)
		kind, mime := attachmentKind(name, data)
		if kind == "" {
			return nil, fmt.Errorf("不支持此文件格式：%s", name)
		}
		item := Attachment{ID: idgen.New("att"), Name: name, Kind: kind, Size: len(data)}
		raw, err := json.Marshal(storedAttachment{Attachment: item, MIME: mime, Data: base64.StdEncoding.EncodeToString(data)})
		if err != nil {
			return nil, err
		}
		if err := fio.WriteFileAtomic(s.attachmentPath(item.ID), raw, 0o600); err != nil {
			return nil, err
		}
		created = append(created, item)
		remainingBytes -= len(data)
	}
	complete = true
	return created, nil
}

func attachmentKind(name string, data []byte) (string, string) {
	ext := strings.ToLower(filepath.Ext(name))
	if mime := http.DetectContentType(data); strings.HasPrefix(mime, "image/") &&
		slices.Contains([]string{".png", ".jpg", ".jpeg", ".webp", ".gif"}, ext) &&
		slices.Contains([]string{"image/png", "image/jpeg", "image/webp", "image/gif"}, mime) {
		return "image", mime
	}
	switch ext {
	case ".pdf":
		if bytes.HasPrefix(data, []byte("%PDF-")) {
			return "pdf", "application/pdf"
		}
	case ".mp4":
		if len(data) >= 12 && bytes.Equal(data[4:8], []byte("ftyp")) {
			return "video", "video/mp4"
		}
	case ".docx", ".xlsx":
		if bytes.HasPrefix(data, []byte{'P', 'K', 3, 4}) {
			return ext[1:], ""
		}
	case ".txt", ".md", ".csv", ".tsv", ".json":
		if utf8.Valid(data) && !bytes.ContainsRune(data, 0) {
			return "text", ""
		}
	}
	return "", ""
}

func (s *Service) DiscardAttachment(id string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.attachmentInUse(id) {
		return nil
	}
	return s.discardAttachment(id)
}

func (s *Service) attachmentInUse(id string) bool {
	return slices.ContainsFunc(s.data.Chats, func(chat storedChat) bool { return slices.Contains(chat.PendingAttachmentIDs, id) })
}

func (s *Service) discardAttachments(ids []string) {
	for _, id := range ids {
		_ = s.discardAttachment(id)
	}
}

func (s *Service) discardAttachment(id string) error {
	if !idgen.Validate(id) || !strings.HasPrefix(id, "att_") {
		return errors.New("附件编号无效")
	}
	err := os.Remove(s.attachmentPath(id))
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	return err
}

func (s *Service) prepareAttachments(ids []string, config agent.Config) ([]Attachment, []agent.MediaPart, string, error) {
	if len(ids) > 4 {
		return nil, nil, "", errors.New("一条消息最多添加 4 个附件")
	}
	var items []Attachment
	var media []agent.MediaPart
	var context strings.Builder
	var size int
	seen := make(map[string]bool, len(ids))
	for _, id := range ids {
		if !idgen.Validate(id) || !strings.HasPrefix(id, "att_") || seen[id] {
			return nil, nil, "", errors.New("附件编号无效")
		}
		seen[id] = true
		raw, err := os.ReadFile(s.attachmentPath(id))
		if err != nil {
			return nil, nil, "", errors.New("附件已移除，请重新添加")
		}
		var item storedAttachment
		if err := json.Unmarshal(raw, &item); err != nil || item.ID != id || item.Size < 1 || item.Size > attachmentBudget {
			return nil, nil, "", errors.New("附件无法读取，请重新添加")
		}
		data, err := base64.StdEncoding.DecodeString(item.Data)
		kind, mime := attachmentKind(item.Name, data)
		if err != nil || len(data) != item.Size || kind == "" || kind != item.Kind || mime != item.MIME {
			return nil, nil, "", errors.New("附件内容已变化，请重新添加")
		}
		size += len(data)
		if size > attachmentBudget {
			return nil, nil, "", errors.New("附件合计不能超过 20 MB")
		}
		items = append(items, item.Attachment)
		if item.MIME != "" {
			if !agent.SupportsInputMedia(config, item.Kind) {
				return nil, nil, "", fmt.Errorf("当前 API 渠道无法直接发送 %s，请切换到支持此格式的模型渠道", item.Name)
			}
			media = append(media, agent.MediaPart{Kind: item.Kind, MIME: item.MIME, Name: item.Name, Base64: item.Data})
			continue
		}
		content, err := attachmentText(item.Kind, data)
		if err != nil {
			return nil, nil, "", fmt.Errorf("读取附件 %s：%w", item.Name, err)
		}
		quota := attachmentTextLimit / len(ids)
		if len(content) > quota {
			content = strings.ToValidUTF8(content[:quota], "") + "\n[附件文本已截断]"
		}
		fmt.Fprintf(&context, "\n\n## Attached file %q\n%s", item.Name, content)
	}
	if len(media) > 0 {
		context.WriteString("\n\nAttached media in order:")
		for _, part := range media {
			fmt.Fprintf(&context, "\n- %q", part.Name)
		}
	}
	return items, media, context.String(), nil
}

func attachmentText(kind string, data []byte) (string, error) {
	if kind == "text" {
		return strings.TrimPrefix(string(data), "\ufeff"), nil
	}
	book, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		return "", err
	}
	load := func(name string) ([]byte, error) {
		file, err := book.Open(name)
		if err != nil {
			return nil, err
		}
		defer file.Close()
		const limit = 4 << 20
		bytes, err := io.ReadAll(io.LimitReader(file, limit+1))
		if len(bytes) > limit {
			return nil, errors.New("文档内容超过解析上限")
		}
		return bytes, err
	}
	if kind == "docx" {
		raw, err := load("word/document.xml")
		if err != nil {
			return "", err
		}
		var output strings.Builder
		doc := xml.NewDecoder(bytes.NewReader(raw))
		for output.Len() < attachmentTextLimit {
			token, err := doc.Token()
			if errors.Is(err, io.EOF) {
				break
			}
			if err != nil {
				return "", err
			}
			switch tag := token.(type) {
			case xml.StartElement:
				if tag.Name.Local == "t" {
					var text string
					if err := doc.DecodeElement(&text, &tag); err != nil {
						return "", err
					}
					output.WriteString(text)
				}
			case xml.EndElement:
				if tag.Name.Local == "p" {
					output.WriteByte('\n')
				}
			}
		}
		if output.Len() == 0 {
			return "", errors.New("文档中没有可读文本")
		}
		return output.String(), nil
	}
	return spreadsheetText(book, load)
}

type officeText struct {
	Text string `xml:"t"`
	Runs []struct {
		Text string `xml:"t"`
	} `xml:"r"`
}

func (text officeText) value() string {
	var output strings.Builder
	output.WriteString(text.Text)
	for _, run := range text.Runs {
		output.WriteString(run.Text)
	}
	return output.String()
}

func spreadsheetText(book *zip.Reader, load func(string) ([]byte, error)) (string, error) {
	var shared struct {
		Strings []officeText `xml:"si"`
	}
	if data, err := load("xl/sharedStrings.xml"); err == nil {
		if err := xml.Unmarshal(data, &shared); err != nil {
			return "", err
		}
	} else if !errors.Is(err, os.ErrNotExist) {
		return "", err
	}
	var pages []string
	for _, file := range book.File {
		if strings.HasPrefix(file.Name, "xl/worksheets/sheet") && strings.HasSuffix(file.Name, ".xml") && filepath.Base(file.Name) == strings.TrimPrefix(file.Name, "xl/worksheets/") {
			pages = append(pages, file.Name)
		}
	}
	if len(pages) == 0 {
		return "", errors.New("表格中没有可读工作表")
	}
	slices.Sort(pages)
	var output strings.Builder
	for _, page := range pages[:min(12, len(pages))] {
		data, err := load(page)
		if err != nil {
			return "", err
		}
		var sheet struct {
			Rows []struct {
				Cells []struct {
					Ref    string     `xml:"r,attr"`
					Type   string     `xml:"t,attr"`
					Value  string     `xml:"v"`
					Inline officeText `xml:"is"`
				} `xml:"c"`
			} `xml:"sheetData>row"`
		}
		if err := xml.Unmarshal(data, &sheet); err != nil {
			return "", err
		}
		fmt.Fprintf(&output, "[%s]\n", strings.TrimSuffix(filepath.Base(page), ".xml"))
		for _, row := range sheet.Rows[:min(500, len(sheet.Rows))] {
			for _, cell := range row.Cells {
				value := cell.Value
				if cell.Type == "inlineStr" {
					value = cell.Inline.value()
				}
				if cell.Type == "s" {
					if index, err := strconv.Atoi(value); err == nil && index >= 0 && index < len(shared.Strings) {
						value = shared.Strings[index].value()
					}
				}
				if value != "" {
					fmt.Fprintf(&output, "%s=%q\t", cell.Ref, value)
				}
				if output.Len() >= attachmentTextLimit {
					return output.String(), nil
				}
			}
			output.WriteByte('\n')
		}
		if len(sheet.Rows) > 500 {
			output.WriteString("[其余行已省略]\n")
		}
	}
	if len(pages) > 12 {
		output.WriteString("[其余工作表已省略]\n")
	}
	return output.String(), nil
}
