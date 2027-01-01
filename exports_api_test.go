package wheelhouse_test

import (
	"net/http"
	"strconv"
	"strings"
	"testing"
	"time"

	"go.laravel.com/date"
	"go.laravel.com/laraveltest"
	"go.laravel.com/model"
	"go.laravel.com/queuetest"
	"go.laravel.com/storage"

	wheelhouse "github.com/iz-ahmad/wheelhouse-go"
	"github.com/iz-ahmad/wheelhouse-go/internal/api"
	"github.com/iz-ahmad/wheelhouse-go/internal/exports"
	"github.com/iz-ahmad/wheelhouse-go/internal/saved"
	"github.com/iz-ahmad/wheelhouse-go/internal/testapp"
	"github.com/iz-ahmad/wheelhouse-go/resource"
)

const (
	myExports  = "/admin/api/v1/exports"
	exportPath = exportsBase + "products/export"
)

// queuedShop queues any export of more than two of its three products.
func queuedShop(t *testing.T) (*laraveltest.Client, *queuetest.Fake, []string) {
	t.Helper()

	client, keys := exportShop(t, true, func(cfg *settings) {
		cfg.Exports = wheelhouse.Exports{Direct: 2, Queue: true}
	}, laraveltest.FakeDisk())

	return client, queuetest.New(client), keys
}

// ready asks for an export and writes it.
func ready(t *testing.T, client *laraveltest.Client, queued *queuetest.Fake) api.Export {
	t.Helper()

	e := decode[api.Export](t, client.PostJSON(exportPath+"?sort=name", asCSV).AssertStatus(http.StatusAccepted))
	jobs := queued.Pushed[exports.Run]()
	client.Attempt(jobs[len(jobs)-1].Job).AssertSucceeded()

	return e
}

func fileOf(e api.Export) string { return myExports + "/" + itoa(e.ID) + "/file" }

func TestALargeExportIsQueued(t *testing.T) {
	t.Parallel()

	client, queued, keys := queuedShop(t)
	client.TravelTo(time.Date(2030, 1, 2, 12, 0, 0, 0, time.UTC))

	got := decode[api.Export](t, client.PostJSON(exportPath, asCSV).AssertStatus(http.StatusAccepted))

	want := api.Export{
		ID: got.ID, Resource: "products", Label: "Products", Format: "csv", Name: "products-2030-01-02.csv",
		State: "waiting", ExpiresAt: "2030-01-03T12:00:00Z", CreatedAt: "2030-01-02T12:00:00Z",
	}
	if got != want {
		t.Errorf("got %+v, want %+v", got, want)
	}
	if jobs := queued.Pushed[exports.Run](); len(jobs) != 1 || jobs[0].Job.ID != got.ID {
		t.Errorf("queued %+v", jobs)
	}

	// Up to the limit it is downloaded at once.
	client.PostJSON(exportPath+"?filter=stock:..2", asCSV).AssertOK().AssertHeader("Content-Type", "text/csv; charset=utf-8")
	// A selection is never queued.
	client.PostJSON(exportPath, map[string]any{"format": "csv", "keys": keys}).AssertStatus(http.StatusUnprocessableEntity)
}

func TestAPersonCanHaveThreeExportsWaiting(t *testing.T) {
	t.Parallel()

	client, queued, _ := queuedShop(t)
	for range 3 {
		client.PostJSON(exportPath, asCSV).AssertStatus(http.StatusAccepted)
	}

	client.PostJSON(exportPath, asCSV).AssertStatus(http.StatusUnprocessableEntity).
		AssertJSONPath("message", "You have too many exports. Wait for one to finish, or delete one on the Background tasks page.")
	if jobs := queued.Pushed[exports.Run](); len(jobs) != 3 {
		t.Errorf("%d queued", len(jobs))
	}
}

func TestDownloadingAnExport(t *testing.T) {
	t.Parallel()

	client, queued, _ := queuedShop(t)
	asked := ready(t, client, queued)

	listed := get[api.Exports](t, client, "/exports").Exports
	if len(listed) != 1 || listed[0].State != "ready" || listed[0].Done != 3 || listed[0].Total != 3 || listed[0].Size == 0 || listed[0].Problem != "" || listed[0].Slow {
		t.Fatalf("got %+v", listed)
	}
	file := client.GetJSON(fileOf(asked)).AssertOK().
		AssertHeader("Content-Type", "text/csv; charset=utf-8").
		AssertHeader("Content-Disposition", `attachment; filename="`+asked.Name+`"`).
		AssertHeader("X-Content-Type-Options", "nosniff")
	if file.Body != "Name,Stock\r\nchair,1\r\ndesk,3\r\ntable,2\r\n" {
		t.Errorf("got %q", file.Body)
	}

	client.DeleteJSON(myExports+"/"+itoa(asked.ID), nil).AssertStatus(http.StatusNoContent)
	client.GetJSON(fileOf(asked)).AssertStatus(http.StatusNotFound)
	if left := get[api.Exports](t, client, "/exports").Exports; len(left) != 0 {
		t.Errorf("got %+v", left)
	}
}

func TestAnotherUsersExportDoesNotExist(t *testing.T) {
	t.Parallel()

	client, queued, _ := queuedShop(t)
	mine := ready(t, client, queued)
	other := testapp.User{Name: "Bo", Email: "bo@example.com", IsAdmin: true}
	seed(t, client, &other)
	bo := client.ActingAs(&other).WithHeader("Sec-Fetch-Site", "same-origin")

	if got := get[api.Exports](t, bo, "/exports").Exports; len(got) != 0 {
		t.Errorf("Bo sees %+v", got)
	}
	bo.GetJSON(fileOf(mine)).AssertStatus(http.StatusNotFound)
	bo.DeleteJSON(myExports+"/"+itoa(mine.ID), nil).AssertStatus(http.StatusNotFound)
	client.GetJSON(myExports + "/" + "nonsense/file").AssertStatus(http.StatusNotFound)
}

func TestADownloadAsksAgain(t *testing.T) {
	t.Parallel()

	client, queued, _ := queuedShop(t)
	client.TravelTo(time.Date(2030, 1, 2, 12, 0, 0, 0, time.UTC))
	waiting := decode[api.Export](t, client.PostJSON(exportPath, asCSV).AssertStatus(http.StatusAccepted))
	client.GetJSON(fileOf(waiting)).AssertStatus(http.StatusNotFound)

	done := ready(t, client, queued)
	client.GetJSON(fileOf(done)).AssertOK()

	// Ana is no longer staff, who alone export.
	ana := userAna(t, client)
	ana.IsAdmin = false
	client.ActingAs(&ana).GetJSON(fileOf(done)).AssertStatus(http.StatusForbidden)

	client.TravelTo(time.Date(2030, 1, 3, 13, 0, 0, 0, time.UTC))
	client.GetJSON(fileOf(done)).AssertStatus(http.StatusNotFound)
}

func TestAFileThatIsGoneIsNotFound(t *testing.T) {
	t.Parallel()

	client, queued, _ := queuedShop(t)
	done := ready(t, client, queued)
	e, err := saved.AnyExport(client.Context(), done.ID)
	if err != nil {
		t.Fatal(err)
	}
	if err := storage.From(client.Context()).Delete(client.Context(), e.Path); err != nil {
		t.Fatal(err)
	}

	client.GetJSON(fileOf(done)).AssertStatus(http.StatusNotFound)
}

func TestAnExportThatStoppedIsReportedAsFailed(t *testing.T) {
	t.Parallel()

	client, _, _ := queuedShop(t)
	client.TravelTo(time.Date(2030, 1, 2, 12, 0, 0, 0, time.UTC))
	asked := decode[api.Export](t, client.PostJSON(exportPath, asCSV).AssertStatus(http.StatusAccepted))
	one := func() api.Export {
		return get[api.Exports](t, client, "/exports").Exports[0]
	}

	// No worker has taken it.
	client.TravelTo(time.Date(2030, 1, 2, 12, 2, 0, 0, time.UTC))
	if got := one(); got.State != "waiting" || !got.Slow {
		t.Errorf("waiting: %+v", got)
	}

	ctx := client.Context()
	e, err := saved.AnyExport(ctx, asked.ID)
	if err != nil {
		t.Fatal(err)
	}
	e.State, e.Done, e.Total = saved.Running, 1, 3
	if err := saved.UpdateExport(ctx, e); err != nil {
		t.Fatal(err)
	}
	client.TravelTo(time.Date(2030, 1, 2, 12, 11, 0, 0, time.UTC))
	if got := one(); got.State != "running" || got.Slow {
		t.Errorf("running: %+v", got)
	}

	// Its worker stopped, and nothing has been heard of it since.
	client.TravelTo(time.Date(2030, 1, 2, 12, 13, 0, 0, time.UTC))
	if got := one(); got.State != "failed" || got.Problem != "The export stopped before it finished. Try again." {
		t.Errorf("stopped: %+v", got)
	}
	if got, err := saved.AnyExport(client.Context(), asked.ID); err != nil || got.State != saved.Failed {
		t.Errorf("saved: %+v, %v", got, err)
	}
}

func TestDeletingAnExportNeedsThisSite(t *testing.T) {
	t.Parallel()

	client, queued, _ := queuedShop(t)
	done := ready(t, client, queued)

	client.WithHeader("Sec-Fetch-Site", "cross-site").DeleteJSON(myExports+"/"+itoa(done.ID), nil).AssertStatus(http.StatusForbidden)

	client.GetJSON(fileOf(done)).AssertOK()
}

func TestWithoutAQueueThereAreNoExportsToList(t *testing.T) {
	t.Parallel()

	client, _ := exportShop(t, true, nil, laraveltest.FakeDisk())

	client.GetJSON(myExports).AssertStatus(http.StatusNotFound)
	client.GetJSON(myExports + "/1/file").AssertStatus(http.StatusNotFound)
	client.DeleteJSON(myExports+"/1", nil).AssertStatus(http.StatusNotFound)
	if get[api.Meta](t, client, "/meta").Tasks {
		t.Error("the menu offers Background tasks")
	}

	// What is left from when there was one can still be had.
	ana := userAna(t, client)
	ctx := client.Context()
	if _, err := saved.AddExport(ctx, ana.AuthIdentifier(), saved.Export{
		Resource: "products", Format: "csv", Name: "a.csv", Path: "wheelhouse/exports/a.csv",
		Locale: "en", State: saved.Failed, ExpiresAt: date.Now(ctx).Add(time.Hour),
	}); err != nil {
		t.Fatal(err)
	}
	if got := get[api.Exports](t, client, "/exports").Exports; len(got) != 1 {
		t.Errorf("got %+v", got)
	}
	if !get[api.Meta](t, client, "/meta").Tasks {
		t.Error("the menu offers no Background tasks page")
	}
}

type exportsResource struct{ resource.Base[testapp.Tag] }

func (exportsResource) Meta() resource.Meta { return resource.Meta{Slug: "exports"} }

func TestExportsIsAReservedName(t *testing.T) {
	t.Parallel()

	err := start(nil, wheelhouse.New(func(cfg *settings) {
		cfg.Resources = []resource.Resource{exportsResource{}}
	}))

	if err == nil || !strings.Contains(err.Error(), "exports") {
		t.Errorf("got %v", err)
	}
}

func itoa(n int64) string { return strconv.FormatInt(n, 10) }

func userAna(t *testing.T, client *laraveltest.Client) testapp.User {
	t.Helper()

	ana, err := model.Query[testapp.User]().WhereEq("email", "ana@example.com").First(client.Context())
	if err != nil {
		t.Fatal(err)
	}

	return ana
}
