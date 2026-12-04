package scheduler

import "testing"

func TestSchedulerAddReplaceRemove(t *testing.T) {
	s := New(nil)
	job := Job{Name: "cleanup", Schedule: "0 0 * * * *", Task: func() {}}

	if err := s.AddJob(job); err != nil {
		t.Fatalf("add: %v", err)
	}
	// Re-adding the same name must replace, not duplicate, the entry.
	if err := s.AddJob(job); err != nil {
		t.Fatalf("re-add: %v", err)
	}
	if got := len(s.Jobs()); got != 1 {
		t.Fatalf("jobs = %d, want 1", got)
	}
	if !s.IsRunning() {
		t.Fatal("expected IsRunning with a registered job")
	}

	s.RemoveJob(job.Name)
	if got := len(s.Jobs()); got != 0 {
		t.Fatalf("jobs after remove = %d, want 0", got)
	}
	if s.IsRunning() {
		t.Fatal("expected IsRunning false after remove")
	}
}
