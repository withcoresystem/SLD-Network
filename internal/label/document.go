package label

import (
	"encoding/json"
	"fmt"
	"strings"
)

// TemplatePage is one page of a schemaVersion 3 template document. Page
// elements and groups live together; optional Size, DPI and Layout override the
// document defaults for that page only.
type TemplatePage struct {
	ID       string    `json:"id"`
	Name     string    `json:"name,omitempty"`
	Size     *Size     `json:"size,omitempty"`
	DPI      *int      `json:"dpi,omitempty"`
	Layout   *Layout   `json:"layout,omitempty"`
	Elements []Element `json:"elements"`
	Groups   []Group   `json:"groups,omitempty"`
}

// TemplateDocument accepts both schemaVersion 2 (top-level elements/groups)
// and schemaVersion 3 (pages[]) template JSON.
type TemplateDocument struct {
	SchemaVersion int             `json:"schemaVersion"`
	ID            string          `json:"id"`
	Name          string          `json:"name"`
	Version       int             `json:"version"`
	Size          Size            `json:"size"`
	DPI           int             `json:"dpi"`
	Layout        *Layout         `json:"layout,omitempty"`
	Metadata      *Metadata       `json:"metadata,omitempty"`
	Serial        *SerialSettings `json:"serial,omitempty"`
	Code          *CodeRule       `json:"code,omitempty"`
	Groups        []Group         `json:"groups,omitempty"`
	Elements      []Element       `json:"elements,omitempty"`
	Pages         []TemplatePage  `json:"pages,omitempty"`
}

// ResolvedPage is one renderable page of a template document.
type ResolvedPage struct {
	Index      int
	ID         string
	Name       string
	Overridden bool
	Template   *Template
}

// PageCount reports how many pages a document declares (at least 1).
func (d *TemplateDocument) PageCount() int {
	if d == nil {
		return 0
	}
	if len(d.Pages) > 0 {
		return len(d.Pages)
	}
	return 1
}

// ResolveDocumentJSON parses raw template JSON and expands it into one
// renderable Template per page. Legacy v2 documents become a single page.
func ResolveDocumentJSON(raw []byte) (*TemplateDocument, []ResolvedPage, error) {
	var doc TemplateDocument
	if err := json.Unmarshal(raw, &doc); err != nil {
		return nil, nil, fmt.Errorf("template content is not valid JSON: %w", err)
	}
	if strings.TrimSpace(string(raw)) == "" || strings.TrimSpace(string(raw)) == "null" {
		return nil, nil, fmt.Errorf("template content is empty")
	}
	pages, err := resolveTemplateDocument(&doc)
	if err != nil {
		return nil, nil, err
	}
	return &doc, pages, nil
}

func resolveTemplateDocument(doc *TemplateDocument) ([]ResolvedPage, error) {
	if doc == nil {
		return nil, fmt.Errorf("template content is empty")
	}
	if doc.SchemaVersion == 0 {
		doc.SchemaVersion = 2
	}
	if doc.DPI <= 0 {
		doc.DPI = 203
	}
	if doc.DPI < 72 || doc.DPI > 1200 {
		return nil, fmt.Errorf("template dpi must be between 72 and 1200")
	}
	if doc.Size.WidthMM <= 0 || doc.Size.HeightMM <= 0 {
		return nil, fmt.Errorf("template size must be positive")
	}
	if len(doc.Pages) == 0 {
		tpl := &Template{
			SchemaVersion: doc.SchemaVersion,
			ID:            doc.ID,
			Name:          doc.Name,
			Version:       doc.Version,
			Size:          doc.Size,
			DPI:           doc.DPI,
			Layout:        doc.Layout,
			Metadata:      doc.Metadata,
			Serial:        doc.Serial,
			Code:          doc.Code,
			Groups:        doc.Groups,
			Elements:      doc.Elements,
		}
		return []ResolvedPage{{
			Index:    0,
			ID:       "pg_page_1",
			Name:     "Page 1",
			Template: tpl,
		}}, nil
	}
	pages := make([]ResolvedPage, 0, len(doc.Pages))
	usedIDs := map[string]bool{}
	for i := range doc.Pages {
		page := &doc.Pages[i]
		id := strings.TrimSpace(page.ID)
		if id == "" || usedIDs[id] {
			id = fmt.Sprintf("pg_page_%d", i+1)
			for usedIDs[id] {
				id += "_x"
			}
		}
		usedIDs[id] = true
		name := strings.TrimSpace(page.Name)
		if name == "" {
			name = fmt.Sprintf("Page %d", i+1)
		}
		size := doc.Size
		if page.Size != nil && page.Size.WidthMM > 0 && page.Size.HeightMM > 0 {
			size = *page.Size
		}
		if size.WidthMM <= 0 || size.HeightMM <= 0 {
			return nil, fmt.Errorf("page %q size must be positive", name)
		}
		dpi := doc.DPI
		if page.DPI != nil && *page.DPI > 0 {
			if *page.DPI < 72 || *page.DPI > 1200 {
				return nil, fmt.Errorf("page %q dpi must be between 72 and 1200", name)
			}
			dpi = *page.DPI
		}
		var layout *Layout
		switch {
		case page.Layout != nil:
			copied := *page.Layout
			layout = &copied
		case doc.Layout != nil:
			copied := *doc.Layout
			if page.Size != nil && (copied.Media == "" || strings.EqualFold(copied.Media, "label")) {
				copied.MediaWidthMM = size.WidthMM
				copied.MediaHeightMM = size.HeightMM
			}
			layout = &copied
		}
		elements := page.Elements
		if elements == nil {
			elements = []Element{}
		}
		groups := page.Groups
		tpl := &Template{
			SchemaVersion: doc.SchemaVersion,
			ID:            doc.ID,
			Name:          doc.Name,
			Version:       doc.Version,
			Size:          size,
			DPI:           dpi,
			Layout:        layout,
			Metadata:      doc.Metadata,
			Serial:        doc.Serial,
			Code:          doc.Code,
			Groups:        groups,
			Elements:      elements,
		}
		pages = append(pages, ResolvedPage{
			Index:      i,
			ID:         id,
			Name:       name,
			Overridden: page.Size != nil || page.DPI != nil || page.Layout != nil,
			Template:   tpl,
		})
	}
	return pages, nil
}
