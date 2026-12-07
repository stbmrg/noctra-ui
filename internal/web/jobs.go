package web

import (
	"fmt"
	"sync"
	"time"

	"github.com/stbmrg/noctra-ui/internal/cryptox"
)

type Job struct {
	ID       string   `json:"id"`
	Kind     string   `json:"kind"`
	Status   string   `json:"status"`
	Log      []string `json:"log"`
	Error    string   `json:"error,omitempty"`
	Started  string   `json:"started"`
	Finished string   `json:"finished,omitempty"`
}

type jobManager struct {
	mu sync.Mutex
	m  map[string]*Job
}

func newJobManager() *jobManager {
	return &jobManager{m: map[string]*Job{}}
}

func (jm *jobManager) start(kind string, fn func(logf func(string, ...any)) error) *Job {
	job := &Job{ID: cryptox.RandomToken(8), Kind: kind, Status: "running", Started: time.Now().UTC().Format(time.RFC3339)}
	jm.mu.Lock()
	jm.m[job.ID] = job
	jm.mu.Unlock()

	logf := func(format string, args ...any) {
		line := format
		if len(args) > 0 {
			line = fmt.Sprintf(format, args...)
		}
		jm.mu.Lock()
		job.Log = append(job.Log, line)
		jm.mu.Unlock()
	}
	go func() {
		err := fn(logf)
		jm.mu.Lock()
		defer jm.mu.Unlock()
		job.Finished = time.Now().UTC().Format(time.RFC3339)
		if err != nil {
			job.Status = "error"
			job.Error = err.Error()
			job.Log = append(job.Log, "ERROR: "+err.Error())
			return
		}
		job.Status = "done"
	}()
	return job
}

// prune removes finished jobs older than maxAge. Jobs are bounded in memory;
// otherwise every update/rollout would keep its log forever.
func (jm *jobManager) prune(maxAge time.Duration) {
	cutoff := time.Now().Add(-maxAge)
	jm.mu.Lock()
	defer jm.mu.Unlock()
	for id, job := range jm.m {
		if job.Status == "running" {
			continue
		}
		if t, err := time.Parse(time.RFC3339, job.Finished); err == nil && t.Before(cutoff) {
			delete(jm.m, id)
		}
	}
}

func (jm *jobManager) get(id string) *Job {
	jm.mu.Lock()
	defer jm.mu.Unlock()
	j, ok := jm.m[id]
	if !ok {
		return nil
	}
	cp := *j
	cp.Log = append([]string(nil), j.Log...)
	return &cp
}
