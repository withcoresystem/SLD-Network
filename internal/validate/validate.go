// Package validate reports label problems that are cheaper to catch before
// sending a print job: missing fields, text overflow and invalid barcodes.
package validate

import (
	"fmt"
	"strings"

	"github.com/withcoresystem/sld-network/internal/label"
	"github.com/withcoresystem/sld-network/internal/render"
)

// Issue is one validation finding.
type Issue struct {
	ElementID   string `json:"elementId"`
	ElementName string `json:"elementName,omitempty"`
	Severity    string `json:"severity"` // warning | error
	Code        string `json:"code"`
	Message     string `json:"message"`
	PageIndex   int    `json:"pageIndex,omitempty"`
	PageName    string `json:"pageName,omitempty"`
}

// Template validates one resolved record. index is the zero-based dataset
// index used by {{serial}} and other dynamic tokens.
func Template(t *label.Template, data map[string]any, index int) []Issue {
	if t == nil {
		return nil
	}
	resolved := label.ResolveDataAt(t, data, label.ResolveOptions{Index: index})
	hiddenGroups := resolved.HiddenGroups()
	hasData := len(data) > 0
	var issues []Issue

	for _, el := range resolved.Elements {
		if el.Hidden || hiddenGroups[el.GroupID] {
			continue
		}
		name := el.Name
		if name == "" {
			name = string(el.Type)
		}
		switch el.Type {
		case label.ElementText, label.ElementRichText:
			text := el.Text
			if len(el.Runs) > 0 {
				parts := make([]string, 0, len(el.Runs))
				for _, run := range el.Runs {
					parts = append(parts, run.Text)
				}
				text = strings.Join(parts, "")
			}
			if hasData {
				issues = append(issues, missingFields(el.ID, name, text)...)
			}
			if over, err := render.TextOverflows(el); err == nil && over {
				issues = append(issues, Issue{
					ElementID: el.ID, ElementName: name, Severity: "warning",
					Code: "text_overflow", Message: "Text does not fit its box",
				})
			}
		case label.ElementBarcode:
			if el.Barcode == nil {
				issues = append(issues, Issue{
					ElementID: el.ID, ElementName: name, Severity: "error",
					Code: "barcode_missing", Message: "Barcode has no symbology or data",
				})
				continue
			}
			if hasData {
				issues = append(issues, missingFields(el.ID, name, el.Barcode.Data)...)
			}
			if strings.TrimSpace(el.Barcode.Data) == "" {
				issues = append(issues, Issue{
					ElementID: el.ID, ElementName: name, Severity: "error",
					Code: "barcode_empty", Message: "Barcode data is empty",
				})
				continue
			}
			if _, err := render.EncodeBarcode(el.Barcode); err != nil {
				issues = append(issues, Issue{
					ElementID: el.ID, ElementName: name, Severity: "error",
					Code: "barcode_invalid", Message: fmt.Sprintf("Barcode data is invalid: %v", err),
				})
			}
		case label.ElementTable:
			if el.Table == nil {
				continue
			}
			for ri, row := range el.Table.Rows {
				for ci, cell := range row.Cells {
					text := cell.Text
					if len(cell.Runs) > 0 {
						parts := make([]string, 0, len(cell.Runs))
						for _, run := range cell.Runs {
							parts = append(parts, run.Text)
						}
						text = strings.Join(parts, "")
					}
					cellName := fmt.Sprintf("%s row %d cell %d", name, ri+1, ci+1)
					if hasData {
						issues = append(issues, missingFields(el.ID, cellName, text)...)
					}
					if cell.Binding != nil && cell.Binding.Field != "" && hasData {
						if _, ok := label.LookupField(data, cell.Binding.Field); !ok {
							issues = append(issues, Issue{
								ElementID: el.ID, ElementName: cellName, Severity: "warning",
								Code: "field_missing", Message: fmt.Sprintf("Field %q is not in the current record", cell.Binding.Field),
							})
						}
					}
				}
			}
		}
	}
	return issues
}

func missingFields(elementID, name, text string) []Issue {
	var out []Issue
	for _, token := range label.PlaceholderNames(text) {
		out = append(out, Issue{
			ElementID: elementID, ElementName: name, Severity: "warning",
			Code: "field_missing", Message: fmt.Sprintf("Field %q is not in the current record", token),
		})
	}
	return out
}
