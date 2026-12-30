package runner

import "time"

type MockReporter struct {
	SkippedTasks   map[string]bool
	SucceededTasks map[string]bool
	FailedTasks    map[string]bool
	NotRun         []string
	Lines          map[string][]string
}

func NewMockReporter() *MockReporter {
	return &MockReporter{
		SkippedTasks:   make(map[string]bool),
		SucceededTasks: make(map[string]bool),
		FailedTasks:    make(map[string]bool),
		Lines:          make(map[string][]string),
	}
}

func (m *MockReporter) PipelineStarted()     {}
func (m *MockReporter) TierStarted([]string) {}
func (m *MockReporter) TaskOutput(task, line string) {
	m.Lines[task] = append(m.Lines[task], line)
}

func (m *MockReporter) TaskFinished(res TaskResult) {
	switch res.Status {
	case StatusSkipped:
		m.SkippedTasks[res.Node.Name] = true
	case StatusFailed:
		m.FailedTasks[res.Node.Name] = true
	default:
		m.SucceededTasks[res.Node.Name] = true
	}
}

func (m *MockReporter) TasksNotRun(tasks []string)           { m.NotRun = append(m.NotRun, tasks...) }
func (m *MockReporter) PipelineFinished(bool, time.Duration) {}
