// Package debugbar shows what each request, command and job did, right in the browser.
package debugbar

import (
	"cmp"
	"context"
	"embed"
	"fmt"
	"io/fs"
	"log/slog"
	"os"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	laravel "go.laravel.com"
	"go.laravel.com/config"
	"go.laravel.com/queue"
	"go.laravel.com/routing"

	"github.com/eznix86/laravel-go-debugbar/migrations"
)

//go:embed resources/assets
var assets embed.FS

//go:embed resources/SKILL.md
var skill string

// Debugbar is the debug bar. Install it with laravel.Options.Packages.
type Debugbar struct {
	configure []func(cfg *Config)
	cfg       Config
	history   *History
	frames    frames
	root      string

	// command is the console command this process runs, or "".
	command         string
	mu              sync.Mutex
	commandRecorder *recorder
}

// New returns the package. Each configure function changes the settings
// that the package read from the environment.
func New(configure ...func(cfg *Config)) *Debugbar {
	return &Debugbar{configure: configure}
}

// From returns the Debugbar that ctx's application installed.
func From(ctx context.Context) *Debugbar {
	return laravel.ServicesOf[*Debugbar](ctx)
}

// History returns the stored records.
func (d *Debugbar) History() *History {
	return d.history
}

// Register installs the debug bar in an application.
func (d *Debugbar) Register(app *laravel.Registrar) error {
	d.cfg = readConfig(app.Env(), app.Config())
	for _, change := range d.configure {
		change(&d.cfg)
	}
	d.root, _ = os.Getwd()
	d.frames = frames{root: d.root, exclude: d.cfg.BacktraceExclude}
	d.command = commandOf(os.Args)
	d.commandRecorder = nil

	storage, err := d.storage()
	if err != nil {
		return err
	}
	d.history = newHistory(storage, d.cfg)

	app.Services(d)
	if d.cfg.StorageDriver == "database" {
		app.Migrations(migrations.All...)
	}
	app.Commands(d.commands()...)
	if !d.cfg.Enabled && !d.cfg.ForceAllowEnable {
		return nil
	}

	files, err := fs.Sub(assets, "resources/assets")
	if err != nil {
		return err
	}
	app.Assets("debugbar", files)
	app.Bare(d.routes)
	app.ViewFuncs(renderNotes)
	app.Middleware(func(m *laravel.Middleware) {
		m.Global.Prepend(CollectRequests{bar: d})
		m.Web.Append(phaseMarker{})
		m.API.Append(phaseMarker{})
	})
	app.LogHandler(func(next slog.Handler) slog.Handler {
		return &logHandler{next: next, bar: d}
	})
	app.Listeners(laravel.Listen(d.finishJob))
	app.Listeners(d.aiListeners()...)

	return nil
}

func (d *Debugbar) commands() []laravel.Command {
	return []laravel.Command{
		&FindCommand{bar: d}, &GetCommand{bar: d}, &QueriesCommand{bar: d}, &ClearCommand{bar: d},
		&AnnotationsCommand{bar: d}, &ResolveAnnotationCommand{bar: d}, &WatchAnnotationsCommand{bar: d},
		&SkillsCommand{},
	}
}

func (d *Debugbar) storage() (Storage, error) {
	if d.cfg.Storage != nil {
		return d.cfg.Storage, nil
	}
	switch d.cfg.StorageDriver {
	case "memory":
		return &MemoryStorage{}, nil
	case "file", "":
		return &FileStorage{Directory: d.cfg.StoragePath}, nil
	case "database":
		return &DatabaseStorage{Table: "debugbar_records"}, nil
	}

	return nil, fmt.Errorf("DEBUGBAR_STORAGE is %q: use file, memory or database", d.cfg.StorageDriver)
}

func (d *Debugbar) routes(route *routing.Router, _ *config.Config) {
	group := route.Prefix(d.cfg.RoutePrefix)
	if d.cfg.RouteDomain != "" {
		group = group.Domain(d.cfg.RouteDomain)
	}
	if len(d.cfg.RouteMiddleware) > 0 {
		group = group.Middleware(d.cfg.RouteMiddleware...)
	}
	group.Group(func(route *routing.Router) {
		route.Get("/requests", d.index).Name("debugbar.requests")
		route.Delete("/requests", d.destroy).Name("debugbar.requests.destroy")
		route.Get("/requests/{id}", d.show).Name("debugbar.requests.show")
		route.Get("/requests/{id}/queries/{index}/explain", d.explain).Name("debugbar.queries.explain")
		route.Get("/requests/{id}/queries/{index}/result", d.result).Name("debugbar.queries.result")
		route.Delete("/cache", d.forgetCache).Name("debugbar.cache.forget")
		route.Get("/logs", d.logs).Name("debugbar.logs")
		route.Get("/config", d.configValues).Name("debugbar.config")
		route.Get("/annotations", d.annotationIndex).Name("debugbar.annotations")
		route.Post("/annotations", d.annotationCreate).Name("debugbar.annotations.store")
		route.Patch("/annotations/{id}", d.annotationUpdate).Name("debugbar.annotations.update")
		route.Delete("/annotations/{id}", d.annotationDestroy).Name("debugbar.annotations.destroy")
	})
	route.Get("/__clockwork/{id}", d.clockwork).Name("debugbar.clockwork")
}

// longRunning are the commands that run until stopped. Each request or job
// they serve is recorded on its own, never the command.
var longRunning = []string{"serve", "dev", "queue:work", "queue:listen", "schedule:work", "reverb:start"}

// commandOf returns the console command that this process runs, from its
// arguments, or "" for a server, a long-running command or the bar's own.
func commandOf(args []string) string {
	if len(args) < 2 || strings.HasPrefix(args[1], "-") {
		return ""
	}
	name := args[1]
	if slices.Contains(longRunning, name) || strings.HasPrefix(name, "debugbar:") {
		return ""
	}

	return name
}

// recorderFor returns the recorder of the request or command that ctx belongs to.
func (d *Debugbar) recorderFor(ctx context.Context) *recorder {
	if rec := recorderFrom(ctx); rec != nil {
		return rec
	}
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.command == "" {
		return nil
	}
	if d.commandRecorder == nil {
		d.commandRecorder = newRecorder(d.cfg.Enabled)
		d.commandRecorder.pendingRecord = newRecord(d.history.nextID(), KindCommand, "CLI", d.command)
	}

	return d.commandRecorder
}

func (d *Debugbar) finishCommand(ctx context.Context, fields Pairs) {
	d.mu.Lock()
	rec := d.commandRecorder
	d.commandRecorder = nil
	d.command = ""
	d.mu.Unlock()
	if rec == nil || !rec.active.Load() {
		return
	}
	stored := rec.pendingRecord
	stored.Status, _ = strconv.Atoi(fields.Value("exit_code"))
	stored.DurationMS, _ = strconv.ParseFloat(fields.Value("duration_ms"), 64)
	stored.DurationMS = cmp.Or(stored.DurationMS, milliseconds(time.Since(rec.started)))
	stored.TimeMS = time.Now().UnixMilli() - int64(stored.DurationMS)
	d.store(ctx, stored, rec)
}

func (d *Debugbar) finishJob(ctx context.Context, e queue.JobProcessed) error {
	if !d.cfg.Enabled {
		return nil
	}
	id := fmt.Sprint(e.Job.ID)
	rec := newRecorder(true)
	stored := newRecord(d.history.nextID(), KindJob, "JOB", e.Job.Name)
	stored.DurationMS = milliseconds(e.Duration)
	stored.TimeMS = time.Now().UnixMilli() - e.Duration.Milliseconds()
	if e.Outcome != queue.Succeeded {
		stored.Status = 1
	}
	stored.Details = Pairs{
		{"id", id},
		{"connection", e.Job.Connection},
		{"queue", e.Job.Queue},
		{"attempt", strconv.Itoa(e.Job.Attempt)},
		{"outcome", e.Outcome.String()},
	}
	d.store(ctx, stored, rec)

	return nil
}

func (d *Debugbar) store(ctx context.Context, rec *Record, from *recorder) {
	if err := d.history.store(ctx, rec, from.take(), d.cfg.Collectors); err != nil {
		slog.WarnContext(ctx, "The debugbar couldn't store a record", "error", err)
	}
}
