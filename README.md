# evalq

Priority queue for evaluation jobs. Cases live in a small INI file, `evalq add`
queues them at a priority you choose, and `evalq stats` reports how fast the queue
drains. State is a single JSON file, so the queue survives between runs.

## Quick start

```sh
git clone https://github.com/g271002/evalq
cd evalq
go build -o evalq .
./evalq add cases.ini --prio 5 --name smoke
./evalq list
./evalq run --limit 1
./evalq stats
```

A short session against the sample file:

```
$ ./evalq add cases.ini --prio 5 --name smoke
queued q-001 prio=5 cases=2
$ ./evalq list
q-001    prio=5 cases=2   smoke
$ ./evalq run --limit 1
ran q-001 prio=5 cases=2
$ ./evalq stats
pending=0 completed=1 elapsed=1s throughput=60.0 jobs/min
```

## Cases file

```ini
# one [case] block per evaluation input
[case]
id = math-1
prompt = 2 + 2
weight = 2

[case]
id = math-2
prompt = 3 * 3
```

`id` is required and unique within the file; `weight` defaults to 1 and unknown
keys are rejected instead of ignored.

## Commands

| Command | Flags | Purpose |
| --- | --- | --- |
| `add <file>` | `--prio 0..9`, `--name`, `--state` | queue a job from a cases file |
| `list` | `--state` | pending jobs in execution order |
| `run` | `--limit N`, `--state` | pop and finish up to N jobs |
| `stats` | `--state` | depth, elapsed time, jobs per minute |

`--state` defaults to `evalq-state.json` in the working directory.

## Ordering

Jobs run highest priority first. Jobs sharing a priority keep insertion order, so
a burst of equal-priority work stays FIFO. Throughput is completed jobs divided
by the time since the first job entered the queue.

## Development

```sh
gofmt -l .
go vet ./...
go test ./...
```

## Limitations

The queue stores whole case files in state and does not execute anything; `run`
only records completion. Elapsed time is wall clock, so a long pause between
commands lowers the reported throughput.
