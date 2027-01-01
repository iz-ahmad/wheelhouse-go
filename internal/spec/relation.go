package spec

// Relation is one table of related records a resource lists.
type Relation struct {
	Name, Label string
	ReadOnly    bool
	// Pivot replaces the fields of the join row. Nil keeps the derived ones.
	Pivot []Field
}
