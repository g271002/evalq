package main

import (
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"time"
)

const defaultStatePath = "evalq-state.json"

func main() {
	if len(os.Args) < 2 {
		usage()
		os.Exit(2)
	}
	var err error
	switch os.Args[1] {
	case "add":
		err = cmdAdd(os.Args[2:])
	case "list":
		err = cmdList(os.Args[2:])
	case "run":
		err = cmdRun(os.Args[2:])
	case "stats":
		err = cmdStats(os.Args[2:])
	case "help", "-h", "--help":
		usage()
	default:
		err = fmt.Errorf("unknown command %q", os.Args[1])
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "evalq:", err)
		os.Exit(1)
	}
}

func usage() {
	fmt.Fprintln(os.Stderr, `usage: evalq <command> [flags]

commands:
  add <cases.ini>   queue a job built from a cases file
  list              show pending jobs in execution order
  run               pop and finish up to --limit jobs
  stats             report queue depth and throughput`)
}

func loadQueue(path string) (*Queue, error) {
	data, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return NewQueue(), nil
	}
	if err != nil {
		return nil, err
	}
	q := NewQueue()
	if err := json.Unmarshal(data, q); err != nil {
		return nil, fmt.Errorf("read state %s: %w", path, err)
	}
	return q, nil
}

func saveQueue(path string, q *Queue) error {
	data, err := json.MarshalIndent(q, "", "  ")
	if err != nil {
		return err
	}
	data = append(data, '\n')
	return os.WriteFile(path, data, 0o644)
}

func cmdAdd(args []string) error {
	fs := flag.NewFlagSet("add", flag.ContinueOnError)
	statePath := fs.String("state", defaultStatePath, "queue state file")
	prio := fs.Int("prio", 1, "job priority, higher runs first")
	name := fs.String("name", "", "job name, defaults to the file name")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if fs.NArg() != 1 {
		return errors.New("add expects exactly one cases file")
	}
	if *prio < 0 || *prio > 9 {
		return fmt.Errorf("priority %d out of range 0..9", *prio)
	}
	path := fs.Arg(0)
	f, err := os.Open(path)
	if err != nil {
		return err
	}
	defer f.Close()
	cases, err := parseCases(f)
	if err != nil {
		return fmt.Errorf("%s: %w", path, err)
	}
	q, err := loadQueue(*statePath)
	if err != nil {
		return err
	}
	label := *name
	if label == "" {
		label = filepath.Base(path)
	}
	job := q.Add(label, *prio, cases)
	if err := saveQueue(*statePath, q); err != nil {
		return err
	}
	fmt.Printf("queued %s prio=%d cases=%d\n", job.ID, job.Priority, len(job.Cases))
	return nil
}

func cmdList(args []string) error {
	fs := flag.NewFlagSet("list", flag.ContinueOnError)
	statePath := fs.String("state", defaultStatePath, "queue state file")
	if err := fs.Parse(args); err != nil {
		return err
	}
	q, err := loadQueue(*statePath)
	if err != nil {
		return err
	}
	pending := q.Pending()
	if len(pending) == 0 {
		fmt.Println("queue empty")
		return nil
	}
	for _, job := range pending {
		fmt.Printf("%-8s prio=%d cases=%-3d %s\n", job.ID, job.Priority, len(job.Cases), job.Name)
	}
	return nil
}

func cmdRun(args []string) error {
	fs := flag.NewFlagSet("run", flag.ContinueOnError)
	statePath := fs.String("state", defaultStatePath, "queue state file")
	limit := fs.Int("limit", 1, "number of jobs to finish")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if *limit < 1 {
		return errors.New("--limit must be at least 1")
	}
	q, err := loadQueue(*statePath)
	if err != nil {
		return err
	}
	finished := 0
	for finished < *limit {
		job, ok := q.Next()
		if !ok {
			break
		}
		fmt.Printf("ran %s prio=%d cases=%d\n", job.ID, job.Priority, len(job.Cases))
		finished++
	}
	if err := saveQueue(*statePath, q); err != nil {
		return err
	}
	if finished == 0 {
		return errors.New("nothing to run")
	}
	return nil
}

func cmdStats(args []string) error {
	fs := flag.NewFlagSet("stats", flag.ContinueOnError)
	statePath := fs.String("state", defaultStatePath, "queue state file")
	if err := fs.Parse(args); err != nil {
		return err
	}
	q, err := loadQueue(*statePath)
	if err != nil {
		return err
	}
	s := q.Stats()
	fmt.Printf("pending=%d completed=%d elapsed=%s throughput=%.1f jobs/min\n",
		s.Pending, s.Completed, s.Elapsed.Round(time.Second), s.PerMinute)
	return nil
}
