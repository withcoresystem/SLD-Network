package print

import (
	"fmt"

	"github.com/withcoresystem/sld-network/internal/label"
)

// BatchResult describes a multi-record print run.
type BatchResult struct {
	Jobs      int      `json:"jobs"`
	Bytes     int      `json:"bytes"`
	Errors    []string `json:"errors,omitempty"`
	Cancelled bool     `json:"cancelled,omitempty"`
	JobID     string   `json:"jobId,omitempty"`
	Duplicate bool     `json:"duplicate,omitempty"`
}

// SendBatchWithCancel resolves the template for every dataset row, sends one job
// per row, and checks the best-effort cancel hook between jobs. The hook is
// checked between jobs; a job already sent cannot be recalled.
func SendBatchWithCancel(t *label.Template, profile Profile, copies int, rows []map[string]any, cancel func() bool) (*BatchResult, error) {
	if len(rows) == 0 {
		return nil, fmt.Errorf("no records to print")
	}
	if err := validate(profile, copies); err != nil {
		return nil, err
	}
	result := &BatchResult{}
	stopped := func() bool {
		if cancel != nil && cancel() {
			result.Cancelled = true
			return true
		}
		return false
	}

	layout := t.Layout.Normalized(t.Size)
	if layout.Multi(t.Size) {
		cells := layout.Cells()
		for start := 0; start < len(rows); start += cells {
			if stopped() {
				return result, nil
			}
			end := min(start+cells, len(rows))
			payload, _, err := renderPageJob(t, profile, copies, rows[start:end], start)
			if err != nil {
				result.Errors = append(result.Errors, fmt.Sprintf("page %d: %v", result.Jobs+1, err))
				return result, err
			}
			if err := Send(profile.Address, payload); err != nil {
				result.Errors = append(result.Errors, fmt.Sprintf("page %d: %v", result.Jobs+1, err))
				return result, err
			}
			result.Jobs++
			result.Bytes += len(payload)
		}
		return result, nil
	}

	for i, row := range rows {
		if stopped() {
			return result, nil
		}
		resolved := label.ResolveDataAt(t, row, label.ResolveOptions{Index: i})
		payload, err := Render(resolved, profile, copies)
		if err != nil {
			result.Errors = append(result.Errors, fmt.Sprintf("record %d: %v", i+1, err))
			return result, err
		}
		if err := Send(profile.Address, payload); err != nil {
			result.Errors = append(result.Errors, fmt.Sprintf("record %d: %v", i+1, err))
			return result, err
		}
		result.Jobs++
		result.Bytes += len(payload)
	}
	return result, nil
}
