package weave

import "slices"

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
