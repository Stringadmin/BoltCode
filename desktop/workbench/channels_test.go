package workbench

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"

	"github.com/Stringadmin/BoltCode/internal/agent"
	"github.com/Stringadmin/BoltCode/internal/keyring"
)

func TestChannelProbeReportsFailureAndRedactsKey(t *testing.T) {
	const key = "fixture-channel-secret"
	for _, scenario := range []struct {
		code int
		kind string
	}{
		{http.StatusUnauthorized, "auth"},
		{http.StatusNotFound, "endpoint"},
		{http.StatusTooManyRequests, "rate_limit"},
		{http.StatusBadGateway, "provider"},
		{http.StatusOK, ""},
	} {
		t.Run(fmt.Sprint(scenario.code), func(t *testing.T) {
			provider := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if scenario.code != http.StatusOK {
					http.Error(w, "Rejected "+r.Header.Get("Authorization"), scenario.code)
					return
				}
				w.Header().Set("Content-Type", "text/event-stream")
				fmt.Fprint(w, "data: {\"choices\":[{\"delta\":{\"content\":\"OK\"}}]}\n\ndata: [DONE]\n\n")
			}))
			defer provider.Close()
			service, err := New(t.TempDir(), nil, nil)
			if err != nil {
				t.Fatal(err)
			}
			defer Close(service)
			channel, err := service.SaveModelChannel("", "Fixture", "openai", provider.URL, key)
			if err != nil {
				t.Fatal(err)
			}
			before, err := os.ReadFile(service.modelPath())
			if err != nil {
				t.Fatal(err)
			}
			probe, err := service.ProbeChannelModel(channel.ID, "fixture")
			if err != nil || probe.Kind != scenario.kind || strings.Contains(probe.Detail, key) {
				t.Fatalf("unexpected result kind %q or unredacted diagnostic: %v", probe.Kind, err)
			}
			if scenario.kind != "" && !strings.Contains(probe.Detail, fmt.Sprintf("API %d", scenario.code)) {
				t.Fatal("probe lost the provider status code")
			}
			after, err := os.ReadFile(service.modelPath())
			if err != nil || !bytes.Equal(before, after) {
				t.Fatal("testing the connection changed the saved configuration")
			}
		})
	}
}

func TestModelChannelsMigrateAndShareCredentials(t *testing.T) {
	root := t.TempDir()
	service, err := New(root, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	const endpoint = "https://example.invalid/v1"
	record := func(id, key string, effort agent.ReasoningEffort) savedModel {
		t.Helper()
		wrapped, err := keyring.Wrap(key)
		if err != nil {
			t.Fatal(err)
		}
		return savedModel{Model: Model{ID: id, Label: id, Name: id, Provider: "openai", BaseURL: endpoint, ReasoningEffort: effort}, Key: wrapped}
	}
	legacy := modelStore{Active: "second", Profiles: []savedModel{
		record("first", "old-channel-key", agent.ReasoningHigh),
		record("second", "old-channel-key", agent.ReasoningXHigh),
		record("separate", "different-key", agent.ReasoningLow),
	}}
	legacy.Profiles[1].ContextWindow = 256_000
	raw, err := json.Marshal(legacy)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(service.modelPath(), raw, 0o600); err != nil {
		t.Fatal(err)
	}
	state := service.State()
	if len(state.ModelChannels) != 2 || len(state.Models) != 3 || state.Models[0].ChannelID != state.Models[1].ChannelID ||
		state.Models[2].ChannelID == state.Models[1].ChannelID || state.Model.ID != "second" ||
		state.Model.ReasoningEffort != agent.ReasoningXHigh || state.Model.ContextWindow != 256_000 {
		t.Fatalf("incorrect migration: channels=%+v, models=%+v, active=%+v", state.ModelChannels, state.Models, state.Model)
	}
	sharedID := state.Model.ChannelID
	added, err := service.SaveChannelModel(sharedID, "", "Added model", "third-model", "medium")
	if err != nil || added.ChannelID != sharedID || added.ReasoningEffort != agent.ReasoningMedium {
		t.Fatalf("add model to shared channel: %+v, %v", added, err)
	}
	if _, err := service.SaveModelChannel(sharedID, "RightCode", "openai", endpoint, "rotated-channel-key"); err != nil {
		t.Fatal(err)
	}
	reopened, err := New(root, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	for _, expected := range []struct{ id, key string }{
		{"first", "rotated-channel-key"}, {"second", "rotated-channel-key"},
		{added.ID, "rotated-channel-key"}, {"separate", "different-key"},
	} {
		if err := reopened.SelectModel(expected.id); err != nil {
			t.Fatal(err)
		}
		config, err := reopened.agentConfig()
		if err != nil || config.APIKey != expected.key || config.BaseURL != endpoint {
			t.Fatalf("model %s did not use its channel credentials: %v", expected.id, err)
		}
	}
	if _, err := reopened.SaveModelChannel(sharedID, "Wrong address", "openai", "https://another.invalid/v1", ""); err == nil {
		t.Fatal("stored channel credential was reused with a different endpoint")
	}
	raw, err = os.ReadFile(service.modelPath())
	if err != nil || strings.Contains(string(raw), "rotated-channel-key") || strings.Count(string(raw), "\"key\":") != 2 {
		t.Fatal("profile storage did not keep one wrapped key per channel")
	}
}

func TestChannelModelContextWindow(t *testing.T) {
	t.Setenv("BOLTCODE_CONTEXT_WINDOW", "128000")
	root := t.TempDir()
	service, err := New(root, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	channel, err := service.SaveModelChannel("", "Local", "openai", "http://localhost:8080/v1", "")
	if err != nil {
		t.Fatal(err)
	}
	first, err := service.SaveChannelModelWithContext(channel.ID, "", "First", "first", "auto", "256k")
	if err != nil || first.ContextWindow != 256_000 {
		t.Fatalf("save context window: %d, %v", first.ContextWindow, err)
	}
	second, err := service.SaveChannelModelWithContext(channel.ID, "", "Second", "second", "auto", "1m")
	if err != nil || second.ContextWindow != 1_000_000 {
		t.Fatalf("save second context window: %d, %v", second.ContextWindow, err)
	}
	if _, err := service.SaveChannelModelWithContext(channel.ID, first.ID, "First", "first", "auto", "invalid"); err == nil {
		t.Fatal("invalid context window was accepted")
	}
	if _, err := service.SaveChannelModel(channel.ID, first.ID, "Renamed", "first", "auto"); err != nil {
		t.Fatal(err)
	}
	reopened, err := New(root, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	checkWindow := func(id string, configured, effective int) {
		t.Helper()
		if err := reopened.SelectModel(id); err != nil {
			t.Fatal(err)
		}
		if got := reopened.State().Model.ContextWindow; got != configured {
			t.Fatalf("model %s context window in state = %d, want %d", id, got, configured)
		}
		config, err := reopened.agentConfig()
		if err != nil {
			t.Fatal(err)
		}
		if got := (&agent.Agent{Config: *config}).ContextWindow(); got != effective {
			t.Fatalf("model %s agent context window = %d, want %d", id, got, effective)
		}
	}
	checkWindow(second.ID, 1_000_000, 1_000_000)
	checkWindow(first.ID, 256_000, 256_000)
	if _, err := reopened.SaveChannelModelWithContext(channel.ID, first.ID, "Renamed", "first", "auto", ""); err != nil {
		t.Fatal(err)
	}
	checkWindow(first.ID, 0, 128_000)
}
