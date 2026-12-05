package ingest

import (
	"context"
	"testing"
	"time"
)

// Companies with their own task_timeout start first, longest first, so a
// long task begins at the start of the run; the rest keep their order.
func TestOrderTasks_OverridesFirst(t *testing.T) {
	tasks := []Task{
		{Target: "a"},
		{Target: "b", Company: Company{TaskTimeout: 5 * time.Minute}},
		{Target: "c"},
		{Target: "d", Company: Company{TaskTimeout: 10 * time.Minute}},
	}
	got := ""
	for _, task := range orderTasks(tasks) {
		got += task.Target
	}
	if got != "dbac" {
		t.Errorf("order = %s, want dbac", got)
	}
	if tasks[0].Target != "a" {
		t.Error("orderTasks changed its input")
	}
}

// A task never outlives the run: its timeout is cut to the run's remaining
// time minus the margin kept for recording the run.
func TestTaskTimeout_CappedByTheRunDeadline(t *testing.T) {
	task := Task{Company: Company{TaskTimeout: 10 * time.Minute}}
	if got := taskTimeout(context.Background(), task, 2*time.Minute); got != 10*time.Minute {
		t.Errorf("no deadline: %s, want the company's 10m", got)
	}
	if got := taskTimeout(context.Background(), Task{}, 2*time.Minute); got != 2*time.Minute {
		t.Errorf("no override: %s, want the run's 2m", got)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
	defer cancel()
	got := taskTimeout(ctx, task, 2*time.Minute)
	if want := 5*time.Minute - recordMargin; got > want || got < want-time.Second {
		t.Errorf("deadline in 5m: %s, want about %s", got, want)
	}
}
