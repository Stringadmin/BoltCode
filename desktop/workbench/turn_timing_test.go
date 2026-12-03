package workbench

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"reflect"
	"sync/atomic"
	"testing"
	"time"

	"github.com/Stringadmin/BoltCode/internal/agent"
)

func TestTurnTimingSeparatesOutboundModelAndApprovalWait(t *testing.T) {
	folder, root := t.TempDir(), t.TempDir()
	var requests atomic.Int32
	provider := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		if requests.Add(1) == 1 {
			time.Sleep(65 * time.Millisecond)
			toolResponse(w, "timed-command", "run_command", `{"command":"echo local timing fixture"}`)
			return
		}
		time.Sleep(110 * time.Millisecond)
		fmt.Fprint(w, "data: {\"choices\":[{\"delta\":{\"content\":\"Finished\"}}]}\n\n")
		w.(http.Flusher).Flush()
		time.Sleep(90 * time.Millisecond)
		fmt.Fprint(w, "data: [DONE]\n\n")
	}))
	defer provider.Close()
	var service *Service
	var emitted, toolTime Event
	service, err := New(root, func() (string, error) { return folder, nil }, func(event Event) {
		switch event.Kind {
		case "confirm":
			time.Sleep(150 * time.Millisecond)
			service.AnswerApproval(event.Prompt.ID, true)
		case "tool_finished":
			toolTime = event
		case "finished":
			emitted = event
		}
	})
	if err != nil {
		t.Fatal(err)
	}
	if ok, err := service.ChooseRepository(); err != nil || !ok {
		t.Fatalf("open fixture folder: %v", err)
	}
	if err := service.SaveModel("openai", "fixture", provider.URL, ""); err != nil {
		t.Fatal(err)
	}
	chat, err := service.NewChat()
	if err != nil {
		t.Fatal(err)
	}
	if err := service.Send(chat.ID, "Check the workspace timing", "build"); err != nil {
		t.Fatal(err)
	}
	Close(service)
	timing := emitted.Timing
	if emitted.DurationMS == nil || timing == nil || timing.ModelRounds != 2 || timing.ModelMS < 260 ||
		timing.FirstTextMS == nil || *timing.FirstTextMS < 105 || *timing.FirstTextMS >= timing.ModelMS || timing.ApprovalMS < 145 {
		t.Fatalf("unexpected turn timing: %+v", timing)
	}
	if sum := timing.PreparationMS + timing.ModelMS + timing.ToolsMS + timing.ApprovalMS + timing.ContextMS + timing.OtherMS; sum > *emitted.DurationMS || *emitted.DurationMS-sum > 6 {
		t.Fatalf("timing categories = %d, overall = %d", sum, *emitted.DurationMS)
	}
	if toolTime.DurationMS == nil || *toolTime.DurationMS > timing.ToolsMS {
		t.Fatalf("tool time should exclude approval and fit inside tool phase: %+v", toolTime)
	}
	reopened, err := New(root, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer Close(reopened)
	messages := reopened.State().Chats[0].Messages
	if messages[1].Role != "tool" || !reflect.DeepEqual(messages[0].Timing, timing) || !reflect.DeepEqual(messages[1].DurationMS, toolTime.DurationMS) {
		t.Fatalf("saved timing differs from streamed events: %+v", messages)
	}
}

func TestParallelToolTimingsUseBatchWallTime(t *testing.T) {
	var timing timingRecorder
	for _, id := range []string{"first", "second"} {
		timing.observe(agent.Event{Kind: agent.EventToolStarted, ToolID: id})
		if ms := timing.toolDuration(agent.Event{ToolID: id, Duration: 100 * time.Millisecond}); ms != 100 {
			t.Fatalf("parallel tool duration = %d ms", ms)
		}
	}
	timing.observe(agent.Event{Kind: agent.EventToolsTimed, Duration: 110 * time.Millisecond})
	if result := timing.result(110 * time.Millisecond); result.ToolsMS != 110 || result.OtherMS != 0 || result.FirstTextMS != nil {
		t.Fatalf("parallel tool batch timing: %+v", result)
	}
}
