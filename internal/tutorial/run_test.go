package tutorial_test

import (
	"bytes"
	"cmp"
	"context"
	"crypto/rand"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/cookiejar"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/iz-ahmad/wheelhouse-go/internal/tutorial"
)

const (
	guide = "../../docs/first-resource.md"
	// skeleton is what `laravel new` copies, at a commit the guide works on.
	skeleton = "c849ba1bbb40510e741e1e896210f492895a72f8"
	module   = "github.com/iz-ahmad/wheelhouse-go"
)

// TestTheTutorial does what the guide says in a new application. It needs the
// network, and takes minutes.
func TestTheTutorial(t *testing.T) {
	if os.Getenv("WHEELHOUSE_TUTORIAL") != "1" {
		t.Skip("set WHEELHOUSE_TUTORIAL=1 to follow docs/first-resource.md")
	}
	text, err := os.ReadFile(guide)
	if err != nil {
		t.Fatal(err)
	}
	steps, err := tutorial.Read(string(text))
	if err != nil {
		t.Fatal(err)
	}
	repo, err := filepath.Abs("../..")
	if err != nil {
		t.Fatal(err)
	}

	work := t.TempDir()
	r := &reader{t: t, repo: repo, dir: work, password: rand.Text(), installer: filepath.Join(work, "installer")}
	r.run(repo, "", "go", "build", "-o", r.installer, "./cmd/install")
	for _, step := range steps {
		t.Logf("line %d: %s", step.Line, cmp.Or(step.Command, step.File))
		if step.File != "" {
			r.write(step)

			continue
		}
		r.command(step.Command)
	}

	if len(r.users) == 0 {
		t.Fatal("the guide makes no user")
	}
	r.useThePanel()
	r.run(r.dir, "", "go", "run", ".", "wheelhouse:doctor")
	r.run(r.dir, "", "go", "test", "./...")
}

type reader struct {
	t         *testing.T
	repo, dir string
	installer string
	password  string
	// users are the logins of the accounts the guide made.
	users []string
}

// command takes one line of the guide as a reader's shell would.
func (r *reader) command(line string) {
	r.t.Helper()
	words := strings.Fields(line)
	switch {
	case strings.HasPrefix(line, "laravel new "):
		r.create(words[2])
	case words[0] == "cd":
		r.dir = filepath.Join(r.dir, words[1])
	case strings.HasPrefix(line, "go run "+module+"/cmd/install@latest"):
		r.run(r.dir, "", r.installer, append(words[3:], "-n")...)
	case line == "laravel serve":
		// The test starts the application once the guide is done.
	case line == "laravel wheelhouse:make-user":
		login := fmt.Sprintf("writer%d@example.com", len(r.users)+1)
		r.run(r.dir, r.password+"\n", "go", "run", ".", "wheelhouse:make-user", "-n", "--name", "Writer", "--email", login, "--password-stdin")
		r.users = append(r.users, login)
	case words[0] == "laravel":
		r.run(r.dir, "", "go", append([]string{"run", "."}, words[1:]...)...)
	default:
		r.run(r.dir, "", words[0], words[1:]...)
	}
}

// create does what `laravel new` does, with this checkout as the panel.
func (r *reader) create(name string) {
	r.t.Helper()
	app := filepath.Join(r.dir, name)
	r.run(r.dir, "", "git", "clone", "--quiet", "https://github.com/laravel/go", name)
	// The nightly run follows the guide on the newest application too.
	r.run(app, "", "git", "checkout", "--quiet", cmp.Or(os.Getenv("WHEELHOUSE_TUTORIAL_SKELETON"), skeleton))
	//nolint:gosec // The test made the directory.
	env, err := os.ReadFile(filepath.Join(app, ".env.example"))
	if err != nil {
		r.t.Fatal(err)
	}
	//nolint:gosec // As above.
	if err := os.WriteFile(filepath.Join(app, ".env"), env, 0o600); err != nil {
		r.t.Fatal(err)
	}
	r.run(app, "", "go", "run", ".", "key:generate")
	r.run(app, "", "go", "mod", "edit", "-require="+module+"@v0.0.0", "-replace="+module+"="+r.repo)
}

func (r *reader) write(step tutorial.Step) {
	r.t.Helper()
	path, err := tutorial.Resolve(r.dir, step.File)
	if err != nil {
		r.t.Fatalf("line %d: %v", step.Line, err)
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o750); err != nil {
		r.t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(step.Content), 0o600); err != nil {
		r.t.Fatal(err)
	}
}

func (r *reader) run(dir, stdin, name string, args ...string) {
	r.t.Helper()
	ctx, cancel := context.WithTimeout(r.t.Context(), 5*time.Minute)
	defer cancel()
	//nolint:gosec // The commands are the guide's, which the reader limits.
	cmd := exec.CommandContext(ctx, name, args...)
	cmd.Dir, cmd.Env, cmd.Stdin = dir, environment(), strings.NewReader(stdin)
	out, err := cmd.CombinedOutput()
	if err != nil {
		r.t.Fatalf("%s %s: %v\n%s", filepath.Base(name), strings.Join(args, " "), err, tail(out))
	}
}

// environment keeps the tester's own settings out of the new application.
func environment() []string {
	env := []string{"GOWORK=off"}
	for _, value := range os.Environ() {
		name, _, _ := strings.Cut(value, "=")
		if name != "GOWORK" && !strings.HasPrefix(name, "APP_") && !strings.HasPrefix(name, "DB_") &&
			name != "DATABASE_URL" && !strings.HasPrefix(name, "WHEELHOUSE_") {
			env = append(env, value)
		}
	}

	return env
}

func tail(out []byte) string {
	lines := strings.Split(strings.TrimSpace(string(out)), "\n")

	return strings.Join(lines[max(0, len(lines)-40):], "\n")
}

// useThePanel serves the application, signs in as the guide's first user and
// writes a post.
func (r *reader) useThePanel() {
	r.t.Helper()
	binary := filepath.Join(r.t.TempDir(), "app")
	r.run(r.dir, "", "go", "build", "-o", binary, ".")

	var listen net.ListenConfig
	listener, err := listen.Listen(r.t.Context(), "tcp", "127.0.0.1:0")
	if err != nil {
		r.t.Fatal(err)
	}
	address := listener.Addr().(*net.TCPAddr)
	if err := listener.Close(); err != nil {
		r.t.Fatal(err)
	}

	var log bytes.Buffer
	//nolint:gosec // The binary the test just built.
	server := exec.CommandContext(r.t.Context(), binary, "serve", "--host", "127.0.0.1", "--port", fmt.Sprint(address.Port))
	server.Dir, server.Env, server.Stdout, server.Stderr = r.dir, environment(), &log, &log
	if err := server.Start(); err != nil {
		r.t.Fatal(err)
	}
	r.t.Cleanup(func() {
		_ = server.Process.Kill()
		_ = server.Wait()
		if r.t.Failed() {
			r.t.Log(tail(log.Bytes()))
		}
	})

	jar, err := cookiejar.New(nil)
	if err != nil {
		r.t.Fatal(err)
	}
	client := &http.Client{Jar: jar, Timeout: 30 * time.Second}
	base := "http://" + address.String() + "/admin"
	send := func(method, path, contentType, body string) (int, string) {
		request, err := http.NewRequestWithContext(r.t.Context(), method, base+path, strings.NewReader(body))
		if err != nil {
			r.t.Fatal(err)
		}
		// What a browser sends from the panel's own pages.
		request.Header.Set("Sec-Fetch-Site", "same-origin")
		request.Header.Set("Accept", "application/json")
		request.Header.Set("Content-Type", contentType)
		response, err := client.Do(request)
		if err != nil {
			return 0, err.Error()
		}
		defer func() { _ = response.Body.Close() }()
		answer, err := io.ReadAll(response.Body)
		if err != nil {
			r.t.Fatal(err)
		}

		return response.StatusCode, string(answer)
	}

	started, cancel := context.WithTimeout(r.t.Context(), 30*time.Second)
	defer cancel()
	for ; ; time.Sleep(100 * time.Millisecond) {
		status, answer := send(http.MethodGet, "/login", "", "")
		if status == http.StatusOK {
			break
		}
		if started.Err() != nil {
			r.t.Fatalf("the application doesn't answer: %d %s", status, answer)
		}
	}
	form := url.Values{"login": {r.users[0]}, "password": {r.password}}
	send(http.MethodPost, "/login", "application/x-www-form-urlencoded", form.Encode())
	status, answer := send(http.MethodPost, "/api/v1/resources/posts/records", "application/json",
		`{"title":"From the test","body":"Hello","published":"true"}`)
	if status != http.StatusCreated {
		r.t.Fatalf("a post can't be created: %d %s", status, answer)
	}
	status, answer = send(http.MethodGet, "/api/v1/resources/posts/records", "", "")
	if status != http.StatusOK || !strings.Contains(answer, "From the test") {
		r.t.Fatalf("the post isn't listed: %d %s", status, answer)
	}
}
