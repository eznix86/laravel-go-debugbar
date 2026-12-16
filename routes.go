package debugbar

import (
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"go.laravel.com/cache"
	"go.laravel.com/config"
	"go.laravel.com/web"
)

var secretNames = []string{"secret", "password", "key", "token", "dsn", "url", "credentials"}

func (d *Debugbar) index(r *web.Request) *web.Response {
	if !d.cfg.allowsHistoryFrom(r.IP()) {
		return web.Abort(http.StatusForbidden)
	}
	query := r.URL.Query()
	limit, err := strconv.Atoi(query.Get("limit"))
	if err != nil || limit < 1 || limit > 500 {
		limit = 50
	}
	offset, _ := strconv.Atoi(query.Get("offset"))
	summaries, err := d.history.Summaries(r, Filter{
		Method: query.Get("method"),
		URI:    query.Get("uri"),
		IP:     query.Get("ip"),
		Kind:   Kind(query.Get("kind")),
		Offset: max(offset, 0),
		Limit:  limit,
	})
	if err != nil {
		return web.Fail(err)
	}

	return web.JSON(summaries)
}

func (d *Debugbar) find(r *web.Request) (*Record, *web.Response) {
	if !d.cfg.allowsRecordFrom(r.IP()) {
		return nil, web.Abort(http.StatusForbidden)
	}
	id, err := strconv.ParseUint(r.PathValue("id"), 10, 64)
	if err != nil {
		return nil, web.Abort(http.StatusNotFound)
	}
	rec, err := d.history.Find(r, id)
	if err != nil {
		return nil, web.Fail(err)
	}
	if rec == nil {
		return nil, web.Abort(http.StatusNotFound)
	}

	return rec, nil
}

func (d *Debugbar) show(r *web.Request) *web.Response {
	rec, failed := d.find(r)
	if failed != nil {
		return failed
	}

	return web.JSON(rec)
}

func (d *Debugbar) destroy(r *web.Request) *web.Response {
	if !d.cfg.allowsHistoryFrom(r.IP()) {
		return web.Abort(http.StatusForbidden)
	}
	if err := d.history.Clear(r); err != nil {
		return web.Fail(err)
	}

	return web.NoContent()
}

func (d *Debugbar) query(r *web.Request) (Query, *web.Response) {
	rec, failed := d.find(r)
	if failed != nil {
		return Query{}, failed
	}
	index, err := strconv.Atoi(r.PathValue("index"))
	if err != nil || index < 0 || index >= len(rec.Queries) {
		return Query{}, web.Abort(http.StatusNotFound)
	}

	return rec.Queries[index], nil
}

func (d *Debugbar) explain(r *web.Request) *web.Response {
	q, failed := d.query(r)
	if failed != nil {
		return failed
	}
	if !q.Explainable {
		return unprocessable("This query can't be explained.")
	}
	lines, err := plan(r, q)
	if err != nil {
		return unprocessable(err.Error())
	}

	return web.JSON(map[string]any{"plan": lines})
}

func (d *Debugbar) result(r *web.Request) *web.Response {
	q, failed := d.query(r)
	if failed != nil {
		return failed
	}
	if !q.Runnable {
		return unprocessable("This query can't be run again.")
	}
	rows, err := result(r, q.SQL)
	if err != nil {
		return unprocessable(err.Error())
	}

	return web.JSON(rows)
}

func (d *Debugbar) forgetCache(r *web.Request) *web.Response {
	if !d.cfg.allowsHistoryFrom(r.IP()) {
		return web.Abort(http.StatusForbidden)
	}
	key := r.URL.Query().Get("key")
	if key == "" {
		return unprocessable("A key is required.")
	}
	store := cache.From(r)
	if name := r.URL.Query().Get("store"); name != "" {
		store = cache.Use(name)
	}
	had, err := store.Has(r, key)
	if err == nil && had {
		err = store.Forget(r, key)
	}
	if err != nil {
		return unprocessable(err.Error())
	}

	return web.JSON(map[string]bool{"forgotten": had})
}

func (d *Debugbar) logs(r *web.Request) *web.Response {
	if !d.cfg.LogTail || !d.cfg.allowsHistoryFrom(r.IP()) {
		return web.Abort(http.StatusForbidden)
	}
	files, _ := filepath.Glob(config.From(r).App.StoragePath("logs", "laravel*.log"))
	if len(files) == 0 {
		return web.JSON(map[string]any{"file": nil, "lines": []string{}})
	}
	slices.Sort(files)
	newest := files[len(files)-1]
	content, err := os.ReadFile(newest)
	if err != nil {
		return web.Fail(err)
	}
	lines := strings.Split(strings.TrimRight(string(content), "\n"), "\n")

	return web.JSON(map[string]any{"file": newest, "lines": lines[max(len(lines)-d.cfg.LogTailLines, 0):]})
}

func (d *Debugbar) configValues(r *web.Request) *web.Response {
	if !d.cfg.CollectConfig || !d.cfg.allowsHistoryFrom(r.IP()) {
		return web.Abort(http.StatusForbidden)
	}
	encoded, err := json.Marshal(withoutPasswordFuncs(config.From(r)))
	if err != nil {
		return web.Fail(err)
	}
	var values any
	if err := json.Unmarshal(encoded, &values); err != nil {
		return web.Fail(err)
	}
	pretty, err := json.MarshalIndent(maskSecrets(values), "", "    ")
	if err != nil {
		return web.Fail(err)
	}

	return web.JSON(map[string]any{"lines": strings.Split(string(pretty), "\n")})
}

type connectionView struct {
	config.Connection
	Password *struct{} `json:",omitempty"`
}

type databaseView struct {
	config.Database
	Password    *struct{} `json:",omitempty"`
	Connections map[string]connectionView
}

type configView struct {
	*config.Config
	Database databaseView
}

func withoutPasswordFuncs(cfg *config.Config) configView {
	database := databaseView{Database: cfg.Database}
	if cfg.Database.Connections != nil {
		database.Connections = make(map[string]connectionView, len(cfg.Database.Connections))
		for name, connection := range cfg.Database.Connections {
			database.Connections[name] = connectionView{Connection: connection}
		}
	}

	return configView{Config: cfg, Database: database}
}

func maskSecrets(value any) any {
	switch value := value.(type) {
	case map[string]any:
		for key, inner := range value {
			lower := strings.ToLower(key)
			if slices.ContainsFunc(secretNames, func(secret string) bool { return strings.Contains(lower, secret) }) {
				value[key] = mask
				continue
			}
			value[key] = maskSecrets(inner)
		}
	case []any:
		for i, inner := range value {
			value[i] = maskSecrets(inner)
		}
	}

	return value
}

func unprocessable(message string) *web.Response {
	return web.JSON(map[string]string{"message": message}).WithStatus(http.StatusUnprocessableEntity)
}
