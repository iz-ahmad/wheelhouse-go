# Signing in

The panel signs in the users your application already has, with their passwords, into the same session as the rest of the application.

## Who gets in

`Config.CanAccess` decides. Without it the panel is closed to everyone and has no sign-in page.

```go
wheelhouse.New(func(cfg *wheelhouse.Config[models.User]) {
	cfg.CanAccess = func(_ context.Context, user *models.User) error {
		return auth.Allow(user.IsAdmin)
	}
})
```

The panel only signs in someone this ability allows. A right password without access is refused on the form, and the person stays a guest.

`Grant` is the other half: it makes a user one whom `CanAccess` lets in. Only [`wheelhouse:make-user`](commands.md#wheelhousemake-user) calls it, and it saves the user's own columns that `Grant` changes, not relationships.

```go
cfg.Grant = func(user *models.User) { user.IsAdmin = true }
```

## Which page a guest sees

- If your application has a route named `login`, guests go there. After signing in, `auth.RedirectIntended` brings them back to the page they asked for.
- Otherwise they see the panel's own page at `{path}/login`, such as `/admin/login`, which works without JavaScript.

`{path}/login` and `{path}/logout` belong to the panel, so an application with its own route there doesn't start. Move that route, or the panel with `WHEELHOUSE_PATH`.

`OwnSignIn` shows the panel's page even when you have a `login` route:

```go
cfg.OwnSignIn = true
```

The panel's page checks the password, and the framework's two-factor code. Leave it off if your own login checks more than that.

Turn it on if your `login` route isn't a page, such as one an API posts to: guests sent there would get an error.

Serve the panel over HTTPS. Over plain HTTP, except on `localhost`, a browser doesn't send the header the framework trusts, so a sign-in page left open longer than its session answers 403.

Behind a request guard (`auth.Via`), the panel has no sign-in page and no sign-out: the guard decides who the user is. Name your route `login` to send guests there.

## Two-factor sign-in

The panel asks for the framework's two-factor code. When your user model implements `auth.TwoFactorAuthenticatable` and the person has set it up, a right password doesn't sign them in. They go to your route named `two-factor.challenge`, and `auth.RedirectIntended` or `auth.RedirectIntendedRoute` after the code brings them back to the panel.

That route and its page are your application's, as the framework's two-factor authentication guide shows. An application whose user model has two-factor doesn't start without the route, when `auth.Session` is in its web stack. Setting two-factor up is your application's page too: the panel has none yet.

A challenge lapses after ten minutes. The guide's handlers then send the person to a route named `login`. If the panel's page is your only sign-in, you have no such route: send them to `wheelhouse.login`, which says why they are there.

```go
func challengeForm(r *web.Request) *web.Response {
	user, err := auth.ChallengedUser[models.User](r)
	switch {
	case err != nil:
		return web.Fail(err)
	case user == nil:
		return web.RedirectRoute("wheelhouse.login")
	}

	// Your own page, with a field named "code".
	return web.View("auth.two-factor-challenge", nil)
}

func challenge(r *web.Request) *web.Response {
	err := auth.CompleteTwoFactorChallenge(r, r.PostFormValue("code"))
	switch {
	case errors.Is(err, auth.ErrUnauthenticated):
		return web.RedirectRoute("wheelhouse.login")
	case err != nil:
		return web.Fail(err)
	}

	return auth.RedirectIntended("/")
}
```

## Signing in by another column

Users sign in by `email`. To use another column, set it where your application sets up its session:

```go
Middleware: func(m *laravel.Middleware, _ *config.Config) {
	m.Web.Append(auth.Session[models.User]{Username: "name"})
},
```

The panel lowercases an email before looking it up, so store addresses in lowercase. Another column is used as typed.

## Keep me signed in

The box appears when your user model has a `remember_token` column. It lasts 400 days unless you set `RememberFor`:

```go
m.Web.Append(auth.Session[models.User]{RememberFor: 30 * 24 * time.Hour})
```

## Keeping someone out

Who can sign in is your application's user provider. To shut out suspended accounts, replace the queries of `auth.ModelUsers`, as the framework's authentication guide shows. Your model needs a `SuspendedAt *time.Time` field besides the column, or the query is refused:

```go
type Users struct{ auth.ModelUsers[models.User] }

func (Users) Find(ctx context.Context, id string) (*models.User, error) {
	user, err := model.Query[models.User]().WhereNull("suspended_at").Find(ctx, id)

	return &user, err
}

func (Users) FindForLogin(ctx context.Context, email string) (*models.User, error) {
	user, err := model.Query[models.User]().WhereNull("suspended_at").WhereEq("email", email).First(ctx)

	return &user, err
}

// A password reset looks the user up here.
func (u Users) FindByEmail(ctx context.Context, email string) (*models.User, error) {
	return u.FindForLogin(ctx, email)
}
```

```go
Users: []laravel.UserProvider{laravel.Users[models.User](Users{})},
```

To close only the panel to them, say so in `CanAccess` instead.

## Users in the trash

A user model with a `deleted_at` gets a [trash](resources.md#the-trash) in the panel. The panel then hides a deleted user, but your application's user provider still decides who signs in. Leave the trash out there too:

```go
type Users struct{ auth.ModelUsers[models.User] }

func (Users) Find(ctx context.Context, id string) (*models.User, error) {
	user, err := model.Query[models.User]().WhereNull("deleted_at").Find(ctx, id)

	return &user, err
}

func (Users) FindForLogin(ctx context.Context, email string) (*models.User, error) {
	user, err := model.Query[models.User]().WhereNull("deleted_at").WhereEq("email", email).First(ctx)

	return &user, err
}

// A password reset looks the user up here.
func (u Users) FindByEmail(ctx context.Context, email string) (*models.User, error) {
	return u.FindForLogin(ctx, email)
}
```

Register it as for suspended accounts, and where you have both, give each query both conditions. Sessions and "Keep me signed in" look the user up again, so they end too. A guard of your own, such as one for API tokens, needs the same condition. `wheelhouse:doctor` warns about a user model with a trash.

## Guessing is limited

- 5 attempts a minute for one login from one network. Signing in clears the count.
- 30 attempts a minute from one network, over all logins.

The counts live in your application's cache, as do the panel's limits on each person's exports, searches and changes. See [SECURITY.md](../SECURITY.md) for what that asks of your setup.

Listeners for the framework's `auth.AttemptingLogin`, `auth.LoginFailed[models.User]`, `auth.LoginThrottled`, `auth.TwoFactorChallenged[models.User]`, `auth.LoggedIn[models.User]` and `auth.LoggedOut[models.User]` hear the panel's sign-ins too. A listener that fails is reported and doesn't stop anyone signing in.

## Signing out

"Sign out" is in the user menu, and on the page that refuses a signed-in user. It posts to `{path}/logout`, and ends "Keep me signed in" on the user's other devices too.

Without a `remember_token` column there is nothing to end elsewhere, and the framework sends `auth.CurrentDeviceLoggedOut[models.User]` instead of `auth.LoggedOut[models.User]`. Listen for both.

It then shows the panel's sign-in page. With a `login` route of your own it says "You've signed out." with a link to sign in, because a browser won't follow a form to another site, where your login may lead.

With the `cookie` session driver, signing out can't recall a copy of the session cookie. [SECURITY.md](../SECURITY.md) says more.

## Replacing the page

Publish the view and change the copy:

```sh
go run . vendor:publish wheelhouse login
```

It lands in `resources/views/vendor/wheelhouse/login.html`, and receives:

| Data | What it holds |
| --- | --- |
| `.SignIn.Action` | Where the form posts |
| `.SignIn.Label` | The login's label, such as "Email" |
| `.SignIn.Email` | Whether the login is an email address |
| `.SignIn.Remember` | Whether "Keep me signed in" applies |
| `.Brand.Name`, `.Brand.Logo`, `.Brand.DarkLogo` | `Config.Brand` |
| `.Title`, `.Dir`, `.Theme` | The page's title, direction and chosen theme |

Keep `{{csrfField}}` and the field names `login`, `password` and `remember`. The errors are `{{error "login"}}` and `{{error "password"}}`. The panel's Content Security Policy allows no script or style without the nonce.

The stylesheet has these classes for a page of your own: `card`, `field`, `btn` with `btn-primary` or `btn-secondary`, and the colors `bg-tint`, `text-muted` and `text-danger`. Other utility classes are there only if the panel uses them itself.
