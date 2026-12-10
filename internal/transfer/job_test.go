package transfer

import (
	"context"
	"errors"
	"fmt"
	"testing"
	"time"

	"github.com/signoredellarete/bashes/internal/apperrors"
	runtimestate "github.com/signoredellarete/bashes/internal/runtime"
)

func TestManagerIsolatesActiveJobsBySessionOnSameResource(t *testing.T) {
	manager := NewManager()
	first, _, err := manager.Start(JobOptions{Info: testJobInfo("one", "session-1", "host-1")})
	if err != nil {
		t.Fatalf("Start(first) error = %v", err)
	}
	second, ctx, err := manager.Start(JobOptions{Info: testJobInfo("two", "session-2", "host-1")})
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err := manager.Start(JobOptions{Info: testJobInfo("three", "session-1", "host-1")}); err == nil {
		t.Fatal("expected a conflict in the first session")
	}
	manager.CancelForSession("session-1")
	first.Finish(nil)
	if ctx.Err() != nil || len(manager.InfosForSession("session-2")) != 1 {
		t.Fatal("canceling the first session affected the second")
	}
	second.Finish(nil)
	manager.PruneFinished("session-1", 0)
	if len(manager.InfosForSession("session-2")) != 1 {
		t.Fatal("pruning the first session affected the second")
	}
	if _, _, err := manager.Start(JobOptions{Info: testJobInfo("three", "session-1", "host-1")}); err != nil {
		t.Fatalf("Start(after finish) error = %v", err)
	}
}

func TestJobFinishRecordsTerminalStateAndClosesDone(t *testing.T) {
	manager := NewManager()
	job, ctx, err := manager.Start(JobOptions{Info: testJobInfo("one", "session-1", "host-1")})
	if err != nil {
		t.Fatalf("Start() error = %v", err)
	}
	want := errors.New("disk full")
	job.Finish(want)

	if info := job.Snapshot(); info.Status != "failed" || info.Error != want.Error() || info.FinishedAt == "" {
		t.Fatalf("Snapshot() = %+v", info)
	}
	select {
	case <-job.Done():
	default:
		t.Fatal("Done() is not closed")
	}
	if !errors.Is(ctx.Err(), context.Canceled) {
		t.Fatalf("context error = %v, want canceled", ctx.Err())
	}
}

func TestJobFinishExposesStructuredErrorWithoutEncodedPayload(t *testing.T) {
	manager := NewManager()
	job, _, err := manager.Start(JobOptions{Info: testJobInfo("one", "session-1", "host-1")})
	if err != nil {
		t.Fatalf("Start() error = %v", err)
	}
	job.Finish(apperrors.New("file_transfer_permission_denied", "Permission was denied.", map[string]string{"reason": "remote"}))

	info := job.Snapshot()
	if info.Error != "Permission was denied." || info.ErrorCode != "file_transfer_permission_denied" || info.ErrorDetails["reason"] != "remote" {
		t.Fatalf("Snapshot() = %+v", info)
	}
	info.ErrorDetails["reason"] = "mutated"
	if job.Snapshot().ErrorDetails["reason"] != "remote" {
		t.Fatal("Snapshot() leaked the job error details map")
	}
}

func TestManagerCancelAndDeleteSessionJobs(t *testing.T) {
	manager := NewManager()
	job, ctx, err := manager.Start(JobOptions{Info: testJobInfo("one", "session-1", "host-1")})
	if err != nil {
		t.Fatalf("Start() error = %v", err)
	}
	jobs := manager.CancelForSession("session-1")
	if len(jobs) != 1 || jobs[0] != job {
		t.Fatalf("CancelForSession() = %v", jobs)
	}
	if !errors.Is(ctx.Err(), context.Canceled) {
		t.Fatalf("context error = %v, want canceled", ctx.Err())
	}
	job.Finish(ctx.Err())
	manager.DeleteForSession("session-1")
	if got := manager.InfosForSession("session-1"); len(got) != 0 {
		t.Fatalf("InfosForSession() = %v", got)
	}
}

func TestManagerDismissAndPruneFinishedJobs(t *testing.T) {
	manager := NewManager()
	active, _, err := manager.Start(JobOptions{Info: testJobInfo("active", "session-1", "host-1")})
	if err != nil {
		t.Fatalf("Start(active) error = %v", err)
	}
	if err := manager.Dismiss("active"); err == nil {
		t.Fatal("Dismiss(active) error = nil")
	}
	active.Finish(nil)
	if err := manager.Dismiss("active"); err != nil {
		t.Fatalf("Dismiss(finished) error = %v", err)
	}

	for index := 0; index < 5; index++ {
		id := fmt.Sprintf("job-%d", index)
		job, _, startErr := manager.Start(JobOptions{Info: testJobInfo(id, "session-1", "host-1")})
		if startErr != nil {
			t.Fatalf("Start(%s) error = %v", id, startErr)
		}
		job.Finish(nil)
		job.Update(func(info *JobInfo) {
			info.FinishedAt = time.Unix(int64(index), 0).Format(time.RFC3339)
		})
	}
	manager.PruneFinished("session-1", 2)
	if got := manager.InfosForSession("session-1"); len(got) != 2 {
		t.Fatalf("retained jobs = %d, want 2", len(got))
	}
}

func TestJobEmitsCommonLifecycle(t *testing.T) {
	events := make([]runtimestate.Event, 0)
	manager := NewManagerWithObserver(func(event runtimestate.Event) { events = append(events, event) })
	job, _, err := manager.Start(JobOptions{Info: testJobInfo("one", "session-1", "host-1")})
	if err != nil {
		t.Fatalf("Start() error = %v", err)
	}
	job.Update(func(info *JobInfo) { info.Status = "running" })
	job.Finish(errors.New("disk full"))
	if len(events) != 2 || events[0].Current.State != runtimestate.StateRunning || events[1].Current.State != runtimestate.StateFailed {
		t.Fatalf("lifecycle events = %+v", events)
	}
	if got := manager.Snapshots(); len(got) != 1 || got[0].Error != "disk full" {
		t.Fatalf("Snapshots() = %+v", got)
	}
}

func testJobInfo(id string, sessionID string, resourceID string) JobInfo {
	return JobInfo{JobID: id, SessionID: sessionID, ResourceID: resourceID, Status: "queued"}
}
