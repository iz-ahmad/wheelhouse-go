// Package api is the contract of the panel's JSON API: its endpoints and the
// shapes they take and answer with. openapi.json is generated from it by
// go run ./tools/openapi.
package api

import (
	"net/http"

	"github.com/iz-ahmad/wheelhouse-go/internal/spec"
)

type Meta struct {
	Version     string           `json:"version" required:"true" description:"The panel's version."`
	Brand       string           `json:"brand" required:"true" description:"What the panel calls itself."`
	Path        string           `json:"path" required:"true" description:"Where the panel is served."`
	Locale      string           `json:"locale" required:"true" description:"The request's language, such as en or pt-BR."`
	User        User             `json:"user" required:"true"`
	Navigation  []NavigationItem `json:"navigation" required:"true" nullable:"false" description:"The resources the user may open."`
	Preferences Preferences      `json:"preferences" required:"true"`
	Tasks       bool             `json:"tasks" required:"true" description:"There is work in the background to look at."`
}

type User struct {
	ID    string `json:"id" required:"true" description:"Keeps one user's drafts from another's."`
	Name  string `json:"name" required:"true"`
	Email string `json:"email" required:"true"`
}

type NavigationItem struct {
	Slug  string `json:"slug" required:"true"`
	Label string `json:"label" required:"true"`
	Icon  string `json:"icon" required:"true"`
	Group string `json:"group" required:"true" description:"The menu's heading, or empty."`
	Count bool   `json:"count" required:"true" description:"Whether to show how many records there are."`

	Singular  string   `json:"singular" required:"true" description:"What one record is called."`
	CanCreate bool     `json:"can_create" required:"true"`
	Actions   []Action `json:"actions" required:"true" nullable:"false" description:"The page actions the user may run."`
}

type Preferences struct {
	Theme     string `json:"theme" required:"true" enum:"system,light,dark"`
	Sidebar   string `json:"sidebar" required:"true" enum:"open,collapsed"`
	Shortcuts string `json:"shortcuts" required:"true" enum:"on,off" description:"Whether a single key runs a shortcut."`
}

type Counts struct {
	Counts map[string]Counted `json:"counts" required:"true" nullable:"false" description:"Records per resource."`
}

type Resource struct {
	Slug       string   `json:"slug" required:"true"`
	Label      string   `json:"label" required:"true"`
	Singular   string   `json:"singular" required:"true" description:"What one record is called."`
	CanCreate  bool     `json:"can_create" required:"true"`
	CanView    bool     `json:"can_view" required:"true" description:"Whether a title may link to its record."`
	Detail     bool     `json:"detail" required:"true" description:"Whether a record has a page to read it on."`
	Searchable bool     `json:"searchable" required:"true"`
	Sort       string   `json:"sort" required:"true" description:"The default order: a column, with - in front for descending."`
	PerPage    []int    `json:"per_page" required:"true" nullable:"false"`
	Paging     string   `json:"paging" required:"true" enum:"numbered,cursor" description:"Cursor pages have no numbers, only a next and a previous one."`
	Columns    []Column `json:"columns" required:"true" nullable:"false"`
	Filters    []Filter `json:"filters" required:"true" nullable:"false" description:"Those the user may use."`
	// Conditions are the fields of the advanced filter.
	Conditions []Condition `json:"conditions" required:"true" nullable:"false" description:"The fields of the advanced filter that the user may use. None means the list has no advanced filter."`
	Tabs       []Tab       `json:"tabs" required:"true" nullable:"false" description:"A list opens on the first."`
	Tables     []Table     `json:"tables" required:"true" nullable:"false" description:"The related records on a record's page, of resources the user may open."`

	Actions     []Action `json:"actions" required:"true" nullable:"false" description:"What may be done to a record; the record says which apply."`
	PageActions []Action `json:"page_actions" required:"true" nullable:"false" description:"Those the user may run, on no record."`
	CanDelete   bool     `json:"can_delete" required:"true" description:"Whether records may be deleted; the record says which."`
	BulkDelete  bool     `json:"bulk_delete" required:"true" description:"Whether a selection may be deleted."`
	CanExport   bool     `json:"can_export" required:"true" description:"Whether the list may be taken away as a file."`

	MostMatching int `json:"most_matching" required:"true" description:"The most records a run over all that match may take. More than 10,000 are queued."`

	Trash           bool `json:"trash" required:"true" description:"Whether deleting moves a record to the trash, the last tab."`
	CanRestore      bool `json:"can_restore" required:"true" description:"Whether records may be restored; the record says which."`
	CanForceDelete  bool `json:"can_force_delete" required:"true" description:"Whether records in the trash may be deleted for good."`
	BulkForceDelete bool `json:"bulk_force_delete" required:"true" description:"Whether a selection may be deleted for good."`
}

// Table is the records of one relationship. They are listed, created and saved
// through the related resource's endpoints with ?via={slug}/{name}/{key}.
type Table struct {
	Name     string   `json:"name" required:"true" description:"The relationship's."`
	Label    string   `json:"label" required:"true"`
	Slug     string   `json:"slug" required:"true" description:"The related resource's."`
	Singular string   `json:"singular" required:"true" description:"What one related record is called."`
	Creates  bool     `json:"creates" required:"true" description:"Whether a record can be created under the parent."`
	One      bool     `json:"one" required:"true" description:"Whether it holds one record at most."`
	Links    bool     `json:"links" required:"true" description:"Whether existing records can be attached and detached."`
	Hidden   []string `json:"hidden" required:"true" nullable:"false" description:"Columns that only name the parent."`
	Fixed    []string `json:"fixed" required:"true" nullable:"false" description:"Form fields the panel fills in itself."`
	KeyField string   `json:"key_field" required:"true" description:"The form field that holds the parent's key, or empty."`
	// The join row's own columns, named pivot.<column> as a list's cells are,
	// and the form that fills them.
	PivotColumns []Column `json:"pivot_columns" required:"true" nullable:"false" description:"The join row's columns, as a list's cells name them."`
	PivotForm    Form     `json:"pivot_form" required:"true" description:"What the join row holds. No fields when it holds nothing of its own."`
}

type RelationRequest struct {
	Resource string `path:"resource" required:"true" description:"A resource's slug."`
	Key      string `path:"key" required:"true" description:"The parent's key."`
	Relation string `path:"relation" required:"true" description:"A table's name."`
}

type LinkRequest struct {
	Resource string `path:"resource" required:"true" description:"A resource's slug."`
	Key      string `path:"key" required:"true" description:"The parent's key."`
	Relation string `path:"relation" required:"true" description:"A table's name."`
	Related  string `path:"related" required:"true" description:"A linked record's key."`
}

type LinkOptionsRequest struct {
	Resource string `path:"resource" required:"true" description:"A resource's slug."`
	Key      string `path:"key" required:"true" description:"The parent's key."`
	Relation string `path:"relation" required:"true" description:"A table's name."`
	Search   string `query:"search" maxLength:"100"`
}

type AttachInput struct {
	Keys   []string `json:"keys" required:"true" nullable:"false" minItems:"1" maxItems:"100" description:"The records to link."`
	Values Inputs   `json:"values,omitempty" description:"What each new join row holds, by input name."`
}

type DetachInput struct {
	Keys []string `json:"keys" required:"true" nullable:"false" minItems:"1" maxItems:"100" description:"The records to unlink."`
}

type LinkInput struct {
	Values Inputs `json:"values" required:"true" description:"The inputs to change, by name."`
}

type LinkValues struct {
	Title  string               `json:"title" required:"true" description:"The related record's."`
	Values map[string]FormValue `json:"values" required:"true" nullable:"false" description:"The join row's, by input name."`
}

type Filter struct {
	Name     string   `json:"name" required:"true"`
	Label    string   `json:"label" required:"true"`
	Kind     string   `json:"kind" required:"true" enum:"select,boolean,belongs_to,date_range,number_range"`
	Moment   bool     `json:"moment,omitempty" description:"A date range takes times, not days."`
	Options  []Choice `json:"options,omitempty" description:"A select's."`
	Currency string   `json:"currency,omitempty" description:"What a number range's amounts are in."`
}

// Condition is a field of the advanced filter.
type Condition struct {
	Name      string   `json:"name" required:"true"`
	Label     string   `json:"label" required:"true"`
	Kind      string   `json:"kind" required:"true" enum:"text,select,boolean,belongs_to,date_range,number_range,related"`
	Operators []string `json:"operators" required:"true" nullable:"false" description:"contains, lacks, starts, ends, is, is_not, any_of, none_of, between, outside, count, empty or filled."`
	Moment    bool     `json:"moment,omitempty" description:"A date range takes times, not days."`
	Options   []Choice `json:"options,omitempty" description:"A select's."`
	Currency  string   `json:"currency,omitempty" description:"What a number range's amounts are in."`
}

// AppliedWhere names the records a picker's condition matched.
type AppliedWhere struct {
	Field   string   `json:"field" required:"true"`
	Choices []Choice `json:"choices" required:"true" nullable:"false"`
}

type Tab struct {
	Name  string `json:"name" required:"true"`
	Label string `json:"label" required:"true"`
	Count bool   `json:"count" required:"true" description:"Whether to show how many records it has."`
}

type TabCounts struct {
	Counts map[string]Counted `json:"counts" required:"true" nullable:"false" description:"Records per tab, within what the user may see."`
}

type AppliedFilter struct {
	Name    string   `json:"name" required:"true"`
	Choices []Choice `json:"choices" required:"true" nullable:"false" description:"What was matched: each value of a select or a picker, or a range as it was read."`
}

type Column struct {
	Name     string `json:"name" required:"true"`
	Label    string `json:"label" required:"true"`
	Kind     string `json:"kind" required:"true" enum:"text,number,decimal,money,badge,boolean,date,datetime"`
	Help     string `json:"help" required:"true"`
	Sortable bool   `json:"sortable" required:"true"`
	Since    bool   `json:"since" required:"true" description:"Show how long ago the date was."`
	Hidden   bool   `json:"hidden" required:"true" description:"Left out until the reader turns it on."`
	Edits    string `json:"edits" required:"true" description:"The form's field that changes it here, or empty."`
	Blank    bool   `json:"blank" required:"true" description:"A toggle changed here also offers not set."`

	Totals []string `json:"totals" required:"true" nullable:"false" description:"What the footer shows of it: sum, avg, min, max or count."`
}

type View struct {
	ID    int64  `json:"id" required:"true"`
	Name  string `json:"name" required:"true"`
	Query string `json:"query" required:"true" description:"The list's address after the ?."`
}

type Views struct {
	Views   []View          `json:"views" required:"true" nullable:"false" description:"The user's own, by name."`
	Columns map[string]bool `json:"columns" required:"true" nullable:"false" description:"Columns the user shows or hides against the resource's choice."`
}

type ViewInput struct {
	Name  string `json:"name" required:"true" maxLength:"60"`
	Query string `json:"query" required:"true" maxLength:"2000"`
}

type ColumnChoice struct {
	Columns map[string]bool `json:"columns" required:"true" nullable:"false" description:"By column name: true shows one."`
}

type ViewRequest struct {
	Resource string `path:"resource" required:"true" description:"A resource's slug."`
	View     int64  `path:"view" required:"true" description:"A saved view's ID."`
}

type Records struct {
	Data    []Record `json:"data" required:"true" nullable:"false"`
	Page    int      `json:"page" required:"true"`
	PerPage int      `json:"per_page" required:"true"`
	Total   *int     `json:"total" required:"true" description:"Null when the resource doesn't count."`
	// The cursors are those of a list with cursor paging, null at its ends.
	NextCursor     *string `json:"next_cursor" required:"true"`
	PreviousCursor *string `json:"previous_cursor" required:"true"`
	// TotalCapped is set when the count stopped at Total.
	TotalCapped bool            `json:"total_capped" required:"true" description:"Whether there are more than total."`
	HasMore     bool            `json:"has_more" required:"true"`
	Sort        string          `json:"sort" required:"true" description:"The order used, or empty for a search's best match first."`
	Tab         string          `json:"tab" required:"true" description:"The tab used, or empty."`
	Filters     []AppliedFilter `json:"filters" required:"true" nullable:"false" description:"What narrowed the list. What it didn't know is left out."`
	Where       []AppliedWhere  `json:"where" required:"true" nullable:"false" description:"The records the advanced filter's pickers matched."`

	SearchFallback bool `json:"search_fallback" required:"true" description:"The search engine didn't answer, so these are plain text matches."`
}

type Record struct {
	Key   string          `json:"key" required:"true"`
	Cells map[string]Cell `json:"cells" required:"true" nullable:"false" description:"By column name."`
}

// Counted is how many records there are.
type Counted struct {
	Count int  `json:"count" required:"true"`
	More  bool `json:"more" required:"true" description:"Whether there are more than count, which then is where counting stopped."`
}

// Totals are of every record the list matches, by column.
type Totals struct {
	Data           map[string][]Total `json:"data" required:"true" nullable:"false"`
	SearchFallback bool               `json:"search_fallback" required:"true" description:"The search engine didn't answer, so these are of plain text matches."`
}

type Total struct {
	Of     string       `json:"of" required:"true" enum:"sum,avg,min,max,count"`
	Kind   string       `json:"kind" required:"true" enum:"number,decimal,money,date,datetime,text,badge,boolean" description:"How the values are written: the column's kind, or number for a count."`
	Values []TotalValue `json:"values" required:"true" nullable:"false" description:"One, or one for each currency."`
	More   bool         `json:"more" required:"true" description:"Some currencies were left out."`
}

// TotalValue is written as a cell of its column is, except that a count is a
// plain number.
type TotalValue struct {
	Value    *string `json:"value" required:"true" description:"Null when there is nothing to total."`
	Currency string  `json:"currency,omitempty"`
	Decimals *int    `json:"decimals,omitempty"`
}

type Cell struct {
	Value    *string `json:"value" required:"true" description:"Null when there is none, or the user may not see it."`
	Label    string  `json:"label,omitempty" description:"What a badge says."`
	Tone     string  `json:"tone,omitempty" enum:"neutral,positive,warning,negative,info"`
	Currency string  `json:"currency,omitempty" description:"Money's value is in the currency's minor units."`
	Decimals *int    `json:"decimals,omitempty" description:"How many of the value's digits are decimals, where that isn't ISO 4217's number."`
}

type Form struct {
	Singular string      `json:"singular" required:"true"`
	Drafts   bool        `json:"drafts" required:"true" description:"Whether the browser may keep what is typed."`
	Fields   []FormField `json:"fields" required:"true" nullable:"false" description:"In reading order."`
	Layout   FormNode    `json:"layout" required:"true"`
}

type FormField struct {
	Name         string     `json:"name" required:"true"`
	Label        string     `json:"label" required:"true"`
	Kind         string     `json:"kind" required:"true" enum:"text,textarea,email,number,decimal,money,select,toggle,date,datetime,belongs_to,belongs_to_many,morph_to"`
	Help         string     `json:"help" required:"true"`
	Placeholder  string     `json:"placeholder" required:"true"`
	Required     bool       `json:"required" required:"true"`
	ReadOnly     bool       `json:"read_only" required:"true"`
	OnlyOnCreate bool       `json:"only_on_create" required:"true"`
	Min          *float64   `json:"min,omitempty"`
	Max          *float64   `json:"max,omitempty"`
	Options      []Choice   `json:"options,omitempty" description:"A select's."`
	Currencies   []Currency `json:"currencies,omitempty" description:"What an amount may be in; absent for any."`
	Types        []Choice   `json:"types,omitempty" description:"The resources whose records a morph_to field takes, by slug."`
	// CurrencyInput is absent for an amount in one fixed currency.
	Create        string          `json:"create,omitempty" description:"The resource a picker's user may make a new record of."`
	CurrencyInput string          `json:"currency_input,omitempty" description:"The input that takes an amount's currency."`
	Default       *string         `json:"default,omitempty" description:"What a new record starts with."`
	Blank         bool            `json:"blank" required:"true" description:"A toggle also offers not set."`
	BlankOnNew    bool            `json:"blank_on_new" required:"true" description:"A toggle offers not set for a new record, which the database then fills."`
	VisibleWhen   *spec.Condition `json:"visible_when,omitempty"`
}

type Choice struct {
	Value string `json:"value" required:"true"`
	Label string `json:"label" required:"true"`
}

type Currency struct {
	Code     string `json:"code" required:"true"`
	Decimals int    `json:"decimals" required:"true"`
}

// Detail is the page a record is read on.
type Detail struct {
	Singular string   `json:"singular" required:"true" description:"What one record is called."`
	Columns  []Column `json:"columns" required:"true" nullable:"false" description:"In reading order."`
	Layout   FormNode `json:"layout" required:"true"`
}

type FormNode struct {
	Kind     string     `json:"kind" required:"true" enum:"field,column,stack,grid,section,tabs,tab,side"`
	Title    string     `json:"title,omitempty"`
	Columns  int        `json:"columns,omitempty"`
	Field    string     `json:"field,omitempty" description:"A field's name."`
	Column   string     `json:"column,omitempty" description:"A column's name, on a detail page."`
	Children []FormNode `json:"children,omitempty"`
}

type RecordDetail struct {
	Key       string               `json:"key" required:"true"`
	Title     string               `json:"title" required:"true"`
	Version   string               `json:"version" required:"true" description:"Sent back as _version with a save."`
	Values    map[string]FormValue `json:"values" required:"true" nullable:"false" description:"By input name."`
	CanUpdate bool                 `json:"can_update" required:"true"`
	CanDelete bool                 `json:"can_delete" required:"true"`
	Actions   []string             `json:"actions" required:"true" nullable:"false" description:"The actions the user may run on it now."`

	CanRestore     bool            `json:"can_restore" required:"true" description:"Whether it may be taken out of the trash, or put back there after deleting."`
	CanForceDelete bool            `json:"can_force_delete" required:"true"`
	DeletedAt      *string         `json:"deleted_at,omitempty" description:"When it was moved to the trash; left out for a live record."`
	Cells          map[string]Cell `json:"cells,omitempty" nullable:"false" description:"What the detail page shows, by column; left out without one."`
}

type FormValue struct {
	Value  *string `json:"value" required:"true" description:"Null when the field is empty."`
	Label  string  `json:"label,omitempty" description:"The related record's title."`
	Hidden bool    `json:"hidden,omitempty" description:"It points at a record the user may not see."`
	// A many-to-many field has these in place of a value.
	Values  []string `json:"values,omitempty" description:"The keys it holds, among the records the user may see."`
	Options []Choice `json:"options,omitempty" description:"The records of those keys, by their titles."`
	Over    bool     `json:"over,omitempty" description:"It holds too many to change in the form."`
}

type Created struct {
	Key string `json:"key" required:"true"`
}

// Inputs are a form's values by input name, with _version on an update.
type Inputs map[string]Input

// Input is one input's value: text, nothing, or the keys of a many-to-many
// field.
type Input struct{}

// JSONSchemaBytes is the schema of an Input.
func (Input) JSONSchemaBytes() ([]byte, error) {
	return []byte(`{"oneOf":[{"type":["string","null"]},{"type":"array","items":{"type":"string"}}]}`), nil
}

// Conflict is the answer to a save of a record that changed since it was read.
type Conflict struct {
	Message string       `json:"message" required:"true"`
	Current RecordDetail `json:"current" required:"true"`
}

// FieldEdit is one field's new value. Values and Was hold the field's inputs,
// its own and its currency's: what to save, and what the person saw.
type FieldEdit struct {
	Field  string             `json:"field" required:"true"`
	Values map[string]*string `json:"values" required:"true" nullable:"false" description:"By input name."`
	Was    map[string]*string `json:"was" required:"true" nullable:"false" description:"The same inputs, as they were shown."`
}

// FieldConflict is the answer to an edit of a value changed since it was seen.
type FieldConflict struct {
	Message string               `json:"message" required:"true"`
	Values  map[string]FormValue `json:"values" required:"true" nullable:"false" description:"What the field's inputs have now."`
}

type Options struct {
	Options []Choice `json:"options" required:"true" nullable:"false"`
	More    bool     `json:"more" required:"true" description:"Whether a search would find others."`
}

type KeyRequest struct {
	Resource string `path:"resource" required:"true" description:"A resource's slug."`
	Key      string `path:"key" required:"true" description:"A record's key."`
}

type OptionsRequest struct {
	Resource string `path:"resource" required:"true" description:"A resource's slug."`
	Field    string `path:"field" required:"true" description:"A relationship field's name."`
	Type     string `query:"type" maxLength:"100" description:"For a morph_to field, the resource whose records to search."`
	Search   string `query:"search" maxLength:"100"`
}

type FilterOptionsRequest struct {
	Resource string `path:"resource" required:"true" description:"A resource's slug."`
	Filter   string `path:"filter" required:"true" description:"The name of a relationship filter, or of a relationship condition."`
	Search   string `query:"search" maxLength:"100"`
}

type ResourceRequest struct {
	Resource string `path:"resource" required:"true" description:"A resource's slug."`
}

type RecordsRequest struct {
	Resource string `path:"resource" required:"true" description:"A resource's slug."`
	Page     int    `query:"page" minimum:"1"`
	Cursor   string `query:"cursor" maxLength:"2000" description:"Where to start, for cursor paging. One that can't be read gives the first page."`
	PerPage  int    `query:"per_page" description:"Another size than the resource's means 25."`
	Sort     string `query:"sort" description:"A sortable column, with - in front for descending."`
	Search   string `query:"search" maxLength:"100"`
	Tab      string `query:"tab" description:"A tab's name."`
	// Each is a filter's name, a colon and a value.
	Filter []string `query:"filter" maxItems:"100" description:"Each name:value, repeated. A range is name:from..to."`
	Where  string   `query:"where" maxLength:"2000" description:"The advanced filter as JSON. One that can't be applied whole is refused."`
	Via    string   `query:"via" description:"A parent's relationship, as {slug}/{name}/{key}: only its records. The tab the list opens on doesn't apply."`
}

type CreateRequest struct {
	Resource string `path:"resource" required:"true" description:"A resource's slug."`
	Via      string `query:"via" description:"A parent's relationship, as {slug}/{name}/{key}: the record is created under it."`
}

type UpdateRequest struct {
	Resource string `path:"resource" required:"true" description:"A resource's slug."`
	Key      string `path:"key" required:"true" description:"A record's key."`
	Via      string `query:"via" description:"A parent's relationship, as {slug}/{name}/{key}: the record has to be one of its."`
}

type TotalsRequest struct {
	Resource string   `path:"resource" required:"true" description:"A resource's slug."`
	Search   string   `query:"search" maxLength:"100"`
	Tab      string   `query:"tab" description:"A tab's name."`
	Filter   []string `query:"filter" maxItems:"100" description:"Each name:value, repeated. A range is name:from..to."`
	Where    string   `query:"where" maxLength:"2000" description:"The advanced filter as JSON. One that can't be applied whole is refused."`
}

type ExportRequest struct {
	Resource string   `path:"resource" required:"true" description:"A resource's slug."`
	Search   string   `query:"search" maxLength:"100"`
	Tab      string   `query:"tab" description:"A tab's name."`
	Filter   []string `query:"filter" maxItems:"100" description:"Each name:value, repeated. A range is name:from..to."`
	Sort     string   `query:"sort" description:"A column, with - in front for descending."`
	Where    string   `query:"where" maxLength:"2000" description:"The advanced filter as JSON. One that can't be applied whole is refused."`
}

// ExportInput is what to write of the list the query names.
type ExportInput struct {
	Format  string   `json:"format" required:"true" enum:"csv,xlsx"`
	Columns []string `json:"columns,omitempty" maxItems:"200" description:"By name. None means those the list shows at first."`
	Keys    []string `json:"keys,omitempty" maxItems:"100" description:"A selection. Then only the tab and the order count."`
}

// Export is a file that a worker writes for the user.
type Export struct {
	ID        int64  `json:"id" required:"true"`
	Resource  string `json:"resource" required:"true" description:"The resource's slug."`
	Label     string `json:"label" required:"true"`
	Format    string `json:"format" required:"true" enum:"csv,xlsx"`
	Name      string `json:"name" required:"true" description:"What the file is saved as."`
	State     string `json:"state" required:"true" enum:"waiting,running,ready,failed"`
	Problem   string `json:"problem" required:"true" description:"Why it failed, or empty."`
	Done      int    `json:"done" required:"true" description:"Records written so far."`
	Total     int    `json:"total" required:"true" description:"Records to write, or 0 while it isn't known."`
	Size      int64  `json:"size" required:"true" description:"Bytes of the ready file."`
	ExpiresAt string `json:"expiresAt" required:"true" format:"date-time"`
	CreatedAt string `json:"createdAt" required:"true" format:"date-time"`
	Slow      bool   `json:"slow" required:"true" description:"It has waited over a minute for a worker."`
}

type Exports struct {
	Exports []Export `json:"exports" required:"true" nullable:"false"`
}

type ExportFileRequest struct {
	Export int64 `path:"export"`
}

type SearchRequest struct {
	Search string `query:"search" maxLength:"100"`
}

type SearchHit struct {
	Key    string `json:"key" required:"true"`
	Title  string `json:"title" required:"true"`
	Detail string `json:"detail" required:"true" description:"More about the record, or empty."`
}

type SearchGroup struct {
	Slug  string      `json:"slug" required:"true"`
	Label string      `json:"label" required:"true"`
	Hits  []SearchHit `json:"hits" required:"true" nullable:"false"`
	More  bool        `json:"more" required:"true" description:"Whether the resource's list has more matches."`
	// A list opens on its first tab, which may not show every match.
	Tab     string `json:"tab,omitempty" description:"The tab on which the list shows every match."`
	Partial bool   `json:"partial,omitempty" description:"The list has no tab that shows every match."`
}

type SearchResults struct {
	Groups  []SearchGroup `json:"groups" required:"true" nullable:"false"`
	Missing []string      `json:"missing" required:"true" nullable:"false" description:"The resources that couldn't be searched."`
}

// Action is something a resource can do beyond reading and writing records.
type Action struct {
	Name    string `json:"name" required:"true"`
	Label   string `json:"label" required:"true"`
	Icon    string `json:"icon" required:"true"`
	Confirm string `json:"confirm" required:"true" description:"What to ask before it runs, or empty."`
	Danger  bool   `json:"danger" required:"true"`
	Form    bool   `json:"form" required:"true" description:"Whether it asks for inputs."`
	Bulk    bool   `json:"bulk" required:"true" description:"Whether it runs on a selection."`
	Queue   bool   `json:"queue" required:"true" description:"Whether it can run on more records than a request holds."`
}

type ActionResult struct {
	Message string `json:"message" required:"true"`
	To      string `json:"to" required:"true" description:"A page of the panel, such as products/12, a path on this site, or empty."`
}

// Selection names the records to act on: _keys or _matching, never both. An
// action's inputs sit beside them.
type Selection struct {
	Keys     []string  `json:"_keys,omitempty" maxItems:"100"`
	Matching *Matching `json:"_matching,omitempty"`
}

// Matching is every record a list shows.
type Matching struct {
	Tab    string   `json:"tab,omitempty"`
	Search string   `json:"search,omitempty" maxLength:"100"`
	Filter []string `json:"filter,omitempty" maxItems:"100"`
	Where  string   `json:"where,omitempty" maxLength:"2000" description:"The advanced filter as JSON."`
	Count  int      `json:"count" required:"true" maximum:"100000" description:"How many there were when the person confirmed. Only a queued run takes more than 10,000."`
	Left   int      `json:"left" required:"true" description:"How many of them are still to do."`
	After  string   `json:"after,omitempty" maxLength:"255" description:"The next of the last answer."`
}

type BulkResult struct {
	Done          int           `json:"done" required:"true"`
	NotApplicable int           `json:"not_applicable" required:"true"`
	Gone          int           `json:"gone" required:"true"`
	Failures      []BulkFailure `json:"failures" required:"true" nullable:"false"`
	Handled       int           `json:"handled" required:"true" description:"How many records this part dealt with."`
	Rest          []string      `json:"rest" required:"true" nullable:"false" description:"Keys sent and not reached in time."`
	Next          string        `json:"next" required:"true" description:"Send as after to go on with all that match, or empty."`
	Stopped       bool          `json:"stopped" required:"true" description:"An unexpected error ended the run."`
}

type BulkFailure struct {
	Key     string `json:"key" required:"true"`
	Title   string `json:"title" required:"true" description:"Empty for a record the user may not view."`
	Message string `json:"message" required:"true"`
}

// Recounted is the answer to a run over all that match when their number is
// no longer the one confirmed.
type Recounted struct {
	Message string `json:"message" required:"true"`
	Count   int    `json:"count" required:"true"`
}

// Run is an action or a delete that a worker does over many records for the
// user.
type Run struct {
	ID            int64         `json:"id" required:"true"`
	Resource      string        `json:"resource" required:"true" description:"The resource's slug."`
	Label         string        `json:"label" required:"true"`
	Action        string        `json:"action" required:"true" description:"An action's name, or delete, restore or force-delete."`
	ActionLabel   string        `json:"action_label" required:"true"`
	State         string        `json:"state" required:"true" enum:"waiting,running,done,stopped,failed"`
	Problem       string        `json:"problem" required:"true" description:"Why it stopped or failed, or empty."`
	Total         int           `json:"total" required:"true" description:"How many records were confirmed."`
	Handled       int           `json:"handled" required:"true" description:"How many it has been through."`
	Done          int           `json:"done" required:"true"`
	NotApplicable int           `json:"not_applicable" required:"true"`
	Gone          int           `json:"gone" required:"true"`
	Refused       int           `json:"refused" required:"true"`
	Failed        int           `json:"failed" required:"true"`
	Refusals      []BulkFailure `json:"refusals" required:"true" nullable:"false" description:"Some of those refused or failed."`
	CreatedAt     string        `json:"createdAt" required:"true" format:"date-time"`
	Slow          bool          `json:"slow" required:"true" description:"It has waited over a minute for a worker, or not moved for two."`
}

type Runs struct {
	Runs []Run `json:"runs" required:"true" nullable:"false"`
}

type RunRequest struct {
	Run int64 `path:"run"`
}

type ActionRequest struct {
	Resource string `path:"resource" required:"true" description:"A resource's slug."`
	Action   string `path:"action" required:"true" description:"An action's name."`
}

type RecordActionRequest struct {
	Resource string `path:"resource" required:"true" description:"A resource's slug."`
	Key      string `path:"key" required:"true" description:"A record's key."`
	Action   string `path:"action" required:"true" description:"An action's name."`
}

type ActionOptionsRequest struct {
	Resource string `path:"resource" required:"true" description:"A resource's slug."`
	Action   string `path:"action" required:"true" description:"An action's name."`
	Field    string `path:"field" required:"true" description:"A relationship field's name."`
	Search   string `query:"search" maxLength:"100"`
}

// ErrorBody has the framework's error shape.
type ErrorBody struct {
	Message string              `json:"message" required:"true"`
	Errors  map[string][]string `json:"errors,omitempty" description:"What is wrong with each input, on 422."`
}

type Operation struct {
	Method string
	// Path is below {path}/api/v1.
	Path    string
	ID      string
	Summary string
	// Request is a sample of what the endpoint takes, if anything.
	Request any
	// Body is a sample of a body the Request doesn't describe.
	Body any
	// Live answers Precognition checks.
	Live bool
	// Status is the success status.
	Status int
	// Response is a sample of the success body's type, if there is one.
	Response any
	// Accepted is a sample of what a 202 answers, for work left to a worker.
	Accepted any
	// Files are the content types of a success that is a file.
	Files []string
	// Errors are the statuses it can fail with, besides 401 and 403.
	Errors []int
}

func exportedTypes() []string {
	return []string{"text/csv", "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet"}
}

func Operations() []Operation {
	ok, missing, invalid := http.StatusOK, http.StatusNotFound, http.StatusUnprocessableEntity
	created, gone, stale := http.StatusCreated, http.StatusNoContent, http.StatusConflict

	return []Operation{
		{Method: http.MethodGet, Path: "/meta", ID: "meta", Summary: "Describe the panel, the user and the menu.", Status: ok, Response: Meta{}},
		{Method: http.MethodGet, Path: "/search", ID: "search", Summary: "Search the records of every resource.", Request: SearchRequest{}, Status: ok, Response: SearchResults{}, Errors: []int{invalid, http.StatusTooManyRequests}},
		{Method: http.MethodGet, Path: "/counts", ID: "counts", Summary: "Count the records shown in the menu.", Status: ok, Response: Counts{}},
		{Method: http.MethodGet, Path: "/resources/{resource}", ID: "resource", Summary: "Describe a resource's list.", Request: ResourceRequest{}, Status: ok, Response: Resource{}, Errors: []int{missing}},
		{Method: http.MethodGet, Path: "/resources/{resource}/records", ID: "records", Summary: "List a resource's records.", Request: RecordsRequest{}, Status: ok, Response: Records{}, Errors: []int{missing, invalid, http.StatusTooManyRequests}},
		{Method: http.MethodGet, Path: "/resources/{resource}/matching", ID: "matching", Summary: "Count what a run over all that match would act on, up to the most it may take.", Request: TotalsRequest{}, Status: ok, Response: Counted{}, Errors: []int{missing, invalid, http.StatusServiceUnavailable, http.StatusTooManyRequests}},
		{Method: http.MethodGet, Path: "/resources/{resource}/totals", ID: "totals", Summary: "Total the columns that ask for it.", Request: TotalsRequest{}, Status: ok, Response: Totals{}, Errors: []int{missing, invalid, http.StatusTooManyRequests}},
		{Method: http.MethodPost, Path: "/resources/{resource}/export", ID: "export", Summary: "Write what a list shows to a file.", Request: ExportRequest{}, Body: ExportInput{}, Status: ok, Files: exportedTypes(), Accepted: Export{}, Errors: []int{missing, invalid, http.StatusServiceUnavailable, http.StatusTooManyRequests}},
		{Method: http.MethodGet, Path: "/exports", ID: "exports", Summary: "List the user's exports.", Status: ok, Response: Exports{}, Errors: []int{missing}},
		{Method: http.MethodDelete, Path: "/exports/{export}", ID: "removeExport", Summary: "Delete an export, stopping one that is being written.", Request: ExportFileRequest{}, Status: gone, Errors: []int{missing}},
		{Method: http.MethodGet, Path: "/exports/{export}/file", ID: "exportFile", Summary: "Download a ready export.", Request: ExportFileRequest{}, Status: ok, Files: exportedTypes(), Errors: []int{missing}},
		{Method: http.MethodGet, Path: "/resources/{resource}/detail", ID: "detail", Summary: "Describe the page a record is read on.", Request: ResourceRequest{}, Status: ok, Response: Detail{}, Errors: []int{missing}},
		{Method: http.MethodGet, Path: "/resources/{resource}/form", ID: "form", Summary: "Describe a resource's form.", Request: ResourceRequest{}, Status: ok, Response: Form{}, Errors: []int{missing}},
		{Method: http.MethodPost, Path: "/resources/{resource}/records", ID: "create", Summary: "Create a record.", Request: CreateRequest{}, Body: Inputs{}, Live: true, Status: created, Response: Created{}, Errors: []int{missing, invalid, http.StatusTooManyRequests}},
		{Method: http.MethodGet, Path: "/resources/{resource}/records/{key}", ID: "record", Summary: "Read a record.", Request: KeyRequest{}, Status: ok, Response: RecordDetail{}, Errors: []int{missing}},
		{Method: http.MethodPut, Path: "/resources/{resource}/records/{key}", ID: "update", Summary: "Save a record.", Request: UpdateRequest{}, Body: Inputs{}, Live: true, Status: ok, Response: RecordDetail{}, Errors: []int{missing, stale, invalid, http.StatusTooManyRequests}},
		{Method: http.MethodPatch, Path: "/resources/{resource}/records/{key}", ID: "editField", Summary: "Change one field of a record.", Request: KeyRequest{}, Body: FieldEdit{}, Status: ok, Response: RecordDetail{}, Errors: []int{missing, stale, invalid, http.StatusTooManyRequests}},
		{Method: http.MethodDelete, Path: "/resources/{resource}/records/{key}", ID: "delete", Summary: "Delete a record.", Request: KeyRequest{}, Status: gone, Errors: []int{missing, invalid, http.StatusTooManyRequests}},
		{Method: http.MethodGet, Path: "/resources/{resource}/trash/{key}", ID: "trashed", Summary: "Read a record in the trash.", Request: KeyRequest{}, Status: ok, Response: RecordDetail{}, Errors: []int{missing}},
		{Method: http.MethodPost, Path: "/resources/{resource}/trash/{key}/restore", ID: "restore", Summary: "Take a record out of the trash.", Request: KeyRequest{}, Status: gone, Errors: []int{missing, invalid, http.StatusTooManyRequests}},
		{Method: http.MethodDelete, Path: "/resources/{resource}/trash/{key}", ID: "forceDelete", Summary: "Delete a record in the trash for good.", Request: KeyRequest{}, Status: gone, Errors: []int{missing, invalid, http.StatusTooManyRequests}},
		{Method: http.MethodPost, Path: "/resources/{resource}/records/{key}/relations/{relation}/attach", ID: "attach", Summary: "Link records to a parent.", Request: RelationRequest{}, Body: AttachInput{}, Status: gone, Errors: []int{missing, invalid, http.StatusTooManyRequests}},
		{Method: http.MethodPost, Path: "/resources/{resource}/records/{key}/relations/{relation}/detach", ID: "detach", Summary: "Unlink records from a parent.", Request: RelationRequest{}, Body: DetachInput{}, Status: gone, Errors: []int{missing, invalid, http.StatusTooManyRequests}},
		{Method: http.MethodGet, Path: "/resources/{resource}/records/{key}/relations/{relation}/links/{related}", ID: "linkValues", Summary: "Read what a join row holds.", Request: LinkRequest{}, Status: ok, Response: LinkValues{}, Errors: []int{missing, invalid}},
		{Method: http.MethodPatch, Path: "/resources/{resource}/records/{key}/relations/{relation}/links/{related}", ID: "editLink", Summary: "Change what a join row holds.", Request: LinkRequest{}, Body: LinkInput{}, Status: gone, Errors: []int{missing, invalid, http.StatusTooManyRequests}},
		{Method: http.MethodGet, Path: "/resources/{resource}/records/{key}/relations/{relation}/options", ID: "linkOptions", Summary: "Search the records that can still be linked.", Request: LinkOptionsRequest{}, Status: ok, Response: Options{}, Errors: []int{missing, invalid, http.StatusTooManyRequests}},
		{Method: http.MethodGet, Path: "/resources/{resource}/options/{field}", ID: "options", Summary: "Search the records a relationship may point at.", Request: OptionsRequest{}, Status: ok, Response: Options{}, Errors: []int{missing, invalid, http.StatusTooManyRequests}},
		{Method: http.MethodGet, Path: "/resources/{resource}/actions/{action}/form", ID: "actionForm", Summary: "Describe what an action asks for.", Request: ActionRequest{}, Status: ok, Response: Form{}, Errors: []int{missing}},
		{Method: http.MethodGet, Path: "/resources/{resource}/actions/{action}/options/{field}", ID: "actionOptions", Summary: "Search the records an action's field may point at.", Request: ActionOptionsRequest{}, Status: ok, Response: Options{}, Errors: []int{missing, invalid, http.StatusTooManyRequests}},
		{Method: http.MethodPost, Path: "/resources/{resource}/records/{key}/actions/{action}", ID: "runAction", Summary: "Run an action on a record.", Request: RecordActionRequest{}, Body: Inputs{}, Live: true, Status: ok, Response: ActionResult{}, Errors: []int{missing, invalid, http.StatusTooManyRequests}},
		{Method: http.MethodPost, Path: "/resources/{resource}/actions/{action}", ID: "startAction", Summary: "Run a page action.", Request: ActionRequest{}, Body: Inputs{}, Live: true, Status: ok, Response: ActionResult{}, Errors: []int{missing, invalid, http.StatusTooManyRequests}},
		{Method: http.MethodPost, Path: "/resources/{resource}/actions/{action}/selection", ID: "runSelection", Summary: "Run an action, or delete, on many records.", Request: ActionRequest{}, Body: Selection{}, Status: ok, Response: BulkResult{}, Errors: []int{missing, stale, invalid, http.StatusServiceUnavailable, http.StatusTooManyRequests}},
		{Method: http.MethodPost, Path: "/resources/{resource}/actions/{action}/queue", ID: "queueSelection", Summary: "Run an action, or delete, on more than 10,000 records in the background.", Request: ActionRequest{}, Body: Selection{}, Status: http.StatusAccepted, Response: Run{}, Errors: []int{missing, stale, invalid, http.StatusServiceUnavailable, http.StatusTooManyRequests}},
		{Method: http.MethodGet, Path: "/runs", ID: "runs", Summary: "List the user's runs.", Status: ok, Response: Runs{}},
		{Method: http.MethodPost, Path: "/runs/{run}/stop", ID: "stopRun", Summary: "Stop a run at the record it is on.", Request: RunRequest{}, Status: gone, Errors: []int{missing}},
		{Method: http.MethodDelete, Path: "/runs/{run}", ID: "removeRun", Summary: "Remove a run that is over.", Request: RunRequest{}, Status: gone, Errors: []int{missing, stale}},
		{Method: http.MethodGet, Path: "/resources/{resource}/tabs", ID: "tabCounts", Summary: "Count the records of each tab.", Request: ResourceRequest{}, Status: ok, Response: TabCounts{}, Errors: []int{missing}},
		{Method: http.MethodGet, Path: "/resources/{resource}/filters/{filter}/options", ID: "filterOptions", Summary: "Search the records a filter may narrow by.", Request: FilterOptionsRequest{}, Status: ok, Response: Options{}, Errors: []int{missing, invalid, http.StatusTooManyRequests}},
		{Method: http.MethodGet, Path: "/resources/{resource}/views", ID: "views", Summary: "Read the user's saved views and column choices.", Request: ResourceRequest{}, Status: ok, Response: Views{}, Errors: []int{missing}},
		{Method: http.MethodPost, Path: "/resources/{resource}/views", ID: "addView", Summary: "Save a view.", Request: ResourceRequest{}, Body: ViewInput{}, Status: created, Response: View{}, Errors: []int{missing, invalid}},
		{Method: http.MethodPut, Path: "/resources/{resource}/views/{view}", ID: "changeView", Summary: "Rename or replace a view.", Request: ViewRequest{}, Body: ViewInput{}, Status: ok, Response: View{}, Errors: []int{missing, invalid}},
		{Method: http.MethodDelete, Path: "/resources/{resource}/views/{view}", ID: "removeView", Summary: "Delete a view.", Request: ViewRequest{}, Status: gone, Errors: []int{missing}},
		{Method: http.MethodPut, Path: "/resources/{resource}/columns", ID: "columns", Summary: "Remember which columns the user sees.", Request: ResourceRequest{}, Body: ColumnChoice{}, Status: gone, Errors: []int{missing}},
		{Method: http.MethodPut, Path: "/preferences", ID: "preferences", Summary: "Remember the user's theme, sidebar and shortcuts.", Request: Preferences{}, Status: http.StatusNoContent, Errors: []int{invalid}},
	}
}
