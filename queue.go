package main

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
)

// Case is a single evaluation input inside a job.
type Case struct {
	ID     string `json:"id"`
	Prompt string `json:"prompt"`
	Weight int    `json:"weight"`
}

// Job is a queued batch of evaluation cases.
type Job struct {
	ID       string    `json:"id"`
	Name     string    `json:"name"`
	Priority int       `json:"priority"`
	Cases    []Case    `json:"cases"`
	QueuedAt time.Time `json:"queued_at"`
}

// Stats summarises queue depth and completion throughput.
type Stats struct {
	Pending   int
	Completed int
	Elapsed   time.Duration
	PerMinute float64
}

// Queue orders pending jobs by priority (higher first) and then by arrival.
// The zero value is ready to use; encoding/json skips the mutex.
type Queue struct {
	mu        sync.Mutex
	Jobs      []*Job    `json:"jobs"`
	Seq       int       `json:"seq"`
	Completed int       `json:"completed"`
	StartedAt time.Time `json:"started_at"`
}

// NewQueue returns an empty queue with no recorded start time.
func NewQueue() *Queue { return &Queue{} }

// Add appends a job and returns it with its assigned identifier.
func (q *Queue) Add(name string, prio int, cases []Case) *Job {
	q.mu.Lock()
	defer q.mu.Unlock()
	q.Seq++
	if q.StartedAt.IsZero() {
		q.StartedAt = time.Now()
	}
	job := &Job{
		ID:       fmt.Sprintf("q-%03d", q.Seq),
		Name:     name,
		Priority: prio,
		Cases:    cases,
		QueuedAt: time.Now(),
	}
	q.Jobs = append(q.Jobs, job)
	return job
}

// Next removes and returns the highest-priority job, breaking ties by arrival.
func (q *Queue) Next() (*Job, bool) {
	q.mu.Lock()
	defer q.mu.Unlock()
	if len(q.Jobs) == 0 {
		return nil, false
	}
	best := 0
	for i := 1; i < len(q.Jobs); i++ {
		if q.Jobs[i].Priority > q.Jobs[best].Priority {
			best = i
		}
	}
	job := q.Jobs[best]
	q.Jobs = append(q.Jobs[:best], q.Jobs[best+1:]...)
	q.Completed++
	if q.StartedAt.IsZero() {
		q.StartedAt = time.Now()
	}
	return job, true
}

// Pending returns a copy of the pending jobs in execution order.
func (q *Queue) Pending() []*Job {
	q.mu.Lock()
	defer q.mu.Unlock()
	out := make([]*Job, len(q.Jobs))
	copy(out, q.Jobs)
	sort.SliceStable(out, func(i, j int) bool {
		return out[i].Priority > out[j].Priority
	})
	return out
}

// Stats reports depth and completed jobs per minute since the first add.
func (q *Queue) Stats() Stats {
	q.mu.Lock()
	defer q.mu.Unlock()
	s := Stats{Pending: len(q.Jobs), Completed: q.Completed}
	if !q.StartedAt.IsZero() {
		s.Elapsed = time.Since(q.StartedAt)
		if s.Elapsed > 0 {
			s.PerMinute = float64(q.Completed) / s.Elapsed.Minutes()
		}
	}
	return s
}

// parseCases reads [case] blocks from an INI style document. Unknown keys and
// duplicate identifiers are reported instead of being silently dropped.
func parseCases(r io.Reader) ([]Case, error) {
	scanner := bufio.NewScanner(r)
	scanner.Buffer(make([]byte, 0, 64*1024), 1024*1024)
	var cases []Case
	var cur *Case
	seen := map[string]bool{}
	lineno := 0
	flush := func() error {
		if cur == nil {
			return nil
		}
		if cur.ID == "" {
			return fmt.Errorf("line %d: case block without id", lineno)
		}
		if seen[cur.ID] {
			return fmt.Errorf("line %d: duplicate case id %q", lineno, cur.ID)
		}
		if cur.Weight <= 0 {
			cur.Weight = 1
		}
		seen[cur.ID] = true
		cases = append(cases, *cur)
		cur = nil
		return nil
	}
	for scanner.Scan() {
		lineno++
		line := strings.TrimSpace(scanner.Text())
		if line == "" || strings.HasPrefix(line, "#") || strings.HasPrefix(line, ";") {
			continue
		}
		if strings.HasPrefix(line, "[") && strings.HasSuffix(line, "]") {
			if err := flush(); err != nil {
				return nil, err
			}
			section := strings.TrimSpace(line[1 : len(line)-1])
			if !strings.EqualFold(section, "case") {
				return nil, fmt.Errorf("line %d: unknown section %q", lineno, section)
			}
			cur = &Case{}
			continue
		}
		key, value, ok := strings.Cut(line, "=")
		if !ok {
			return nil, fmt.Errorf("line %d: expected key = value", lineno)
		}
		if cur == nil {
			return nil, fmt.Errorf("line %d: key outside a [case] block", lineno)
		}
		switch strings.ToLower(strings.TrimSpace(key)) {
		case "id":
			cur.ID = strings.TrimSpace(value)
		case "prompt":
			cur.Prompt = strings.TrimSpace(value)
		case "weight":
			n, err := strconv.Atoi(strings.TrimSpace(value))
			if err != nil {
				return nil, fmt.Errorf("line %d: weight must be an integer", lineno)
			}
			cur.Weight = n
		default:
			return nil, fmt.Errorf("line %d: unknown key %q", lineno, strings.TrimSpace(key))
		}
	}
	if err := scanner.Err(); err != nil {
		return nil, err
	}
	if err := flush(); err != nil {
		return nil, err
	}
	if len(cases) == 0 {
		return nil, errors.New("no cases found")
	}
	return cases, nil
}
