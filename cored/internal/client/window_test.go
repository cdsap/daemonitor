package client

import (
	"testing"
	"time"
)

func TestCoreWindowStaysOnTheCoreClock(t *testing.T) {
	const coreNow int64 = 4_102_444_800_000
	since, until := CoreWindow(coreNow, 30*time.Minute)
	if until != coreNow {
		t.Fatalf("until = %d", until)
	}
	if since != coreNow-30*60*1000 {
		t.Fatalf("since = %d", since)
	}
	if until == time.Now().UnixMilli() {
		t.Fatal("window used the client clock")
	}
}

func TestCoreWindowFallsBackWhenTheCoreHasNoSample(t *testing.T) {
	before := time.Now().UnixMilli()
	since, until := CoreWindow(0, time.Minute)
	after := time.Now().UnixMilli()
	if until < before || until > after {
		t.Fatalf("until = %d, want %d..%d", until, before, after)
	}
	if since != until-60_000 {
		t.Fatalf("since = %d until = %d", since, until)
	}
}
