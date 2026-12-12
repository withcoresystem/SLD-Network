package label

import "time"

// ResolveData returns a copy of the template with bound fields replaced by
// values from one dataset record.
func ResolveData(t *Template, data map[string]any) *Template {
	return ResolveDataAt(t, data, ResolveOptions{})
}

// ResolveDataAt is ResolveData with a record index and clock for serial/date
// tokens. The index is zero-based across the current batch.
func ResolveDataAt(t *Template, data map[string]any, opts ResolveOptions) *Template {
	out := t.Clone()
	if out == nil {
		return out
	}
	if opts.Serial.Start == 0 && t.Serial != nil {
		opts.Serial = *t.Serial
	}
	if opts.Now.IsZero() {
		opts.Now = time.Now()
	}
	for i := range out.Elements {
		el := &out.Elements[i]
		switch el.Type {
		case ElementTable:
			if el.Table == nil {
				continue
			}
			for ri := range el.Table.Rows {
				for ci := range el.Table.Rows[ri].Cells {
					cell := &el.Table.Rows[ri].Cells[ci]
					if cell.Binding != nil && cell.Binding.Field != "" {
						if value, ok := lookupFieldValue(data, cell.Binding.Field); ok {
							cell.Text = value
							cell.Runs = replaceRunText(cell.Runs, value)
							continue
						}
					}
					if len(cell.Runs) > 0 {
						cell.Runs = resolveRunText(cell.Runs, data, opts)
						cell.Text = joinRunText(cell.Runs)
					} else {
						cell.Text = ResolveTextAt(cell.Text, data, opts)
					}
				}
			}
			continue
		case ElementBarcode:
			if el.Barcode == nil {
				continue
			}
			b := *el.Barcode
			if el.Binding != nil && el.Binding.Field != "" {
				if value, ok := lookupFieldValue(data, el.Binding.Field); ok {
					b.Data = value
				}
			}
			b.Data = ResolveTextAt(b.Data, data, opts)
			el.Barcode = &b
		case ElementText, ElementRichText:
			if el.Binding != nil && el.Binding.Field != "" {
				if value, ok := lookupFieldValue(data, el.Binding.Field); ok {
					el.Text = value
					el.Runs = replaceRunText(el.Runs, value)
				}
			}
			if len(el.Runs) > 0 {
				el.Runs = resolveRunText(el.Runs, data, opts)
				el.Text = joinRunText(el.Runs)
			} else {
				el.Text = ResolveTextAt(el.Text, data, opts)
			}
		}
	}
	return out
}
