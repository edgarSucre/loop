# Project Context: Loop Performance Wizard (`goperf-top`)

This file serves as the active development state and roadmap for the performance diagnostic wizard built in Go using the Charmbracelet `bubbletea` framework.

## 🎯 Project Vision
An interactive, step-by-step TUI optimization assistant that guides developers through diagnosing local packages under active development. The tool orchestrates the entire engineering loop: **Measure ➔ Identify ➔ Analyze ➔ Fix.**

---

## 🏗️ Current Architecture & Completed Steps

### Phase 1: Benchmark Execution & Metrics Parsing
We have completed the foundational architecture for Phase 1 across three core steps:

1. **Step 1: Dynamic Discovery (Completed)**
   - Leverages modern, module-aware parsing via `golang.org/x/tools/go/packages`.
   - Automatically detects the root module path matching `github.com/edgarSucre/loop` via `pkg.Module.Path`.
   - Inspects AST (`go/ast`) test declarations to find functions prefixed with `Benchmark`.
   - Offers three targeting scopes: Full Project (`./...`), Package, or Individual Function.

2. **Step 2: Non-blocking Subprocess Execution (Completed)**
   - Executes `go test -bench` with `-benchmem` flags asynchronously inside a isolated `tea.Cmd` goroutine thread.
   - Prevents UI locking and renders a responsive `spinner.Model` frame animation during profiling.

3. **Step 3: Structured Metrics Grid (Completed)**
   - Parses raw test stdout string streams into distinct structured structs (`BenchmarkMetric`).
   - Replaced raw text dumps with an interactive, aligned layout using the `github.com/charmbracelet/bubbles/table` component.
   - Highlights high-allocation code tracks automatically using warning markers (`⚠️`).

### Current Directory Setup
* `/target`: Houses dummy testing code (`processor.go`, `processor_test.go`) containing slice pre-allocation vulnerabilities and pointer heap escapes to test the wizard against.
* `main.go`: Holds the core Bubble Tea state machine loop (`stateSelecting`, `stateBenchmarking`, `stateFinished`).

---

## 🚀 Next Step: Step 4 (Compiler Diagnostics & Escape Analysis)

When returning to the project, the next objective is implementing the deep-dive analysis phase when a user presses `ENTER` on a highlighted table row.

### Detailed Blueprint for Step 4:
1. **Trigger Compiler Flags:**
   Capture the specific package path or function file from the selected row data and execute:
   ```bash
   go build -gcflags="-m -m" ./target
   *Note: Using double `-m` flags forces the Go compiler to output maximum verbosity regarding optimization and escape analysis decisions.*
   ```

2. **The Output Parser:**
   Write a text regex filter to capture optimization annotations matching lines like:
   ```text
   ./processor.go:31:18: &p escapes to heap
   ./processor.go:21:28: "item_" + strconv.Itoa(i) escapes to heap
   ```

3. **The Step 4 Split View:**
Transition into a new state layout view (`stateAnalysis`) inside `main.go`. Use LipGloss to present:
* **Left Panel:** The source code of the analyzed function.
* **Right Panel (The Wizard Advice):** The specific lines matched with the compiler's raw breakdown explaining *why* the object moved from the high-speed Stack to the long-lived Heap.

---

## 🗺️ Long-Term Roadmap

* **Phase 2:** Move beyond micro-benchmarks to E2E endpoint tracing. Wire up internal load testing utilities to target real endpoints while sampling via `net/http/pprof` and execution tracing (`runtime/trace`).
* **Phase 3:** Long-running worker analysis. Hook into background processes using OS signals to inspect memory leaks, goroutine leaks, and block profiling.
