package main

import (
	"bufio"
	"bytes"
	"fmt"
	"go/ast"
	"os"
	"os/exec"
	"strconv"
	"strings"

	"github.com/charmbracelet/bubbles/spinner"
	"github.com/charmbracelet/bubbles/table"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"golang.org/x/tools/go/packages"
)

// 1. DOMAIN STRUCTURES
type TargetScope struct {
	Type     string // "project", "package", "function"
	Path     string // e.g. "./target"
	FuncName string // e.g. "BenchmarkProcessData"
}

// 2. STATE CODES
type appState int

const (
	stateSelecting appState = iota
	stateBenchmarking
	stateFinished
)

// 3. MESSAGES
// Sent when the background benchmark run completes
type benchResultMsg struct {
	output string
	err    error
}

// 4. THE BUBBLE TEA MODEL
type model struct {
	state        appState
	scopes       []TargetScope
	cursor       int
	selected     *TargetScope
	errorMessage string
	spinner      spinner.Model
	benchOutput  string
	metrics      []BenchmarkMetric
	resultTable  table.Model
}

func (m model) Init() tea.Cmd {
	return nil
}

func initialModel() model {
	// Initialize a nice programmatic loading spinner
	s := spinner.New()
	s.Spinner = spinner.Dot
	s.Style = lipgloss.NewStyle().Foreground(lipgloss.Color("205"))

	m := model{
		state:   stateSelecting,
		spinner: s,
	}
	m.discoverTargets()
	return m
}

// 5. ASYNCHRONOUS SUBPROCESS WORKER (The tea.Cmd Engine)
func runBenchmarkCmd(target TargetScope) tea.Cmd {
	return func() tea.Msg {
		var args []string

		// Construct arguments dynamically based on scope selection
		switch target.Type {
		case "project":
			args = []string{"test", "-bench=.", "-benchmem", "./..."}
		case "package":
			args = []string{"test", "-bench=.", "-benchmem", target.Path}
		case "function":
			// Anchor regex perfectly so it target-runs exactly one isolated benchmark function
			benchRegex := fmt.Sprintf("^%s$", target.FuncName)
			args = []string{"test", "-bench", benchRegex, "-benchmem", target.Path}
		}

		cmd := exec.Command("go", args...)
		var out bytes.Buffer
		cmd.Stdout = &out
		cmd.Stderr = &out

		// Blocks inside an isolated goroutine handled safely by the tea runtime
		err := cmd.Run()

		return benchResultMsg{
			output: out.String(),
			err:    err,
		}
	}
}

// 6. THE UPDATE LOOP (The State Machine)
func (m model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	var cmd tea.Cmd

	switch msg := msg.(type) {
	case tea.KeyMsg:
		switch msg.String() {
		case "ctrl+c", "q":
			return m, tea.Quit
		}

		// Handle Selection State keys
		if m.state == stateSelecting {
			switch msg.String() {
			case "up", "k":
				if m.cursor > 0 {
					m.cursor--
				}
			case "down", "j":
				if m.cursor < len(m.scopes)-1 {
					m.cursor++
				}
			case "enter", " ":
				m.selected = &m.scopes[m.cursor]
				m.state = stateBenchmarking
				return m, tea.Batch(m.spinner.Tick, runBenchmarkCmd(*m.selected))
			}
		}

		// ADD THIS: Handle finished metrics navigation state keys
		if m.state == stateFinished {
			switch msg.String() {
			case "enter":
				// This is where we will grab the highlighted line and trigger step 4!
				// concreteRow := m.resultTable.SelectedRow()
			default:
				// Pass arrows/nav keys directly to the table instance internal model
				m.resultTable, cmd = m.resultTable.Update(msg)
				return m, cmd
			}
		}

	case spinner.TickMsg:
		if m.state == stateBenchmarking {
			m.spinner, cmd = m.spinner.Update(msg)
			return m, cmd
		}

	case benchResultMsg:
		m.state = stateFinished
		m.benchOutput = msg.output
		m.metrics = parseBenchmarkOutput(msg.output)

		if msg.err != nil && len(m.metrics) == 0 {
			m.errorMessage = fmt.Sprintf("Execution failed: %v\n\n%s", msg.err, msg.output)
			return m, nil
		}

		// Define Table Columns with set widths
		columns := []table.Column{
			{Title: "BENCHMARK FUNCTION", Width: 35},
			{Title: "RUNS", Width: 10},
			{Title: "TIME/OP", Width: 15},
			{Title: "MEM B/OP", Width: 12},
			{Title: "ALLOCS/OP", Width: 12},
		}

		// Construct rows from parsed data strings
		var rows []table.Row
		for _, metric := range m.metrics {
			cleanName := metric.Name
			if idx := strings.Index(cleanName, "Benchmark"); idx != -1 {
				cleanName = cleanName[idx:]
			}

			warningSuffix := ""
			if metric.AllocsPerOp > 0 {
				warningSuffix = " ⚠️"
			}

			rows = append(rows, table.Row{
				cleanName,
				strconv.Itoa(metric.Runs),
				fmt.Sprintf("%.2f ns/op", metric.NsPerOp),
				strconv.FormatUint(metric.BytesPerOp, 10),
				strconv.FormatUint(metric.AllocsPerOp, 10) + warningSuffix,
			})
		}

		// Create and style the table
		t := table.New(
			table.WithColumns(columns),
			table.WithRows(rows),
			table.WithFocused(true),
			table.WithHeight(6),
		)

		// Set clean, distinct lipgloss styles for borders and headers
		s := table.DefaultStyles()
		s.Header = s.Header.
			Border(lipgloss.NormalBorder(), false, false, true, false).
			BorderForeground(lipgloss.Color("240")).
			Foreground(lipgloss.Color("86")).
			Bold(true)
		s.Selected = s.Selected.
			Foreground(lipgloss.Color("229")).
			Background(lipgloss.Color("57")).
			Bold(true)

		t.SetStyles(s)
		m.resultTable = t

		return m, nil

	}

	return m, nil
}

// 7. THE VIEW LAYER
func (m model) View() string {
	if m.errorMessage != "" {
		return lipgloss.NewStyle().Foreground(lipgloss.Color("9")).Render(m.errorMessage)
	}

	titleStyle := lipgloss.NewStyle().Foreground(lipgloss.Color("62")).Bold(true).MarginBottom(1)
	doc := strings.Builder{}

	switch m.state {
	case stateSelecting:
		doc.WriteString(titleStyle.Render("🎯 STEP 1: Select Your Benchmark Target Scope") + "\n\n")
		for i, scope := range m.scopes {
			cursorStr := "  "
			style := lipgloss.NewStyle().Foreground(lipgloss.Color("252"))

			if m.cursor == i {
				cursorStr = "👉 "
				style = lipgloss.NewStyle().Foreground(lipgloss.Color("86")).Bold(true)
			}

			var scopeDetails string
			switch scope.Type {
			case "project":
				scopeDetails = fmt.Sprintf("%-10s %s", "[PROJECT]", scope.Path)
			case "package":
				scopeDetails = fmt.Sprintf("%-10s %s", "[PACKAGE]", scope.Path)
			case "function":
				scopeDetails = fmt.Sprintf("%-10s %s ➔ %s()", "[FUNC]", scope.Path, scope.FuncName)
			}
			doc.WriteString(cursorStr + style.Render(scopeDetails) + "\n")
		}
		doc.WriteString("\n(Use arrow keys/jk to move, ENTER to execute, Q to quit)\n")

	case stateBenchmarking:
		doc.WriteString(fmt.Sprintf("\n  %s Running Go Benchmarks on target %s... Please wait.\n\n", m.spinner.View(), m.selected.Path))

	case stateFinished:
		doc.WriteString(titleStyle.Render("📊 STEP 2: Parsed Metric Analysis") + "\n\n")

		if len(m.metrics) == 0 {
			doc.WriteString("No benchmark metrics captured. Raw output:\n")
			doc.WriteString(m.benchOutput)
		} else {
			// Render the cleanly styled table
			doc.WriteString(m.resultTable.View())
		}

		doc.WriteString("\n\n" + strings.Repeat("─", 85) + "\n")
		doc.WriteString("(Use ↑/↓ to navigate metrics table, Q to exit)\n")
		doc.WriteString("(Press ENTER on a row to trigger Step 4: Escape Analysis)")
	}

	return doc.String()
}

// discoverTargets contains our dynamic module detection (unchanged from previous version)
func (m *model) discoverTargets() {
	m.scopes = append(m.scopes, TargetScope{Type: "project", Path: "./..."})
	cfg := &packages.Config{
		Mode:  packages.NeedName | packages.NeedFiles | packages.NeedSyntax | packages.NeedModule,
		Tests: true,
	}
	pkgs, err := packages.Load(cfg, "./...")
	if err != nil {
		m.errorMessage = fmt.Sprintf("Error loading packages: %v", err)
		return
	}
	for _, pkg := range pkgs {
		if !strings.Contains(pkg.ID, "test") {
			continue
		}
		packageHasBenchmarks := false
		pkgPath := "."
		if pkg.Module != nil {
			modBase := pkg.Module.Path
			cleanPkgID := strings.Split(pkg.PkgPath, " [")[0]
			if cleanPkgID == modBase {
				pkgPath = "."
			} else if strings.HasPrefix(cleanPkgID, modBase+"/") {
				pkgPath = "./" + strings.TrimPrefix(cleanPkgID, modBase+"/")
			}
		}
		for _, fileAST := range pkg.Syntax {
			for _, decl := range fileAST.Decls {
				fn, ok := decl.(*ast.FuncDecl)
				if !ok {
					continue
				}
				funcName := fn.Name.Name
				if strings.HasPrefix(funcName, "Benchmark") {
					packageHasBenchmarks = true
					m.scopes = append(m.scopes, TargetScope{Type: "function", Path: pkgPath, FuncName: funcName})
				}
			}
		}
		if packageHasBenchmarks {
			alreadyExists := false
			for _, s := range m.scopes {
				if s.Type == "package" && s.Path == pkgPath {
					alreadyExists = true
					break
				}
			}
			if !alreadyExists {
				m.scopes = append(m.scopes, TargetScope{Type: "package", Path: pkgPath})
			}
		}
	}
}

// BenchmarkMetric represents a cleanly parsed line of benchmark statistics
type BenchmarkMetric struct {
	Name        string
	Runs        int
	NsPerOp     float64
	BytesPerOp  uint64
	AllocsPerOp uint64
}

// parseBenchmarkOutput processes raw stdout into discrete data structures
func parseBenchmarkOutput(raw string) []BenchmarkMetric {
	var metrics []BenchmarkMetric
	scanner := bufio.NewScanner(strings.NewReader(raw))

	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())

		// We only care about lines starting with "Benchmark"
		if !strings.HasPrefix(line, "Benchmark") {
			continue
		}

		// Split the row by contiguous whitespace chunks
		fields := strings.Fields(line)
		if len(fields) < 4 {
			continue
		}

		// Minimum target expected layout layout:
		// [0]: Name, [1]: Runs, [2]: Ns/Op, [3]: "ns/op" ...
		name := fields[0]
		runs, _ := strconv.Atoi(fields[1])
		ns, _ := strconv.ParseFloat(fields[2], 64)

		var bytes uint64
		var allocs uint64

		// Look specifically for memory layout metrics if -benchmem flag outputted them
		for i := 3; i < len(fields); i++ {
			switch fields[i] {
			case "B/op":
				bytes, _ = strconv.ParseUint(fields[i-1], 10, 64)
			case "allocs/op":
				allocs, _ = strconv.ParseUint(fields[i-1], 10, 64)
			}
		}

		metrics = append(metrics, BenchmarkMetric{
			Name:        name,
			Runs:        runs,
			NsPerOp:     ns,
			BytesPerOp:  bytes,
			AllocsPerOp: allocs,
		})
	}

	return metrics
}

func main() {
	p := tea.NewProgram(initialModel(), tea.WithAltScreen())
	if _, err := p.Run(); err != nil {
		fmt.Printf("Error: %v\n", err)
		os.Exit(1)
	}
}
