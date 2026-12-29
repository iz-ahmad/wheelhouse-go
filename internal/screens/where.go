package screens

import (
	"context"
	"encoding/json/v2"
	"errors"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"

	"go.laravel.com/lang"

	"github.com/iz-ahmad/wheelhouse-go/internal/meta"
	"github.com/iz-ahmad/wheelhouse-go/internal/records"
)

// What one advanced filter may hold.
const (
	MostConditions      = 20
	MostDepth           = 3
	MostConditionValues = 50
	LongestWhere        = 2000
)

// The most related records a condition can ask about.
const mostCountedRelated = 1_000_000

// AppliedWhere names the records a picker's condition matched.
type AppliedWhere struct {
	Field   string
	Choices []Choice
}

var errUnreadable = errors.New("wheelhouse: the advanced filter can't be read")

var likeOperators = map[string]struct {
	like records.Like
	not  bool
}{
	"contains": {records.Contains, false}, "lacks": {records.Contains, true}, "starts": {records.Starts, false},
	"ends": {records.Ends, false}, "is": {records.Same, false}, "is_not": {records.Same, true},
}

// An expression is read whole or not at all: leaving out a part of it could
// show, or act on, more records than were asked for.
type expression struct {
	screen     *Screen
	fields     []Condition
	conditions int
	applied    []AppliedWhere
}

// where reads a request's advanced filter, such as
// {"all":[["name","contains","chair"],{"any":[["stock","between","..5"]]}]},
// against the fields the user may use.
func (s *Screen) where(ctx context.Context, text string) (*records.Where, []AppliedWhere, error) {
	if text == "" {
		return nil, nil, nil
	}
	refused := &Refused{Message: lang.Get(ctx, "This advanced filter can't be applied. Change it or clear it.")}
	var sent any
	// This decoder refuses a key given twice, where one would replace the other.
	if utf8.RuneCountInString(text) > LongestWhere || json.Unmarshal([]byte(text), &sent) != nil {
		return nil, nil, refused
	}
	fields, err := s.OfferedConditions(ctx)
	if err != nil {
		return nil, nil, err
	}

	e := &expression{screen: s, fields: fields}
	tree, err := e.group(ctx, sent, 1)
	switch {
	case errors.Is(err, errUnreadable):
		return nil, nil, refused
	case err != nil:
		return nil, nil, err
	}

	return &tree, e.applied, nil
}

// group reads {"all":[…]} or {"any":[…]}.
func (e *expression) group(ctx context.Context, sent any, depth int) (records.Where, error) {
	object, ok := sent.(map[string]any)
	if !ok || len(object) != 1 || depth > MostDepth {
		return records.Where{}, errUnreadable
	}
	all, isAll := object["all"]
	some, isAny := object["any"]
	if !isAll && !isAny {
		return records.Where{}, errUnreadable
	}
	group := records.Where{Any: isAny}
	if isAny {
		all = some
	}
	parts, ok := all.([]any)
	if !ok || len(parts) == 0 {
		return records.Where{}, errUnreadable
	}
	for _, part := range parts {
		var read records.Where
		var err error
		switch part := part.(type) {
		case []any:
			read, err = e.condition(ctx, part)
		default:
			read, err = e.group(ctx, part, depth+1)
		}
		if err != nil {
			return records.Where{}, err
		}
		group.Of = append(group.Of, read)
	}

	return group, nil
}

// condition reads [field, operator, value…].
func (e *expression) condition(ctx context.Context, sent []any) (records.Where, error) {
	e.conditions++
	if e.conditions > MostConditions || len(sent) < 2 || len(sent)-2 > MostConditionValues {
		return records.Where{}, errUnreadable
	}
	texts := make([]string, len(sent))
	for i, item := range sent {
		text, ok := item.(string)
		if !ok || utf8.RuneCountInString(text) > longestFilter || strings.ContainsRune(text, 0) {
			return records.Where{}, errUnreadable
		}
		texts[i] = text
	}
	name, operator, values := texts[0], texts[1], texts[2:]
	at := slices.IndexFunc(e.fields, func(c Condition) bool { return c.Name == name })
	if at < 0 || !slices.Contains(e.fields[at].Operators(), operator) {
		return records.Where{}, errUnreadable
	}
	field := e.fields[at]

	switch {
	case operator == "empty" || operator == "filled":
		if len(values) > 0 {
			return records.Where{}, errUnreadable
		}

		return e.emptiness(ctx, field, operator == "filled"), nil
	case field.Kind == selectKind:
		return chosenAmong(field, operator, values)
	case field.Kind == belongsToKind:
		return e.pickedAmong(ctx, field, operator, values)
	case len(values) != 1:
		return records.Where{}, errUnreadable
	}

	switch field.Kind {
	case textKind:
		how := likeOperators[operator]
		text := CleanSearch(values[0])
		if text == "" {
			return records.Where{}, errUnreadable
		}

		return leaf(records.Test{Match: records.Match{Column: field.Column.Name}, Text: text, Like: how.like, Not: how.not}), nil
	case booleanKind:
		match, choices := field.answered(values)
		if len(choices) == 0 {
			return records.Where{}, errUnreadable
		}

		return leaf(records.Test{Match: match}), nil
	case relatedKind:
		return counted(ctx, field, values[0])
	default:
		return ranged(field, operator == "outside", values)
	}
}

func leaf(test records.Test) records.Where { return records.Where{Test: &test} }

// A column that holds text is empty with an empty one too.
func (e *expression) emptiness(ctx context.Context, field Condition, filled bool) records.Where {
	match := records.Match{Column: field.Column.Name}
	if field.Kind == belongsToKind {
		// What points at a record the user can't see points at nothing.
		return leaf(records.Test{Match: match, Not: !filled, Held: &records.Held{
			By: field.Related.Source.WithTrash(), Scope: field.Related.Visible(ctx),
			ForeignKey: field.Relation.OwnerKey, AtLeast: 1,
		}})
	}
	family := field.Column.Family
	textual := (family == meta.Text || family == meta.Enum) && !uuidColumn(e.screen.Model, field.Column)

	return leaf(records.Test{Match: match, Null: true, Textual: textual, Not: filled})
}

func chosenAmong(field Condition, operator string, values []string) (records.Where, error) {
	match, choices := field.chosen(values)
	known := func(value string) bool {
		return slices.ContainsFunc(choices, func(c Choice) bool { return c.Value == value })
	}
	if len(values) == 0 || slices.ContainsFunc(values, func(v string) bool { return !known(v) }) {
		return records.Where{}, errUnreadable
	}

	return leaf(records.Test{Match: match, Not: operator == "none_of"}), nil
}

// pickedAmong leaves out of "any of" the records the user can't see, as a
// filter does. "None of" without one of them would widen the list.
func (e *expression) pickedAmong(ctx context.Context, field Condition, operator string, values []string) (records.Where, error) {
	owner, ok := field.Related.Model.Column(field.Relation.OwnerKey)
	if !ok {
		return records.Where{}, errUnreadable
	}
	var keys []any
	for _, value := range values {
		key, readable := parseKey(field.Related.Model, owner, value)
		if !readable {
			return records.Where{}, errUnreadable
		}
		if !slices.Contains(keys, key) {
			keys = append(keys, key)
		}
	}
	match, choices, err := field.picked(ctx, values)
	switch {
	case err != nil:
		return records.Where{}, err
	case len(choices) == 0, operator == "none_of" && len(choices) < len(keys):
		return records.Where{}, errUnreadable
	}
	e.applied = append(e.applied, AppliedWhere{Field: field.Name, Choices: choices})

	return leaf(records.Test{Match: match, Not: operator == "none_of"}), nil
}

// ranged reads "from..to". Money is compared in the field's currency, and what
// is in another one is outside every range.
func ranged(field Condition, outside bool, values []string) (records.Where, error) {
	match, choices := field.between(values)
	if len(choices) == 0 {
		return records.Where{}, errUnreadable
	}
	amount := leaf(records.Test{Match: match, Not: outside})
	if field.Currency == nil {
		return amount, nil
	}
	money := field.Filter
	unit := leaf(records.Test{Match: records.Match{Column: money.Currency.Name, In: []any{money.Filter.Currency}}, Not: outside})

	return records.Where{Any: outside, Of: []records.Where{amount, unit}}, nil
}

var wholeCount = regexp.MustCompile(`^[0-9]{1,7}$`)

// counted reads how many related records, as "n..m" with either end open.
func counted(ctx context.Context, field Condition, text string) (records.Where, error) {
	from, to, ok := strings.Cut(text, "..")
	if !ok || from == "" && to == "" {
		return records.Where{}, errUnreadable
	}
	read := func(text string) (int, bool) {
		if !wholeCount.MatchString(text) {
			return 0, false
		}
		n, err := strconv.Atoi(text)

		return n, err == nil && n <= mostCountedRelated
	}
	held := &records.Held{
		By: field.Related.Source, Scope: field.Related.Visible(ctx), ForeignKey: field.ForeignKey,
	}
	if from != "" {
		if held.AtLeast, ok = read(from); !ok {
			return records.Where{}, errUnreadable
		}
	}
	if to != "" {
		most, ok := read(to)
		if !ok {
			return records.Where{}, errUnreadable
		}
		held.AtMost = &most
	}

	return leaf(records.Test{Match: records.Match{Column: field.Local}, Held: held}), nil
}
