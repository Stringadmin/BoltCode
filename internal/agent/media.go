package agent

import (
	"net/url"
	"strings"
)

// MediaPart belongs to the active request and is deliberately excluded from the saved transcript.
type MediaPart struct {
	Kind, MIME, Name, Base64 string
}

func SupportsInputMedia(config Config, kind string) bool {
	if kind == "image" {
		return true
	}
	endpoint, _ := url.Parse(providerURL(config))
	host := ""
	if endpoint != nil {
		host = strings.ToLower(endpoint.Hostname())
	}
	if kind == "pdf" {
		return isAnthropicProvider(config) || isResponsesProvider(config) || config.Provider == "openrouter" || host == "api.openai.com"
	}
	if kind == "video" {
		return !isAnthropicProvider(config) && !isResponsesProvider(config) &&
			(config.Provider == "openrouter" || host == "openrouter.ai" || strings.HasSuffix(host, ".aliyuncs.com"))
	}
	return false
}

func mediaBlocks(protocol, text string, attachments []MediaPart) []map[string]any {
	textType := "text"
	if protocol == "responses" {
		textType = "input_text"
	}
	parts := []map[string]any{{"type": textType, "text": text}}
	for _, item := range attachments {
		dataURL := "data:" + item.MIME + ";base64," + item.Base64
		var part map[string]any
		switch protocol {
		case "responses":
			if item.Kind == "image" {
				part = map[string]any{"type": "input_image", "image_url": dataURL, "detail": "auto"}
			} else if item.Kind == "pdf" {
				part = map[string]any{"type": "input_file", "filename": item.Name, "file_data": dataURL}
			}
		case "anthropic":
			kind := item.Kind
			if kind == "pdf" {
				kind = "document"
			}
			if kind == "image" || kind == "document" {
				part = map[string]any{"type": kind, "source": map[string]string{"type": "base64", "media_type": item.MIME, "data": item.Base64}}
			}
		default:
			switch item.Kind {
			case "image", "video":
				kind := item.Kind + "_url"
				part = map[string]any{"type": kind, kind: map[string]string{"url": dataURL}}
			case "pdf":
				part = map[string]any{"type": "file", "file": map[string]string{"filename": item.Name, "file_data": dataURL}}
			}
		}
		if part != nil {
			parts = append(parts, part)
		}
	}
	return parts
}
