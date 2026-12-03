package workbench

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"fmt"
	"image"
	"image/png"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
)

func TestAttachmentsReachModelAndKeepOnlyMetadata(t *testing.T) {
	folder, root := t.TempDir(), t.TempDir()
	office := func(name, entry, contents string) string {
		t.Helper()
		path := filepath.Join(folder, name)
		file, err := os.Create(path)
		if err != nil {
			t.Fatal(err)
		}
		archive := zip.NewWriter(file)
		part, err := archive.Create(entry)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := part.Write([]byte(contents)); err != nil {
			t.Fatal(err)
		}
		if err := archive.Close(); err != nil {
			t.Fatal(err)
		}
		if err := file.Close(); err != nil {
			t.Fatal(err)
		}
		return path
	}
	doc := office("说明.docx", "word/document.xml", `<document><body><p><r><t>方案说明</t></r></p></body></document>`)
	sheet := office("单据.xlsx", "xl/worksheets/sheet1.xml", `<worksheet><sheetData><row><c r="A1" t="inlineStr"><is><t>产品</t></is></c><c r="B1"><v>42</v></c></row></sheetData></worksheet>`)
	var picture bytes.Buffer
	if err := png.Encode(&picture, image.NewRGBA(image.Rect(0, 0, 2, 2))); err != nil {
		t.Fatal(err)
	}
	writeReplayFile(t, folder, "图.png", picture.Bytes())
	writeReplayFile(t, folder, "视频.mp4", append([]byte{0, 0, 0, 20}, []byte("ftypmp42fixture")...))
	var requests atomic.Int32
	provider := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body struct {
			Messages []struct {
				Role    string
				Content json.RawMessage
			}
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			t.Error(err)
		}
		payload := ""
		for _, message := range body.Messages {
			if message.Role == "user" {
				payload += string(message.Content)
			}
		}
		if requests.Add(1) == 1 {
			for _, want := range []string{"方案说明", "产品", "B1=", "42", `"image_url"`, "data:image/png;base64,", `"video_url"`, "data:video/mp4;base64,"} {
				if !strings.Contains(payload, want) {
					t.Errorf("request lacks %q", want)
				}
			}
		} else if strings.Contains(payload, "data:image/") || strings.Contains(payload, "data:video/") {
			t.Error("media leaked into the next turn")
		}
		w.Header().Set("Content-Type", "text/event-stream")
		fmt.Fprint(w, "data: {\"choices\":[{\"delta\":{\"content\":\"OK\"}}]}\n\ndata: [DONE]\n\n")
	}))
	defer provider.Close()
	s, err := New(root, func() (string, error) { return folder, nil }, nil)
	if err != nil {
		t.Fatal(err)
	}
	ConfigureAttachmentPicker(s, func() ([]string, error) {
		return []string{doc, sheet, filepath.Join(folder, "图.png"), filepath.Join(folder, "视频.mp4")}, nil
	})
	items, err := s.PickAttachments(4, attachmentBudget)
	if err != nil || len(items) != 4 {
		t.Fatalf("picker: %v, %v", items, err)
	}
	if _, err := s.ChooseRepository(); err != nil {
		t.Fatal(err)
	}
	chat, err := s.NewChat()
	if err != nil {
		t.Fatal(err)
	}
	s, err = New(root, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	if err := s.SaveModel("openai", "fixture", provider.URL, ""); err != nil {
		t.Fatal(err)
	}
	var ids []string
	for _, item := range items {
		ids = append(ids, item.ID)
	}
	if err := s.SendQueuedAttachments(chat.ID, "查看附件", "ask", nil, "fixture", ids); err == nil || requests.Load() != 0 {
		t.Fatal("unsupported video must be rejected before sending")
	}
	if err := s.SaveModel("openrouter", "fixture", provider.URL, ""); err != nil {
		t.Fatal(err)
	}
	if err := s.SendQueuedAttachments(chat.ID, "查看附件", "ask", nil, "fixture", ids); err != nil {
		t.Fatal(err)
	}
	if len(s.State().Chats[0].Messages[0].Attachments) != 4 {
		t.Fatal("attachment names missing from history")
	}
	for _, id := range ids {
		if _, err := os.Stat(s.attachmentPath(id)); !os.IsNotExist(err) {
			t.Fatalf("accepted attachment not discarded: %v", err)
		}
	}
	if err := s.Send(chat.ID, "继续讨论", "ask"); err != nil {
		t.Fatal(err)
	}
}

func TestResumeRetainsMediaAfterProviderFailure(t *testing.T) {
	for _, afterTool := range []bool{false, true} {
		t.Run(fmt.Sprintf("after_tool_%t", afterTool), func(t *testing.T) {
			folder, root := t.TempDir(), t.TempDir()
			var picture bytes.Buffer
			if err := png.Encode(&picture, image.NewRGBA(image.Rect(0, 0, 2, 2))); err != nil {
				t.Fatal(err)
			}
			writeReplayFile(t, folder, "diagram.png", picture.Bytes())
			writeReplayFile(t, folder, "marker.txt", []byte("previous tool evidence"))
			var calls atomic.Int32
			var resumed atomic.Bool
			provider := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				var request struct {
					Messages []struct {
						Role    string
						Content json.RawMessage
					}
				}
				if err := json.NewDecoder(r.Body).Decode(&request); err != nil || len(request.Messages) == 0 {
					t.Errorf("invalid request: %v", err)
					http.Error(w, "invalid request", http.StatusBadRequest)
					return
				}
				call := calls.Add(1)
				if !resumed.Load() && !(afterTool && call == 1) {
					http.Error(w, "fixture provider offline", http.StatusServiceUnavailable)
					return
				}
				latest := string(request.Messages[len(request.Messages)-1].Content)
				if !strings.Contains(latest, "data:image/png;base64,") {
					t.Error("image missing on the active user request")
				}
				w.Header().Set("Content-Type", "text/event-stream")
				if !resumed.Load() {
					toolResponse(w, "already_read", "read_file", `{"path":"marker.txt"}`)
					return
				}
				if !strings.Contains(latest, "original diagram task") {
					t.Error("continuation omitted original task")
				}
				if afterTool {
					var previousResult bool
					for _, message := range request.Messages {
						previousResult = previousResult || message.Role == "tool" && strings.Contains(string(message.Content), "previous tool evidence")
					}
					if !previousResult {
						t.Error("continuation omitted the completed tool result")
					}
				}
				fmt.Fprint(w, "data: {\"choices\":[{\"delta\":{\"content\":\"Resumed\"}}]}\n\ndata: [DONE]\n\n")
			}))
			defer provider.Close()
			s, err := New(root, func() (string, error) { return folder, nil }, nil)
			if err != nil {
				t.Fatal(err)
			}
			if opened, err := s.ChooseRepository(); err != nil || !opened {
				t.Fatalf("open workspace: %v", err)
			}
			if err := s.SaveModel("openai", "fixture", provider.URL, ""); err != nil {
				t.Fatal(err)
			}
			ConfigureAttachmentPicker(s, func() ([]string, error) { return []string{filepath.Join(folder, "diagram.png")}, nil })
			picked, err := s.PickAttachments(4, attachmentBudget)
			if err != nil || len(picked) != 1 {
				t.Fatalf("pick: %v %v", picked, err)
			}
			chat, err := s.NewChat()
			if err != nil {
				t.Fatal(err)
			}
			id := picked[0].ID
			if err := s.SendQueuedAttachments(chat.ID, "original diagram task", "ask", nil, "initial", []string{id}); err == nil {
				t.Fatal("expected model failure")
			}
			if err := s.DiscardAttachment(id); err != nil {
				t.Fatal(err)
			}
			Close(s)
			reopened, err := New(root, nil, nil)
			if err != nil {
				t.Fatal(err)
			}
			defer Close(reopened)
			if state := reopened.State().Chats[0]; state.RunState != "failed" || state.ResumeAttachments != 1 {
				t.Fatalf("pending attachment not restored: %+v", state)
			}
			resumed.Store(true)
			if err := reopened.ResumeTask(chat.ID, "ask"); err != nil {
				t.Fatal(err)
			}
			if _, err := os.Stat(reopened.attachmentPath(id)); !os.IsNotExist(err) {
				t.Fatalf("completed turn kept its attachment cache: %v", err)
			}
			if state := reopened.State().Chats[0]; state.RunState != "done" || len(state.Messages[0].Attachments) != 1 || state.ResumeAttachments != 0 {
				t.Fatalf("verification after resume: %+v", state)
			}
		})
	}
}
