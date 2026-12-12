package label

// ElementType is a label element kind.
type ElementType string

const (
	ElementText     ElementType = "text"
	ElementRichText ElementType = "richtext"
	ElementRect     ElementType = "rect"
	ElementLine     ElementType = "line"
	ElementEllipse  ElementType = "ellipse"
	ElementBarcode  ElementType = "barcode"
	ElementImage    ElementType = "image"
	ElementTable    ElementType = "table"
)

// Template is the persisted, versioned label document.
type Template struct {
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
	Elements      []Element       `json:"elements"`
}

// SerialSettings controls the {{serial}} token across a batch. Preview and
// print use the record index, so the first record prints Start, the next
// Start+Step, and so on.
type SerialSettings struct {
	Start   int `json:"start,omitempty"`
	Step    int `json:"step,omitempty"`
	Padding int `json:"padding,omitempty"`
}

// CodeRule generates a per-record code such as a lot or serial number.
// Pattern supports data fields plus {{seq}}, {{seq:6}}, {{date:YYMMDD}} and
// {{check}}. The result is available to elements as {{code}}.
type CodeRule struct {
	Pattern string `json:"pattern,omitempty"`
	Scope   string `json:"scope,omitempty"` // global | template | product | lot
	Start   int    `json:"start,omitempty"`
	Step    int    `json:"step,omitempty"`
	Padding int    `json:"padding,omitempty"`
	Reset   string `json:"reset,omitempty"` // never | daily | monthly | yearly
}

// Group is a named set of elements that move, lock and hide together.
type Group struct {
	ID        string `json:"id"`
	Name      string `json:"name"`
	Collapsed bool   `json:"collapsed,omitempty"`
	Hidden    bool   `json:"hidden,omitempty"`
	Locked    bool   `json:"locked,omitempty"`
}

// Layout describes the media / stock around one label.
type Layout struct {
	Media         string  `json:"media,omitempty"`       // label | A4 | A5 | Letter | 4x6 | custom
	Orientation   string  `json:"orientation,omitempty"` // portrait | landscape
	MediaWidthMM  float64 `json:"mediaWidthMm,omitempty"`
	MediaHeightMM float64 `json:"mediaHeightMm,omitempty"`
	Margin        Margin  `json:"margin,omitempty"`
	Columns       int     `json:"columns,omitempty"`
	Rows          int     `json:"rows,omitempty"`
	GapXMM        float64 `json:"gapXMm,omitempty"`
	GapYMm        float64 `json:"gapYMm,omitempty"`
}

// Margin is the outer media margin in millimetres.
type Margin struct {
	Top    float64 `json:"top"`
	Right  float64 `json:"right"`
	Bottom float64 `json:"bottom"`
	Left   float64 `json:"left"`
}

// EnsureLayout fills in a default single-label layout when missing.
func EnsureLayout(t *Template) {
	if t == nil || t.Layout != nil {
		return
	}
	t.Layout = &Layout{Media: "label", Orientation: "portrait", Columns: 1, Rows: 1}
}

// Normalized returns a layout with safe defaults for a label size.
func (l *Layout) Normalized(size Size) Layout {
	var out Layout
	if l != nil {
		out = *l
	}
	if out.Media == "" {
		out.Media = "label"
	}
	if out.Orientation == "" {
		out.Orientation = "portrait"
	}
	if out.MediaWidthMM <= 0 || out.MediaHeightMM <= 0 {
		out.MediaWidthMM = size.WidthMM
		out.MediaHeightMM = size.HeightMM
	}
	if out.Columns < 1 {
		out.Columns = 1
	}
	if out.Rows < 1 {
		out.Rows = 1
	}
	return out
}

// Multi reports whether the layout contains more than one label or a media
// larger than the label itself.
func (l Layout) Multi(size Size) bool {
	return l.Columns > 1 || l.Rows > 1 ||
		l.MediaWidthMM > size.WidthMM+0.01 || l.MediaHeightMM > size.HeightMM+0.01
}

// Cells returns the number of label cells per page.
func (l Layout) Cells() int {
	cols, rows := l.Columns, l.Rows
	if cols < 1 {
		cols = 1
	}
	if rows < 1 {
		rows = 1
	}
	return cols * rows
}

// Size is the physical label size in millimetres.
type Size struct {
	WidthMM  float64 `json:"widthMm"`
	HeightMM float64 `json:"heightMm"`
}

// Element is a single drawable object on the label.
type Element struct {
	ID       string      `json:"id"`
	Type     ElementType `json:"type"`
	Name     string      `json:"name,omitempty"`
	X        float64     `json:"x"`
	Y        float64     `json:"y"`
	W        float64     `json:"w"`
	H        float64     `json:"h"`
	Rotation float64     `json:"rotation"`
	Z        int         `json:"z"`
	Hidden   bool        `json:"hidden,omitempty"`
	Locked   bool        `json:"locked,omitempty"`
	Style    Style       `json:"style"`
	Shape    string      `json:"shape,omitempty"` // rect | roundRect | triangle | diamond | ...
	Text     string      `json:"text,omitempty"`
	Src      string      `json:"src,omitempty"` // image: data URL or local path
	Barcode  *Barcode    `json:"barcode,omitempty"`
	Binding  *Binding    `json:"binding,omitempty"`
	GroupID  string      `json:"groupId,omitempty"`
	Runs     []TextRun   `json:"runs,omitempty"`
	Table    *Table      `json:"table,omitempty"`
	FlipX    bool        `json:"flipX,omitempty"`
	FlipY    bool        `json:"flipY,omitempty"`
}

// Table is a grid of cells drawn inside one element.
type Table struct {
	Columns             []float64  `json:"columns"` // widths in mm
	Rows                []TableRow `json:"rows"`
	BorderColor         string     `json:"borderColor,omitempty"`
	BorderWidthMM       float64    `json:"borderWidthMm,omitempty"`
	CellPaddingMM       float64    `json:"cellPaddingMm,omitempty"`
	HeaderRows          int        `json:"headerRows,omitempty"`
	HeaderAlign         string     `json:"headerAlign,omitempty"`         // left | center | right
	HeaderVerticalAlign string     `json:"headerVerticalAlign,omitempty"` // top | middle | bottom
	DataAlign           string     `json:"dataAlign,omitempty"`           // left | center | right
	DataVerticalAlign   string     `json:"dataVerticalAlign,omitempty"`   // top | middle | bottom
}

// TableRow is one row of a table.
type TableRow struct {
	HeightMM float64     `json:"heightMm"`
	Cells    []TableCell `json:"cells"`
}

// TableCell is one cell of a table.
type TableCell struct {
	Text          string    `json:"text,omitempty"`
	Runs          []TextRun `json:"runs,omitempty"`
	Binding       *Binding  `json:"binding,omitempty"`
	Align         string    `json:"align,omitempty"`
	VerticalAlign string    `json:"verticalAlign,omitempty"`
	Bold          bool      `json:"bold,omitempty"`
	FontFamily    string    `json:"fontFamily,omitempty"`
	FontSizePt    float64   `json:"fontSizePt,omitempty"`
	Color         string    `json:"color,omitempty"`
	Fill          string    `json:"fill,omitempty"`
}

// TextRun is one formatted span inside a rich-text element.
type TextRun struct {
	Text          string  `json:"text"`
	Bold          bool    `json:"bold,omitempty"`
	Italic        bool    `json:"italic,omitempty"`
	FontFamily    string  `json:"fontFamily,omitempty"`
	FontSizePt    float64 `json:"fontSizePt,omitempty"`
	Color         string  `json:"color,omitempty"`
	Subscript     bool    `json:"subscript,omitempty"`
	Superscript   bool    `json:"superscript,omitempty"`
	Underline     bool    `json:"underline,omitempty"`
	Strikethrough bool    `json:"strikethrough,omitempty"`
	Highlight     string  `json:"highlight,omitempty"`
}

// HiddenGroups returns the set of group ids that are hidden.
func (t *Template) HiddenGroups() map[string]bool {
	out := map[string]bool{}
	if t == nil {
		return out
	}
	for _, g := range t.Groups {
		if g.Hidden {
			out[g.ID] = true
		}
	}
	return out
}

// GroupByID returns a pointer to the group with id, or nil.
func (t *Template) GroupByID(id string) *Group {
	if t == nil || id == "" {
		return nil
	}
	for i := range t.Groups {
		if t.Groups[i].ID == id {
			return &t.Groups[i]
		}
	}
	return nil
}

// Binding maps an element to a dataset column.
type Binding struct {
	Field string `json:"field"`
}

// Style holds visual properties shared by elements.
type Style struct {
	FontFamily     string  `json:"fontFamily,omitempty"`
	FontSizePt     float64 `json:"fontSizePt,omitempty"`
	Bold           bool    `json:"bold,omitempty"`
	Italic         bool    `json:"italic,omitempty"`
	Align          string  `json:"align,omitempty"`         // left | center | right
	VerticalAlign  string  `json:"verticalAlign,omitempty"` // top | middle | bottom
	Color          string  `json:"color,omitempty"`
	Fill           string  `json:"fill,omitempty"`
	Stroke         string  `json:"stroke,omitempty"`
	StrokeWidthMM  float64 `json:"strokeWidthMm,omitempty"`
	ImageFit       string  `json:"imageFit,omitempty"` // contain | cover | stretch
	CornerRadiusMM float64 `json:"cornerRadiusMm,omitempty"`
	LineStyle      string  `json:"lineStyle,omitempty"`  // solid | dash | dot | dashdot
	StartArrow     string  `json:"startArrow,omitempty"` // none | arrow | triangle | circle | square
	EndArrow       string  `json:"endArrow,omitempty"`
	Subscript      bool    `json:"subscript,omitempty"`
	Superscript    bool    `json:"superscript,omitempty"`
	Underline      bool    `json:"underline,omitempty"`
	Strikethrough  bool    `json:"strikethrough,omitempty"`
	Highlight      string  `json:"highlight,omitempty"`
	LineSpacing    float64 `json:"lineSpacing,omitempty"` // multiplier, 1.0 = normal
}

// Barcode describes a 1D/2D symbol.
type Barcode struct {
	Symbology        string  `json:"symbology"` // code128 | code39 | ean13 | qr | datamatrix
	Data             string  `json:"data"`
	ShowText         bool    `json:"showText,omitempty"`
	QuietZoneMM      float64 `json:"quietZoneMm,omitempty"`
	ErrorCorrection  string  `json:"errorCorrection,omitempty"`  // QR: L | M | Q | H
	TextSizeMM       float64 `json:"textSizeMm,omitempty"`       // 0 = automatic
	TextOffsetMM     float64 `json:"textOffsetMm,omitempty"`     // gap below bars
	GuardBarHeightMM float64 `json:"guardBarHeightMm,omitempty"` // EAN/UPC guard extension
}

// Clone returns a deep copy safe for editing.
func (t *Template) Clone() *Template {
	if t == nil {
		return nil
	}
	out := *t
	if t.Layout != nil {
		layout := *t.Layout
		out.Layout = &layout
	}
	if t.Metadata != nil {
		metadata := *t.Metadata
		metadata.Tags = append([]string(nil), t.Metadata.Tags...)
		if t.Metadata.Custom != nil {
			metadata.Custom = make(map[string]string, len(t.Metadata.Custom))
			for key, value := range t.Metadata.Custom {
				metadata.Custom[key] = value
			}
		}
		out.Metadata = &metadata
	}
	if t.Serial != nil {
		serial := *t.Serial
		out.Serial = &serial
	}
	if t.Code != nil {
		code := *t.Code
		out.Code = &code
	}
	if len(t.Groups) > 0 {
		out.Groups = append([]Group(nil), t.Groups...)
	}
	out.Elements = make([]Element, len(t.Elements))
	for i, e := range t.Elements {
		out.Elements[i] = e
		if e.Barcode != nil {
			b := *e.Barcode
			out.Elements[i].Barcode = &b
		}
		if e.Binding != nil {
			b := *e.Binding
			out.Elements[i].Binding = &b
		}
		if len(e.Runs) > 0 {
			out.Elements[i].Runs = append([]TextRun(nil), e.Runs...)
		}
		if e.Table != nil {
			out.Elements[i].Table = e.Table.Clone()
		}
	}
	return &out
}

// Clone deep copies a table.
func (t *Table) Clone() *Table {
	if t == nil {
		return nil
	}
	out := *t
	out.Columns = append([]float64(nil), t.Columns...)
	out.Rows = make([]TableRow, len(t.Rows))
	for i, row := range t.Rows {
		out.Rows[i] = row
		out.Rows[i].Cells = make([]TableCell, len(row.Cells))
		for j, cell := range row.Cells {
			out.Rows[i].Cells[j] = cell
			if cell.Binding != nil {
				b := *cell.Binding
				out.Rows[i].Cells[j].Binding = &b
			}
			if len(cell.Runs) > 0 {
				out.Rows[i].Cells[j].Runs = append([]TextRun(nil), cell.Runs...)
			}
		}
	}
	return &out
}

// ElementByID returns a pointer to the element with id, or nil.
func (t *Template) ElementByID(id string) *Element {
	for i := range t.Elements {
		if t.Elements[i].ID == id {
			return &t.Elements[i]
		}
	}
	return nil
}
