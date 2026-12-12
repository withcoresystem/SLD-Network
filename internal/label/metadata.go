package label

import "time"

// Metadata stores optional, non-rendered document information.
type Metadata struct {
	Description string            `json:"description,omitempty"`
	Author      string            `json:"author,omitempty"`
	Company     string            `json:"company,omitempty"`
	Department  string            `json:"department,omitempty"`
	Tags        []string          `json:"tags,omitempty"`
	Revision    string            `json:"revision,omitempty"`
	Notes       string            `json:"notes,omitempty"`
	CreatedAt   string            `json:"createdAt,omitempty"`
	ModifiedAt  string            `json:"modifiedAt,omitempty"`
	Custom      map[string]string `json:"custom,omitempty"`
}

// EnsureMetadata returns the document metadata, creating it when absent.
func EnsureMetadata(t *Template) *Metadata {
	if t.Metadata == nil {
		t.Metadata = &Metadata{}
	}
	return t.Metadata
}

// TouchMetadata fills creation time and updates the modification time. It is
// called when a document is saved, not while editing.
func TouchMetadata(t *Template, now time.Time) {
	if t == nil {
		return
	}
	m := EnsureMetadata(t)
	stamp := now.UTC().Format(time.RFC3339)
	if m.CreatedAt == "" {
		m.CreatedAt = stamp
	}
	m.ModifiedAt = stamp
	if t.SchemaVersion < 2 {
		t.SchemaVersion = 2
	}
}
