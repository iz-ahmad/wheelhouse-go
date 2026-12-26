package wheelhouse_test

import (
	"context"
	"strconv"
	"strings"
	"testing"

	"go.laravel.com/auth"
	"go.laravel.com/laraveltest"
	"go.laravel.com/model"

	laravel "go.laravel.com"

	wheelhouse "github.com/iz-ahmad/wheelhouse-go"
	"github.com/iz-ahmad/wheelhouse-go/internal/testapp"
)

func grants(cfg *settings) {
	open(cfg)
	cfg.Grant = func(user *testapp.User) { user.IsAdmin = true }
}

// fed is a panel whose commands read stdin from input.
func fed(t *testing.T, configure func(*settings), input string) *laraveltest.Client {
	t.Helper()

	panel := wheelhouse.New(configure)
	wheelhouse.SetInput(panel, strings.NewReader(input))

	return testapp.New(t, panel)
}

func answers(pairs ...string) []laraveltest.CommandOption {
	var out []laraveltest.CommandOption
	for i := 0; i+1 < len(pairs); i += 2 {
		out = append(out, laraveltest.Answer(pairs[i], pairs[i+1]))
	}

	return out
}

func newUser(email string) []laraveltest.CommandOption {
	return answers("Email", email, "Name", "Ana", "Password", password, "Repeat the password", password)
}

func silent(t *testing.T, res *laraveltest.CommandResult) *laraveltest.CommandResult {
	t.Helper()

	for _, secret := range []string{password, "$2"} {
		res.AssertOutputMissing(secret).AssertErrorOutputMissing(secret)
	}

	return res
}

func users(t *testing.T, client *laraveltest.Client) []testapp.User {
	t.Helper()

	all, err := model.Query[testapp.User]().OrderBy("id").Get(client.Context())
	if err != nil {
		t.Fatal(err)
	}

	return all
}

func TestMakingAUserWhoCanSignIn(t *testing.T) {
	t.Parallel()

	client := serve(t, grants)

	silent(t, client.Command("wheelhouse:make-user", newUser("Ana@Example.com")...)).
		AssertSuccessful().AssertErrorOutputContains("ana@example.com can sign in at http")

	if all := users(t, client); len(all) != 1 || !all[0].IsAdmin || all[0].Name != "Ana" || all[0].Email != "ana@example.com" {
		t.Fatalf("got %+v", all)
	}
	enter(client, "ana@example.com", password).AssertAuthenticated()
	client.Get("/admin").AssertOK()
}

func TestMakingAUserUnattended(t *testing.T) {
	t.Parallel()

	client := fed(t, grants, password+"\r\n")
	line := "wheelhouse:make-user -n --name Ana --login ana@example.com"

	silent(t, client.Command(line)).AssertFailed().
		AssertErrorOutputContains("Pass the password with --password-stdin, or run the command in a terminal.")
	silent(t, client.Command(line+" --password-stdin")).AssertSuccessful()

	enter(client, "ana@example.com", password).AssertAuthenticated()
}

func TestAPasswordIsNeverAnOption(t *testing.T) {
	t.Parallel()

	client := serve(t, grants)

	client.Command("wheelhouse:make-user --password " + password).AssertExitCode(2)
	if all := users(t, client); len(all) != 0 {
		t.Errorf("got %+v", all)
	}
}

func TestAnExistingUserIsLetIn(t *testing.T) {
	t.Parallel()

	const question = "ana@example.com already has an account. Let them open the panel?"
	for name, test := range map[string]struct {
		line    string
		answers []string
		granted bool
		code    int
		says    string
	}{
		"asked and agreed":   {"", []string{"Email", "ana@example.com", question, "yes"}, true, 0, "can sign in at"},
		"asked and declined": {"", []string{"Email", "ana@example.com", question, "no"}, false, 0, "Nothing changed."},
		"--grant":            {" -n --login ana@example.com --grant", nil, true, 0, "can sign in at"},
		"unattended":         {" -n --login ana@example.com", nil, false, 1, "Pass --grant to let them open the panel."},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			client := serve(t, grants)
			before := account(t, client, "ana@example.com", false)

			silent(t, client.Command("wheelhouse:make-user"+test.line, answers(test.answers...)...)).
				AssertExitCode(test.code).AssertErrorOutputContains(test.says)

			after := users(t, client)
			if len(after) != 1 || after[0].IsAdmin != test.granted || after[0].Password != before.Password || after[0].Name != before.Name {
				t.Errorf("got %+v", after)
			}
		})
	}
}

func TestAUserWhoMayAlreadyOpenThePanelIsLeftAlone(t *testing.T) {
	t.Parallel()

	client := serve(t, grants)
	account(t, client, "ana@example.com", true)

	silent(t, client.Command("wheelhouse:make-user -n --login ana@example.com")).
		AssertSuccessful().AssertErrorOutputContains("ana@example.com can already sign in at")
}

func TestAnExistingUserWithoutGrant(t *testing.T) {
	t.Parallel()

	client := serve(t, open)
	account(t, client, "ana@example.com", false)

	client.Command("wheelhouse:make-user -n --login ana@example.com --grant").AssertFailed().
		AssertErrorOutputContains("Config.Grant isn't set, so this command can't let an existing user in.")
}

func TestAUserWhoStillCantOpenThePanel(t *testing.T) {
	t.Parallel()

	client := serve(t, open)
	silent(t, client.Command("wheelhouse:make-user", newUser("ana@example.com")...)).AssertSuccessful().
		AssertErrorOutputContains("ana@example.com can't open the panel yet: Config.CanAccess refuses them. Set Config.Grant to let this command give access.")
	if len(users(t, client)) != 1 {
		t.Error("the user wasn't created")
	}

	closed := serve(t, func(*settings) {})
	silent(t, closed.Command("wheelhouse:make-user", newUser("ana@example.com")...)).AssertSuccessful().
		AssertErrorOutputContains("The panel is closed to everyone: set Config.CanAccess.")
}

func TestABadAnswerIsExplained(t *testing.T) {
	t.Parallel()

	for name, test := range map[string]struct {
		answers []string
		says    string
	}{
		"not an email":       {[]string{"Email", "not-an-email"}, "The email field must be a valid email address."},
		"too short":          {[]string{"Email", "ana@example.com", "Name", "Ana", "Password", "short12"}, "at least 8 characters"},
		"too long":           {[]string{"Email", "ana@example.com", "Name", "Ana", "Password", strings.Repeat("a", 73)}, "72"},
		"two that differ":    {[]string{"Email", "ana@example.com", "Name", "Ana", "Password", password, "Repeat the password", "another-pass"}, "The passwords don't match."},
		"control characters": {[]string{"Email", "ana@example.com", "Name", "An\x1ba"}, "control character"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			client := serve(t, grants)

			client.Command("wheelhouse:make-user", answers(test.answers...)...).AssertFailed().AssertErrorOutputContains(test.says)
			if all := users(t, client); len(all) != 0 {
				t.Errorf("got %+v", all)
			}
		})
	}
}

// keycard signs in without a password.
type keycard struct {
	ID    int64
	Email string
}

func (k keycard) AuthIdentifier() string  { return strconv.FormatInt(k.ID, 10) }
func (keycard) AuthPassword() string      { return "" }
func (keycard) AuthRememberToken() string { return "" }

func TestAUserModelTheCommandCantFill(t *testing.T) {
	t.Parallel()

	client := testapp.New(t, wheelhouse.New[keycard]())

	client.Command("wheelhouse:make-user -n --login ana@example.com").AssertFailed().
		AssertErrorOutputContains("keycard has no password column. Create the user in your application's own code.")
}

func TestAnotherLoginColumn(t *testing.T) {
	t.Parallel()

	client := serve(t, grants, withMiddleware(func(m *laravel.Middleware) {
		m.Web.Append(auth.Session[testapp.User]{Username: "name"})
	}))

	silent(t, client.Command("wheelhouse:make-user",
		answers("Name", "Ana", "Email", "ana@example.com", "Password", password, "Repeat the password", password)...,
	)).AssertSuccessful().AssertErrorOutputContains("Ana can sign in at")

	enter(client, "Ana", password).AssertAuthenticated()
}

func TestAnAccountStoredWithCapitalsIsTheSameAccount(t *testing.T) {
	t.Parallel()

	client := serve(t, grants)
	account(t, client, "Ana@Example.com", false)
	account(t, client, "joana@example.com", false)

	res := client.Command("wheelhouse:make-user -n --login ana@example.com --grant")
	res.AssertSuccessful()

	all := users(t, client)
	if len(all) != 2 || !all[0].IsAdmin || all[1].IsAdmin {
		t.Errorf("got %+v", all)
	}
	// Only MySQL and MariaDB find the address however it is written, so only
	// there can this account sign in.
	const warned = "stored with capitals"
	again := client.Command("wheelhouse:make-user -n --login ana@example.com")
	if url := testapp.DatabaseURL(); strings.HasPrefix(url, "mysql") || strings.HasPrefix(url, "mariadb") {
		res.AssertErrorOutputMissing(warned).AssertErrorOutputContains("can sign in at")
		again.AssertErrorOutputContains("can already sign in at")
	} else {
		res.AssertErrorOutputContains(warned).AssertErrorOutputMissing("can sign in at").
			AssertErrorOutputContains("can open the panel once their email is lowercased")
		again.AssertErrorOutputMissing("sign in at").AssertErrorOutputContains("can open the panel once their email is lowercased")
	}
}

// pointed gives access by writing through a pointer, as a *string role would.
func pointed(cfg *settings) {
	open(cfg)
	cfg.CanAccess = func(_ context.Context, user *testapp.User) error {
		return auth.Allow(user.RememberToken != nil && *user.RememberToken == "admin")
	}
	cfg.Grant = func(user *testapp.User) {
		if user.RememberToken == nil {
			user.RememberToken = new(string)
		}
		*user.RememberToken = "admin"
	}
}

func TestAGrantThroughAPointerIsSaved(t *testing.T) {
	t.Parallel()

	client := serve(t, pointed)
	account(t, client, "ana@example.com", false)
	user := users(t, client)[0]
	user.RememberToken = new("member")
	if err := model.Save(client.Context(), &user); err != nil {
		t.Fatal(err)
	}

	client.Command("wheelhouse:make-user -n --login ana@example.com --grant").AssertSuccessful().
		AssertErrorOutputContains("ana@example.com can sign in at")

	if got := users(t, client)[0].RememberToken; got == nil || *got != "admin" {
		t.Errorf("the grant wasn't saved: %v", got)
	}
}

// byPosts gives access by a relationship, which saving a user doesn't write.
func byPosts(cfg *settings) {
	open(cfg)
	cfg.CanAccess = func(_ context.Context, user *testapp.User) error { return auth.Allow(len(user.Posts) > 0) }
	cfg.Grant = func(user *testapp.User) { user.Posts = []testapp.Post{{Title: "Hello"}} }
}

func TestAccessThatWasNotSavedIsNotReported(t *testing.T) {
	t.Parallel()

	const refused = "ana@example.com can't open the panel yet: Config.CanAccess refuses them. " +
		"Check that Config.Grant changes a column of the user, because nothing else is saved."

	client := serve(t, byPosts)
	client.Command("wheelhouse:make-user", newUser("ana@example.com")...).AssertSuccessful().
		AssertErrorOutputContains(refused).AssertErrorOutputMissing("can sign in at")
	client.Command("wheelhouse:make-user -n --login ana@example.com --grant").AssertSuccessful().
		AssertErrorOutputContains(refused).AssertErrorOutputMissing("can sign in at")
}

func TestLoginAndEmailTogetherIsWrongUsage(t *testing.T) {
	t.Parallel()

	client := serve(t, grants)
	client.Command("wheelhouse:make-user -n --login ana@example.com --email ben@example.com").AssertExitCode(2).
		AssertErrorOutputContains("Pass --login or --email, not both")
}
