package weave

import (
	"slices"
	"strings"
)

// Analysis is a read-only measurement or review attached to a particular step.
type Analysis struct {
	Kind    string    `json:"kind"`
	Title   string    `json:"title"`
	Summary string    `json:"summary"`
	Columns []string  `json:"columns"`
	Rows    []Finding `json:"rows"`
	Notes   []string  `json:"notes,omitempty"`
}
type Finding struct {
	Ref    string   `json:"ref"`
	Status string   `json:"status"`
	Cells  []string `json:"cells"`
	URL    string   `json:"url,omitempty"`
}

func (a *Analysis) valid() bool {
	if a == nil {
		return true
	}
	if strings.TrimSpace(a.Kind) == "" || strings.TrimSpace(a.Title) == "" || len(a.Columns) < 2 || len(a.Columns) > 128 || a.Rows == nil {
		return false
	}
	for _, row := range a.Rows {
		if len(row.Cells) != len(a.Columns)-1 {
			return false
		}
	}
	return true
}

func (a *Analysis) Clone() *Analysis {
	if a == nil {
		return nil
	}
	n := *a
	n.Columns = slices.Clone(a.Columns)
	n.Notes = slices.Clone(a.Notes)
	n.Rows = slices.Clone(a.Rows)
	for i := range n.Rows {
		n.Rows[i].Cells = slices.Clone(n.Rows[i].Cells)
	}
	return &n
}
