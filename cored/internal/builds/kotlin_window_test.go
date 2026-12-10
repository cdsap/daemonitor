package builds

import (
	"fmt"
	"testing"
)

func TestKotlinWindowPairsOneCompileAndKeepsFailure(t *testing.T) {
	w := NewKotlinWindows()
	if got := w.OnLine(7, "2026-12-09 10:00:00.000 [compiler] INFO: Starting compilation with args: -module-name app"); len(got) != 0 {
		t.Fatalf("start emitted %+v", got)
	}
	got := w.OnLine(7, "2026-12-09 10:00:02.500 [compiler] INFO: Done with result 0")
	if len(got) != 1 || got[0].Tool != ToolKotlin || got[0].FinalStatus != StatusSuccess || got[0].BuildID != fmt.Sprintf("kotlin:7:%d", got[0].StartTimeMs) {
		t.Fatalf("success=%+v", got)
	}
	if got[0].DurationSeconds == nil || *got[0].DurationSeconds != 2.5 {
		t.Fatalf("duration=%v", got[0].DurationSeconds)
	}
	if got[0].CommandLine != nil {
		t.Fatal("compiler arguments stored on the build")
	}

	w.OnLine(8, "2026-12-09 11:00:00.000 [compiler] INFO: Starting compilation with args: -module-name app")
	failed := w.OnLine(8, "2026-12-09 11:00:01.000 [compiler] INFO: Done with result 2")
	if len(failed) != 1 || failed[0].FinalStatus != StatusFailed {
		t.Fatalf("failed=%+v", failed)
	}
}

func TestKotlinWindowDropsOverlappingCompiles(t *testing.T) {
	w := NewKotlinWindows()
	w.OnLine(7, "2026-12-09 10:00:00.000 [compiler] INFO: Starting compilation with args: one")
	w.OnLine(7, "2026-12-09 10:00:01.000 [compiler] INFO: Starting compilation with args: two")
	if got := w.OnLine(7, "2026-12-09 10:00:02.000 [compiler] INFO: Done with result 0"); len(got) != 0 {
		t.Fatalf("overlap emitted %+v", got)
	}
}

func TestKotlinWindowInterruptsADaemonThatLeaves(t *testing.T) {
	w := NewKotlinWindows()
	w.OnLine(7, "2026-12-09 10:00:00.000 [compiler] INFO: Starting compilation with args: one")
	got := w.CloseAbsent(map[int64]struct{}{})
	if len(got) != 1 || got[0].FinalStatus != StatusInterrupted || got[0].Tool != ToolKotlin {
		t.Fatalf("gone=%+v", got)
	}
}
