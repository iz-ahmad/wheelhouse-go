package wheelhouse_test

import (
	"strings"
	"testing"

	"go.laravel.com/laraveltest"
	"go.laravel.com/model"

	wheelhouse "github.com/iz-ahmad/wheelhouse-go"
	"github.com/iz-ahmad/wheelhouse-go/column"
	"github.com/iz-ahmad/wheelhouse-go/field"
	"github.com/iz-ahmad/wheelhouse-go/internal/testapp"
	"github.com/iz-ahmad/wheelhouse-go/layout"
	"github.com/iz-ahmad/wheelhouse-go/resource"
)

type unmigrated struct {
	model.Model
	ID   int64
	Name string
}

type writtenTags struct{ resource.Base[testapp.Tag] }

func (writtenTags) Table() []column.Column { return []column.Column{column.Text("name")} }

func (writtenTags) Form() layout.Node { return layout.Stack(field.Text("name")) }

func managing(resources ...resource.Resource) func(*settings) {
	return func(cfg *settings) {
		open(cfg)
		cfg.AllowAll = true
		cfg.Resources = resources
	}
}

func TestTheDoctorFindsNothingWrong(t *testing.T) {
	t.Parallel()

	client := serve(t, managing(resource.Of[testapp.Tag]()))

	client.Command("wheelhouse:doctor").AssertSuccessful().AssertErrorOutputContains("No problems found.")
}

func TestTheDoctorFlagsAMissingMigration(t *testing.T) {
	t.Parallel()

	// No migration makes its table, as when one is forgotten. A test database
	// that is kept can't have a migration taken back out of it.
	client := serve(t, managing(resource.Of[unmigrated]()))

	client.Command("wheelhouse:doctor").AssertExitCode(1).
		AssertOutputContains(`unmigrateds: there is no such table. Run "migrate"`).
		AssertErrorOutputContains("1 problem.")
}

func TestTheDoctorSaysWhatDerivedScreensExpose(t *testing.T) {
	t.Parallel()

	client := serve(t, managing(resource.Of[testapp.Product](), writtenTags{}))

	res := client.Command("wheelhouse:doctor")
	res.AssertSuccessful().
		AssertOutputContains("Form writes").AssertOutputContains("name").
		AssertOutputContains("api_token (secret)").AssertOutputContains(`cost_note (json:"-")`).
		AssertOutputMissing("tags").
		AssertOutputContains("products: records can't be created: ").
		AssertErrorOutputContains("1 warning.")
}

func TestTheDoctorNeverPrintsTheDatabasePassword(t *testing.T) {
	t.Parallel()

	const secret = "hunter2"

	client := laraveltest.New(t, testapp.Options(wheelhouse.New(managing(resource.Of[testapp.Tag](), resource.Of[testapp.Product]()))),
		laraveltest.Env(map[string]string{"DATABASE_URL": "postgres://wheelhouse:" + secret + "@127.0.0.1:1/x"}))

	for _, line := range []string{"wheelhouse:doctor", "wheelhouse:doctor -v", "wheelhouse:doctor -vvv"} {
		res := client.Command(line)
		res.AssertExitCode(1).AssertOutputMissing(secret).AssertErrorOutputMissing(secret)
		if n := strings.Count(res.Stdout, "problem "); n != 1 {
			t.Errorf("%s: %d problems: %s", line, n, res.Stdout)
		}
	}
}

func TestTheDoctorLooksAtTheQueue(t *testing.T) {
	t.Parallel()

	queuing := func(cfg *settings) {
		managing(resource.Of[testapp.Tag]())(cfg)
		cfg.Exports.Queue = true
	}
	for _, tt := range []struct{ connection, want string }{
		{"sync", "the queue connection \"sync\" writes an export inside the request"},
		{"discard", "the queue connection \"discard\" throws jobs away"},
		{"database", "there is no table \"jobs\" for the queue"},
	} {
		client := serve(t, queuing, laraveltest.Queue(tt.connection))

		client.Command("wheelhouse:doctor").AssertSuccessful().AssertOutputContains(tt.want)
	}

	// Without queued exports the queue is not the panel's business.
	res := serve(t, managing(resource.Of[testapp.Tag]()), laraveltest.Queue("discard")).Command("wheelhouse:doctor")
	res.AssertSuccessful().AssertOutputMissing("queue").AssertErrorOutputMissing("queue")
}

func TestTheDoctorLooksAtTheQueueForActions(t *testing.T) {
	t.Parallel()

	tags := managing(resource.Of[testapp.Tag]())
	serve(t, tags, laraveltest.Queue("database")).Command("wheelhouse:doctor").AssertSuccessful().
		AssertOutputContains("Config.Actions.Queue: there is no table \"jobs\" for the queue")
	off := func(cfg *settings) {
		tags(cfg)
		cfg.Actions.Queue = false
	}
	serve(t, off, laraveltest.Queue("database")).Command("wheelhouse:doctor").AssertSuccessful().AssertOutputMissing("queue")

	// Actions stay in the page by themselves, which is nothing to fix.
	for _, connection := range []string{"sync", "discard"} {
		serve(t, tags, laraveltest.Queue(connection)).Command("wheelhouse:doctor").AssertSuccessful().AssertOutputMissing("queue").AssertErrorOutputMissing("queue")
		serve(t, tags, laraveltest.Queue(connection)).Command("wheelhouse:doctor -v").AssertSuccessful().
			AssertErrorOutputContains("actions over 10,000 records aren't queued")
	}
}
