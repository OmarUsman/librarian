package main

import (
	"sync"
	"time"
)

// Jobs tracks long-running background work for the status bar.
type Jobs struct {
	mu sync.Mutex
	m  map[string]*JobState
}

type JobState struct {
	Running  bool   `json:"running"`
	Label    string `json:"label"`
	Done     int    `json:"done"`
	Total    int    `json:"total"`
	Error    string `json:"error,omitempty"`
	Result   any    `json:"result,omitempty"`
	Finished int64  `json:"finished"`
}

func NewJobs() *Jobs { return &Jobs{m: map[string]*JobState{}} }

func (j *Jobs) Start(name, label string) bool {
	j.mu.Lock()
	defer j.mu.Unlock()
	if s, ok := j.m[name]; ok && s.Running {
		return false
	}
	j.m[name] = &JobState{Running: true, Label: label}
	return true
}

func (j *Jobs) SetTotal(name string, n int) {
	j.mu.Lock()
	defer j.mu.Unlock()
	if s, ok := j.m[name]; ok {
		s.Total = n
	}
}

func (j *Jobs) Inc(name string) {
	j.mu.Lock()
	defer j.mu.Unlock()
	if s, ok := j.m[name]; ok {
		s.Done++
	}
}

func (j *Jobs) Finish(name string, result any, err error) {
	j.mu.Lock()
	defer j.mu.Unlock()
	s, ok := j.m[name]
	if !ok {
		return
	}
	s.Running = false
	s.Result = result
	s.Finished = time.Now().UnixMilli()
	if err != nil {
		s.Error = err.Error()
	}
}

func (j *Jobs) Snapshot() map[string]JobState {
	j.mu.Lock()
	defer j.mu.Unlock()
	out := make(map[string]JobState, len(j.m))
	for k, v := range j.m {
		out[k] = *v
	}
	return out
}

func (j *Jobs) SetDone(name string, n int) {
	j.mu.Lock()
	defer j.mu.Unlock()
	if s, ok := j.m[name]; ok {
		s.Done = n
	}
}

func (j *Jobs) Get(name string) (JobState, bool) {
	j.mu.Lock()
	defer j.mu.Unlock()
	s, ok := j.m[name]
	if !ok {
		return JobState{}, false
	}
	return *s, true
}
