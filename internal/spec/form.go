package spec

// Condition says when a field of a form is shown.
type Condition struct {
	Op    string `json:"op"` // eq, ne, in, gt, gte, lt, lte, empty, and, or, not
	Field string `json:"field,omitempty"`
	// Values are as written in Go; Texts are the same as text, filled at startup.
	Values []any       `json:"-"`
	Texts  []string    `json:"values,omitempty"`
	Of     []Condition `json:"of,omitempty"`
}
