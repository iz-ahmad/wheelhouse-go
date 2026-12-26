package wheelhouse

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"reflect"
	"strings"

	"go.laravel.com/auth"
	"go.laravel.com/console"
	"go.laravel.com/db"
	"go.laravel.com/hash"
	"go.laravel.com/urls"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"

	"github.com/iz-ahmad/wheelhouse-go/internal/meta"
	"github.com/iz-ahmad/wheelhouse-go/internal/records"
)

// makeUser is wheelhouse:make-user.
type makeUser[U auth.Authenticatable] struct {
	panel *Panel[U]

	login, name, email   string
	passwordStdin, grant bool
	// capitals is an account whose stored email signing in can't match.
	capitals bool
}

func (*makeUser[U]) Name() string { return "wheelhouse:make-user" }

func (*makeUser[U]) Description() string {
	return "Create a user who can sign in to the panel, or let an existing one in"
}

// A password is never an option: options stay in the shell's history.
func (m *makeUser[U]) Flags(flags *flag.FlagSet) {
	flags.StringVar(&m.login, "login", "", "What the user signs in by, such as their email")
	flags.StringVar(&m.name, "name", "", "The user's name")
	flags.StringVar(&m.email, "email", "", "The user's email, when users sign in by something else")
	flags.BoolVar(&m.passwordStdin, "password-stdin", false, "Read the password from standard input")
	flags.BoolVar(&m.grant, "grant", false, "Let an existing user open the panel")
}

func (m *makeUser[U]) Run(ctx context.Context, c *console.Console) error {
	model, err := meta.Of(reflect.TypeFor[U]())
	if err != nil {
		return err
	}
	m.capitals = false
	column := m.panel.gate.door.Username
	for _, needed := range []string{column, "password"} {
		if !fillable(model, needed) {
			return fail(c, fmt.Sprintf("%s has no %s column. Create the user in your application's own code.", model.Type.Name(), needed))
		}
	}

	login := m.login
	if column == "email" {
		if login != "" && m.email != "" && login != m.email {
			c.Error("Pass --login or --email, not both: users sign in by email.")

			return console.Exit(2)
		}
		if login == "" {
			login = m.email
		}
	}
	login, err = ask(ctx, c, column, login, column == "email")
	if err != nil {
		return err
	}

	user, login, err := m.find(ctx, c, column, login)
	if err != nil {
		return err
	}
	if user != nil {
		return m.letIn(ctx, c, model, user, login)
	}

	return m.create(ctx, c, model, column, login)
}

// find reads the account that holds the login, whatever the application's own
// user provider hides.
func (m *makeUser[U]) find(ctx context.Context, c *console.Console, column, typed string) (*U, string, error) {
	login := typed
	// Signing in lowercases an email.
	if column == "email" {
		login = strings.ToLower(typed)
	}
	user, err := auth.ModelUsers[U]{Username: column}.FindForLogin(ctx, login)
	if err != nil || user != nil || column != "email" {
		return user, login, err
	}
	user, err = records.Folded[U](ctx, column, login)
	if err == nil && user != nil {
		m.capitals = true
		c.Warn("Signing in lowercases the email, and this account's is stored with capitals. Change it to " +
			login + " in your database, or they can't sign in.")
	}

	return user, login, err
}

func (m *makeUser[U]) create(ctx context.Context, c *console.Console, model *meta.Model, column, login string) error {
	user := new(U)
	fill(model, user, column, login)

	if column != "name" && fillable(model, "name") {
		name, err := ask(ctx, c, "name", m.name, false)
		if err != nil {
			return err
		}
		fill(model, user, "name", name)
	}
	if column != "email" && fillable(model, "email") {
		email, err := ask(ctx, c, "email", m.email, true)
		if err != nil {
			return err
		}
		fill(model, user, "email", strings.ToLower(email))
	}

	password, err := m.password(ctx, c)
	if err != nil {
		return err
	}
	hashed, err := hash.Make(ctx, password)
	if err != nil {
		return err
	}
	fill(model, user, "password", hashed)
	if grant := m.panel.cfg.Grant; grant != nil {
		grant(user)
	}

	if err := records.Of[U]().Create(ctx, user, nil); err != nil {
		return fmt.Errorf("wheelhouse: the user couldn't be saved, so create them in your application's own code: %w", err)
	}
	c.Success("Created " + login + ".")

	return m.report(ctx, c, user, login)
}

func (m *makeUser[U]) letIn(ctx context.Context, c *console.Console, model *meta.Model, user *U, login string) error {
	denied, err := m.denied(ctx, user)
	if err != nil {
		return err
	}
	if m.panel.cfg.CanAccess != nil && !denied {
		m.signsIn(ctx, c, login, "can already sign in at ")

		return nil
	}
	grant := m.panel.cfg.Grant
	if grant == nil {
		return fail(c, "Config.Grant isn't set, so this command can't let an existing user in.")
	}
	if !m.grant {
		if c.Input == nil {
			return fail(c, login+" already has an account. Pass --grant to let them open the panel.")
		}
		agreed, err := c.Confirm(ctx, login+" already has an account. Let them open the panel?", false)
		if err != nil {
			return err
		}
		if !agreed {
			c.Info("Nothing changed.")

			return nil
		}
	}

	// Read again, so that a grant writing through a pointer or a map leaves the
	// first record as it was, to compare with and to write onto.
	granted, err := stored(ctx, user)
	if err != nil {
		return err
	}
	grant(granted)
	if values := changes(model, user, granted); len(values) > 0 {
		if err := records.Of[U]().Update(ctx, user, values); err != nil {
			return fmt.Errorf("wheelhouse: the user couldn't be saved: %w", err)
		}
	}

	return m.report(ctx, c, user, login)
}

// denied reports whether CanAccess refuses the user.
func (m *makeUser[U]) denied(ctx context.Context, user *U) (bool, error) {
	ability := m.panel.cfg.CanAccess
	if ability == nil {
		return true, nil
	}
	err := auth.Authorize(auth.WithUser(ctx, user), ability)
	if _, ok := errors.AsType[*auth.Denial](err); ok {
		return true, nil
	}

	return false, err
}

// stored is the user as the database has them now.
func stored[U auth.Authenticatable](ctx context.Context, user *U) (*U, error) {
	read, err := auth.ModelUsers[U]{}.Find(ctx, (*user).AuthIdentifier())
	if err == nil && read == nil {
		err = errors.New("wheelhouse: the user couldn't be read again")
	}

	return read, err
}

// report says whether the user now gets into the panel.
func (m *makeUser[U]) report(ctx context.Context, c *console.Console, user *U, login string) error {
	// What was saved decides, not what Grant left in memory.
	saved, err := stored(ctx, user)
	if err != nil {
		return err
	}
	denied, err := m.denied(ctx, saved)
	switch {
	case err != nil:
		return err
	case m.panel.cfg.CanAccess == nil:
		c.Warn("The panel is closed to everyone: set Config.CanAccess.")
	case denied && m.panel.cfg.Grant == nil:
		c.Warn(login + " can't open the panel yet: Config.CanAccess refuses them. Set Config.Grant to let this command give access.")
	case denied:
		c.Warn(login + " can't open the panel yet: Config.CanAccess refuses them. Check that Config.Grant changes a column of the user, because nothing else is saved.")
	default:
		m.signsIn(ctx, c, login, "can sign in at ")
	}

	return nil
}

func (m *makeUser[U]) signsIn(ctx context.Context, c *console.Console, login, can string) {
	if m.capitals {
		c.Info(login + " can open the panel once their email is lowercased.")

		return
	}
	c.Info(login + " " + can + urls.To(ctx, m.panel.cfg.Path))
}

func (m *makeUser[U]) password(ctx context.Context, c *console.Console) (string, error) {
	var password string
	switch {
	case m.passwordStdin:
		read, err := io.ReadAll(io.LimitReader(m.panel.input, 4096))
		if err != nil {
			return "", fmt.Errorf("wheelhouse: the password couldn't be read: %w", err)
		}
		password = strings.TrimRight(string(read), "\r\n")
	case c.Input == nil:
		return "", fail(c, "Pass the password with --password-stdin, or run the command in a terminal.")
	default:
		typed, err := c.Secret(ctx, "Password", console.Hint("Spaces at either end are dropped."))
		if err != nil {
			return "", err
		}
		password = typed
	}
	// Checked here, not by the prompt, whose errors can repeat the answer.
	if err := check(ctx, "password", password, rule.Required, rule.Password, hash.Password); err != nil {
		return "", fail(c, err.Error())
	}
	if !m.passwordStdin {
		again, err := c.Secret(ctx, "Repeat the password")
		if err != nil {
			return "", err
		}
		if again != password {
			return "", fail(c, "The passwords don't match.")
		}
	}

	return password, nil
}

// ask takes a value from its option, or asks for it.
func ask(ctx context.Context, c *console.Console, column, given string, email bool) (string, error) {
	valid := func(value string) error {
		label := strings.ToLower(heading(column))
		if !readable(value) {
			message := "The " + label + " has a control character."

			return errors.New(message)
		}
		rules := []validation.Rule{rule.Required, rule.Max(longestLogin)}
		if email {
			rules = append(rules, rule.Email)
		}

		return check(ctx, label, value, rules...)
	}
	if given != "" {
		given = strings.TrimSpace(given)
		if err := valid(given); err != nil {
			return "", fail(c, err.Error())
		}

		return given, nil
	}

	return c.Ask(ctx, heading(column), console.Required(), console.Validate(valid))
}

// check runs the framework's rules on one value.
func check(ctx context.Context, label, value string, rules ...validation.Rule) error {
	input := struct{ Value string }{value}
	found, err := validation.Validate(ctx, &input, rule.Field(&input.Value, rules...).Label(label))
	if err != nil {
		return err
	}
	if len(found) > 0 && len(found[0].Messages) > 0 {
		return errors.New(found[0].Messages[0])
	}

	return nil
}

// fillable reports whether the column is text this command can write.
func fillable(model *meta.Model, name string) bool {
	column, ok := model.Column(name)
	if !ok {
		return false
	}
	t := column.Type
	if t.Kind() == reflect.Pointer {
		t = t.Elem()
	}

	return t.Kind() == reflect.String
}

// fill writes text to a column that fillable accepted.
func fill[U any](model *meta.Model, user *U, name, value string) {
	column, _ := model.Column(name)
	field := reflect.ValueOf(user).Elem().FieldByIndex(column.Index)
	if field.Kind() == reflect.Pointer {
		field.Set(reflect.New(field.Type().Elem()))
		field = field.Elem()
	}
	field.SetString(value)
}

// changes is the columns that differ, so that nothing else is written.
func changes[U any](model *meta.Model, before, after *U) db.Values {
	old, now := reflect.ValueOf(before).Elem(), reflect.ValueOf(after).Elem()
	values := db.Values{}
	for _, column := range model.Columns {
		was, is := old.FieldByIndex(column.Index).Interface(), now.FieldByIndex(column.Index).Interface()
		if !reflect.DeepEqual(was, is) {
			values[column.Name] = is
		}
	}

	return values
}
