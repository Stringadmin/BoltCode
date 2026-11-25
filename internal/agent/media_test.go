package agent

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestMediaProtocolPayloads(t *testing.T) {
	messages := []Message{{Role: "user", Content: "Inspect", Media: []MediaPart{
		{Kind: "image", MIME: "image/png", Name: "picture.png", Base64: "fixture-image"},
		{Kind: "pdf", MIME: "application/pdf", Name: "report.pdf", Base64: "fixture-pdf"},
	}}}
	for _, test := range []struct{ provider, image, document string }{
		{"openai", `"image_url"`, `"type":"file"`},
		{"responses", `"type":"input_image"`, `"type":"input_file"`},
		{"anthropic", `"type":"image"`, `"type":"document"`},
	} {
		payload := string(buildPayloadWithTools(Config{Provider: test.provider}, "System", messages, nil))
		for _, want := range []string{test.image, test.document, "fixture-image", "fixture-pdf"} {
			if !strings.Contains(payload, want) {
				t.Errorf("%s is missing %s", test.provider, want)
			}
		}
	}
	stored, err := json.Marshal(messages)
	if err != nil || strings.Contains(string(stored), "fixture-image") || strings.Contains(string(stored), "fixture-pdf") {
		t.Fatalf("persisted transcript includes media: %s (%v)", stored, err)
	}
}
