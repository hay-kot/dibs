# dibs

A CLI for generating port configurations for concurrent development workflows

## Installation

```bash
go install github.com/hay-kot/dibs
```

## Usage

TODO

## Profiling

This project can expose Go pprof endpoints or write profiles to disk when profiling is enabled.

Expose the pprof HTTP endpoint:

```bash
dibs --pprof <command>
```

By default, this listens on `127.0.0.1:12345`. Override it with `--pprof-addr` if needed:

```bash
dibs --pprof-addr 127.0.0.1:6060 <command>
```

Then open <http://127.0.0.1:12345/debug/pprof/> or collect a CPU profile:

```bash
go tool pprof http://127.0.0.1:12345/debug/pprof/profile?seconds=30
```

Write profiles to disk for short-lived CLI commands:

```bash
dibs --cpu-profile cpu.pprof --heap-profile heap.pprof <command>
go tool pprof cpu.pprof
go tool pprof heap.pprof
```
