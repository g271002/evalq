package main

import (
	"strings"
	"testing"
)

const sampleINI = `
# smoke batch
[case]
id = math-1
prompt = 2 + 2
weight = 2

[case]
id = math-2
prompt = 3 * 3
`

func TestParseCases(t *testing.T) {
	cases, err := parseCases(strings.NewReader(sampleINI))
	if err != nil {
		t.Fatalf("parseCases: %v", err)
	}
	if len(cases) != 2 {
		t.Fatalf("got %d cases, want 2", len(cases))
	}
	if cases[0].ID != "math-1" || cases[0].Weight != 2 {
		t.Errorf("first case = %+v", cases[0])
	}
	if cases[1].Weight != 1 {
		t.Errorf("default weight = %d, want 1", cases[1].Weight)
	}
}

func TestParseCasesErrors(t *testing.T) {
	bad := map[string]string{
		"duplicate id":  "[case]\nid = a\n[case]\nid = a\n",
		"unknown key":   "[case]\nid = a\nfoo = bar\n",
		"missing value": "[case]\nid\n",
		"empty file":    "# nothing here\n",
	}
	for name, body := range bad {
		if _, err := parseCases(strings.NewReader(body)); err == nil {
			t.Errorf("%s: expected an error", name)
		}
	}
}

func TestQueuePriorityOrder(t *testing.T) {
	q := NewQueue()
	q.Add("low", 1, nil)
	q.Add("high", 7, nil)
	q.Add("mid", 4, nil)
	q.Add("high-late", 7, nil)

	var order []string
	for {
		job, ok := q.Next()
		if !ok {
			break
		}
		order = append(order, job.Name)
	}
	want := []string{"high", "high-late", "mid", "low"}
	if strings.Join(order, ",") != strings.Join(want, ",") {
		t.Fatalf("order = %v, want %v", order, want)
	}
}

func TestStatsThroughput(t *testing.T) {
	q := NewQueue()
	q.Add("only", 3, nil)
	if _, ok := q.Next(); !ok {
		t.Fatal("expected a job")
	}
	s := q.Stats()
	if s.Pending != 0 || s.Completed != 1 {
		t.Fatalf("stats = %+v", s)
	}
	if s.PerMinute <= 0 {
		t.Errorf("throughput = %v, want positive", s.PerMinute)
	}
}
