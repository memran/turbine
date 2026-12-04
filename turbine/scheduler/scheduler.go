package scheduler

import (
	"log/slog"
	"sync"

	"github.com/robfig/cron/v3"
)

type Job struct {
	Name     string
	Schedule string
	Task     func()
}

type Scheduler struct {
	cron     *cron.Cron
	jobs     []Job
	logger   *slog.Logger
	mu       sync.Mutex
	entryIDs map[string]cron.EntryID
}

func New(logger *slog.Logger) *Scheduler {
	return &Scheduler{
		cron:     cron.New(cron.WithSeconds()),
		logger:   logger,
		entryIDs: make(map[string]cron.EntryID),
	}
}

func (s *Scheduler) AddJob(job Job) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	// Replace an existing job with the same name instead of leaking its entry.
	if prev, ok := s.entryIDs[job.Name]; ok {
		s.cron.Remove(prev)
		for i := range s.jobs {
			if s.jobs[i].Name == job.Name {
				s.jobs = append(s.jobs[:i], s.jobs[i+1:]...)
				break
			}
		}
	}

	entryID, err := s.cron.AddFunc(job.Schedule, func() {
		if s.logger != nil {
			s.logger.Info("running scheduled job", "name", job.Name)
		}
		defer func() {
			if rec := recover(); rec != nil && s.logger != nil {
				s.logger.Error("scheduled job panic",
					"name", job.Name,
					"recover", rec,
				)
			}
		}()
		job.Task()
	})
	if err != nil {
		return err
	}

	s.jobs = append(s.jobs, job)
	s.entryIDs[job.Name] = entryID
	return nil
}

func (s *Scheduler) RemoveJob(name string) {
	s.mu.Lock()
	defer s.mu.Unlock()

	if entryID, ok := s.entryIDs[name]; ok {
		s.cron.Remove(entryID)
		delete(s.entryIDs, name)
	}
	for i := range s.jobs {
		if s.jobs[i].Name == name {
			s.jobs = append(s.jobs[:i], s.jobs[i+1:]...)
			break
		}
	}
}

func (s *Scheduler) Start() {
	s.mu.Lock()
	count := len(s.jobs)
	s.mu.Unlock()

	s.cron.Start()
	if s.logger != nil {
		s.logger.Info("scheduler started", "job_count", count)
	}
}

func (s *Scheduler) Stop() {
	ctx := s.cron.Stop()
	<-ctx.Done()
	if s.logger != nil {
		s.logger.Info("scheduler stopped")
	}
}

func (s *Scheduler) IsRunning() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return len(s.entryIDs) > 0
}

func (s *Scheduler) Jobs() []Job {
	s.mu.Lock()
	defer s.mu.Unlock()
	jobs := make([]Job, len(s.jobs))
	copy(jobs, s.jobs)
	return jobs
}
