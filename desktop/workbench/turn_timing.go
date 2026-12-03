package workbench

import (
	"strings"
	"time"

	"github.com/Stringadmin/BoltCode/internal/agent"
)

type TurnTiming struct {
	PreparationMS int64  `json:"preparationMs"`
	ModelMS       int64  `json:"modelMs"`
	FirstTextMS   *int64 `json:"firstTextMs,omitempty"`
	ModelRounds   int    `json:"modelRounds"`
	ToolsMS       int64  `json:"toolsMs"`
	ApprovalMS    int64  `json:"approvalMs,omitempty"`
	ContextMS     int64  `json:"contextMs,omitempty"`
	OtherMS       int64  `json:"otherMs,omitempty"`
}

type timingRecorder struct {
	preparation     time.Duration
	modelStarted    time.Time
	firstText       *int64
	modelRounds     int
	model           time.Duration
	tools           time.Duration
	context         time.Duration
	approval        time.Duration
	approvalAtStart map[string]time.Duration
}

// These events run on the turn goroutine, including the bookkeeping for a
// parallel read batch. Approval waits also return on that goroutine.
func (timing *timingRecorder) observe(event agent.Event) {
	switch event.Kind {
	case agent.EventModelStarted:
		timing.modelStarted = time.Now()
	case agent.EventTextDelta:
		if timing.firstText == nil && !timing.modelStarted.IsZero() && strings.TrimSpace(event.Result) != "" {
			ms := time.Since(timing.modelStarted).Milliseconds()
			timing.firstText = &ms
		}
	case agent.EventModelFinished:
		timing.modelStarted = time.Time{}
		timing.modelRounds++
		timing.model += event.Duration
	case agent.EventContextTimed:
		timing.context += event.Duration
	case agent.EventToolsTimed:
		// A parallel batch contributes wall time once, even when several of its
		// individual tool durations overlap.
		timing.tools += event.Duration
	case agent.EventToolStarted:
		if timing.approvalAtStart == nil {
			timing.approvalAtStart = make(map[string]time.Duration)
		}
		timing.approvalAtStart[event.ToolID] = timing.approval
	}
}

func (timing *timingRecorder) toolDuration(event agent.Event) int64 {
	wait := time.Duration(0)
	if previous, ok := timing.approvalAtStart[event.ToolID]; ok {
		wait = timing.approval - previous
		delete(timing.approvalAtStart, event.ToolID)
	}
	return max(0, event.Duration-wait).Milliseconds()
}

func (timing *timingRecorder) result(total time.Duration) *TurnTiming {
	approval := min(timing.tools, timing.approval)
	other := max(0, total-timing.preparation-timing.model-timing.tools-timing.context)
	return &TurnTiming{
		PreparationMS: timing.preparation.Milliseconds(), ModelMS: timing.model.Milliseconds(),
		FirstTextMS: timing.firstText, ModelRounds: timing.modelRounds, ToolsMS: (timing.tools - approval).Milliseconds(),
		ApprovalMS: approval.Milliseconds(), ContextMS: timing.context.Milliseconds(), OtherMS: other.Milliseconds(),
	}
}
