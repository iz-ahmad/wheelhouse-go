package spec

// FilterKind is how a filter is chosen and matched.
type FilterKind string

const (
	SelectFilter      FilterKind = "select"
	BooleanFilter     FilterKind = "boolean"
	BelongsToFilter   FilterKind = "belongs_to"
	DateRangeFilter   FilterKind = "date_range"
	NumberRangeFilter FilterKind = "number_range"
)

// Filter is what a list can be narrowed by.
type Filter struct {
	Name, Label string
	Kind        FilterKind
	Options     []any
	Labels      map[any]string
	Currency    string
	// Cents says a money integer is stored as number.Cents reads it.
	Cents bool
}
