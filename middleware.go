package debugbar

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"html"
	"log/slog"
	"mime"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"time"

	laravel "go.laravel.com"
	"go.laravel.com/config"
	"go.laravel.com/session"
	"go.laravel.com/view"
	"go.laravel.com/web"
)

const (
	mask        = "••••••"
	stackCookie = "laravel_debugbar_stack"
	bodyLimit   = 64 * 1024
)

var maskedFields = []string{
	"password", "password_confirmation", "token", "_token", "secret", "api_key",
	"code", "two_factor", "setup", "qrCode", "qr_code", "recoveryCodes", "recovery_codes",
	"plainTextToken", "plain_text_token",
	"current_password", "otpauth_url", "otpauthUrl", "qr_code_svg", "qrCodeSvg", "setup_key", "setupKey",
}

var urlHeaders = []string{"referer", "location", "x-inertia-location", "x-inertia-redirect"}

// CollectRequests records each request and adds the bar to HTML pages.
type CollectRequests struct {
	bar *Debugbar
}

// Handle records the request that next answers.
func (m CollectRequests) Handle(r *web.Request, next web.Next) *web.Response {
	d := m.bar
	if d.skips(r.URL.Path) {
		return next(r)
	}

	started := time.Now()
	rec := newRecorder(d.cfg.Enabled)
	stored := d.requestRecord(r)
	stacked := stackedIDs(r)

	res := next(r.WithContext(withRecorder(r, rec)))
	if !rec.active.Load() {
		return res
	}
	stored.DurationMS = milliseconds(time.Since(started))
	media := d.recordResponse(r, res, rec, stored)
	if media == "text/html" && d.cfg.Inject && res.Body != nil {
		d.inject(r, res, stored.ID, stacked)
	}
	passStack(res, stored, stacked, media)
	d.addTimingHeaders(res, stored, rec)
	d.saveWhenSent(r, res, stored, rec, started)

	return res
}

func (d *Debugbar) requestRecord(r *web.Request) *Record {
	stored := newRecord(d.history.nextID(), KindRequest, r.Method, d.cfg.maskQuery(r.URL.RequestURI()))
	stored.IP = ptr(r.IP())
	stored.RequestHeaders = d.headers(r.Header)
	stored.Cookies = d.cookies(r.Cookies())
	stored.RequestBody = d.body(r)

	return stored
}

func (d *Debugbar) recordResponse(r *web.Request, res *web.Response, rec *recorder, stored *Record) string {
	stored.Status = statusOr(res.Status, http.StatusOK)
	stored.Environment = environment(r)
	stored.MemoryPeakBytes = peakMemory()
	d.route(r, stored)
	stored.Phases = rec.phases(r.Route(), time.Now())
	d.session(r, stored)

	res.Header.Set("X-Debugbar-Id", strconv.FormatUint(stored.ID, 10))
	stored.ResponseHeaders = d.headers(res.Header)
	media, _, _ := mime.ParseMediaType(res.Header.Get("Content-Type"))
	page := inertiaPage(media, res)
	if page != nil {
		stored.InertiaComponent = optional(fmt.Sprint(page["component"]))
		stored.InertiaPageFile = d.pageFile(fmt.Sprint(page["component"]))
		if d.cfg.CollectInertia {
			stored.InertiaProps = maskWhere(page["props"], d.cfg.masksField)
		}
	}
	d.views(r, rec, page != nil && media == "text/html")

	return media
}

func passStack(res *web.Response, stored *Record, stacked []uint64, media string) {
	switch {
	case stored.Status >= 300 && stored.Status < 400:
		ids := make([]string, 0, len(stacked)+1)
		for _, id := range append(stacked, stored.ID) {
			ids = append(ids, strconv.FormatUint(id, 10))
		}
		res.Header.Add("Set-Cookie", stackCookie+"="+strings.Join(ids, ".")+"; Path=/; HttpOnly; SameSite=Lax")
	case len(stacked) > 0 && media == "text/html":
		res.Header.Add("Set-Cookie", stackCookie+"=; Path=/; Max-Age=0")
	}
}

func (d *Debugbar) addTimingHeaders(res *web.Response, stored *Record, rec *recorder) {
	if d.cfg.ServerTiming {
		var database float64
		rec.collect(func(c *collected) { database = queryTime(c.queries) })
		res.Header.Set("Server-Timing", fmt.Sprintf("app;dur=%.2f, db;dur=%.2f", stored.DurationMS, database))
	}
	if d.cfg.Clockwork {
		res.Header.Set("X-Clockwork-Id", strconv.FormatUint(stored.ID, 10))
		res.Header.Set("X-Clockwork-Version", "9")
		res.Header.Set("X-Clockwork-Path", "/__clockwork/")
	}
}

func (d *Debugbar) saveWhenSent(r *web.Request, res *web.Response, stored *Record, rec *recorder, started time.Time) {
	save := func(ctx context.Context) {
		if err := d.history.store(ctx, stored, rec.take(), d.cfg.Collectors); err != nil {
			slog.WarnContext(ctx, "The debugbar couldn't store a request", "error", err)
		}
	}
	if res.Body != nil {
		save(r)
		return
	}
	r.AfterResponse(func() {
		stored.DurationMS = milliseconds(time.Since(started))
		save(context.WithoutCancel(r))
	})
}

func statusOr(status, fallback int) int {
	if status == 0 {
		return fallback
	}

	return status
}

func (d *Debugbar) skips(path string) bool {
	if strings.HasPrefix(path, d.cfg.RoutePrefix+"/") || strings.HasPrefix(path, "/vendor/debugbar/") || strings.HasPrefix(path, "/__clockwork/") {
		return true
	}

	return slices.ContainsFunc(d.cfg.Except, func(pattern string) bool {
		return wildcard("/"+strings.TrimLeft(pattern, "/"), path)
	})
}

func (d *Debugbar) headers(header http.Header) Pairs {
	pairs := Pairs{}
	if !d.cfg.CollectHeaders {
		return pairs
	}
	names := make([]string, 0, len(header))
	for name := range header {
		lower := strings.ToLower(name)
		if !strings.HasPrefix(lower, "x-debugbar") && !strings.HasPrefix(lower, "x-clockwork") {
			names = append(names, name)
		}
	}
	slices.Sort(names)
	for _, name := range names {
		for _, value := range header[name] {
			switch {
			case d.cfg.masks(name):
				value = mask
			case namedIn(urlHeaders, name):
				value = d.cfg.maskQuery(value)
			}
			pairs = append(pairs, [2]string{strings.ToLower(name), value})
		}
	}

	return pairs
}

func (d *Debugbar) cookies(cookies []*http.Cookie) Pairs {
	pairs := Pairs{}
	for _, cookie := range cookies {
		if cookie.Name == stackCookie {
			continue
		}
		value := cookie.Value
		if d.cfg.masksCookie(cookie.Name) {
			value = mask
		}
		pairs = append(pairs, [2]string{cookie.Name, value})
	}

	return pairs
}

func (d *Debugbar) body(r *web.Request) any {
	media, _, _ := mime.ParseMediaType(r.Header.Get("Content-Type"))
	readable := media == "application/json" || media == "application/x-www-form-urlencoded"
	if !d.cfg.CollectBody || !readable || r.ContentLength <= 0 || r.ContentLength > bodyLimit {
		return nil
	}
	raw, err := r.PeekBody(bodyLimit)
	if err != nil {
		return nil
	}
	var value any
	if media == "application/json" {
		if json.Unmarshal(raw, &value) != nil {
			return nil
		}
	} else {
		form, err := url.ParseQuery(string(raw))
		if err != nil {
			return nil
		}
		fields := map[string]any{}
		for key, values := range form {
			fields[key] = strings.Join(values, ",")
		}
		value = fields
	}

	return maskWhere(value, d.cfg.masksField)
}

func maskWhere(value any, secret func(key string) bool) any {
	switch value := value.(type) {
	case map[string]any:
		return maskMap(value, secret)
	case []any:
		copied := make([]any, len(value))
		for i, inner := range value {
			copied[i] = maskWhere(inner, secret)
		}

		return copied
	}

	return value
}

func maskMap(values map[string]any, secret func(key string) bool) map[string]any {
	masked := make(map[string]any, len(values))
	for key, value := range values {
		if secret(key) {
			masked[key] = mask
			continue
		}
		masked[key] = maskWhere(value, secret)
	}

	return masked
}

func (d *Debugbar) route(r *web.Request, stored *Record) {
	route := r.Route()
	if route.URI == "" {
		return
	}
	stored.Route = ptr(route.URI)
	stored.RouteName = optional(route.Name)
	stored.Handler = optional(route.Handler)
	stored.Middleware = orEmpty(slices.DeleteFunc(slices.Clone(route.Middleware), func(name string) bool { return name == phaseMarkerName }))
}

func (d *Debugbar) session(r *web.Request, stored *Record) {
	if !r.HasSession() {
		return
	}
	s := r.Session()
	if d.cfg.CollectSession {
		stored.Session = maskMap(s.All(), d.cfg.masksSessionKey)
		d.maskIntendedURL(stored.Session)
	}
	if d.cfg.CollectUser {
		if id := s.Get(session.UserIDKey); id != nil && id != "" {
			stored.User = map[string]any{"id": fmt.Sprint(id), "column": "id"}
		} else {
			stored.User = map[string]any{"guest": true}
		}
	}
}

func (d *Debugbar) maskIntendedURL(session map[string]any) {
	url, _ := session["url"].(map[string]any)
	if intended, ok := url["intended"].(string); ok {
		url["intended"] = d.cfg.maskQuery(intended)
	}
}

var sessionSecretNames = []string{"password", "token", "secret", "api_key", "credentials", "two_factor"}

// views records the view the request rendered. Inertia renders its root view
// itself, so an Inertia page records the default root view, app.
func (d *Debugbar) views(r *web.Request, rec *recorder, inertiaPage bool) {
	d.subViews(rec)
	name, data, ok := r.RenderedView()
	rendered := ok
	if !ok && inertiaPage && d.viewFile("app") != "" {
		name, ok = "app", true
	}
	if !ok || d.cfg.excludesView(name) {
		return
	}
	fields := Pairs{{"view", name}}
	if file := d.viewFile(name); file != "" {
		fields = append(fields, [2]string{"file", file})
	}
	value, params := d.viewData(data)
	if value != nil {
		fields = append(fields, [2]string{"params", strconv.Itoa(params)})
	}
	activity := Activity{Kind: ActivityViews, Message: name, Fields: fields, AtMS: rec.since(time.Now()), Value: value}
	started, ended := rec.pageRender()
	switch {
	case rendered && !ended.IsZero() && !started.IsZero():
		activity.AtMS, activity.DurationMS = rec.since(ended), ptr(milliseconds(ended.Sub(started)))
	case !started.IsZero():
		activity.AtMS = rec.since(started)
	}
	rec.addActivity(activity)
}

// viewData returns the data a view received and how many parameters
// it holds: the keys of a map or struct, the items of a list, or 1.
func (d *Debugbar) viewData(data any) (any, int) {
	if data == nil {
		return nil, 0
	}
	encoded, err := json.Marshal(data)
	if err != nil || len(encoded) > bodyLimit {
		return nil, 0
	}
	var value any
	if json.Unmarshal(encoded, &value) != nil {
		return nil, 0
	}
	value = maskWhere(value, d.cfg.masksField)
	switch value := value.(type) {
	case map[string]any:
		return value, len(value)
	case []any:
		return value, len(value)
	}

	return value, 1
}

func (d *Debugbar) viewFile(name string) string {
	if strings.Contains(name, "::") {
		return ""
	}
	file := filepath.Join("resources", "views", filepath.FromSlash(strings.ReplaceAll(name, ".", "/"))+".html")
	if _, err := os.Stat(filepath.Join(d.root, file)); err != nil {
		return ""
	}

	return file
}

func (d *Debugbar) pageFile(component string) *string {
	for _, extension := range []string{"tsx", "jsx", "ts", "js", "vue", "svelte"} {
		file := "resources/js/pages/" + component + "." + extension
		if _, err := os.Stat(filepath.Join(d.root, file)); err == nil {
			return &file
		}
	}

	return nil
}

func inertiaPage(media string, res *web.Response) map[string]any {
	var raw []byte
	switch {
	case media == "application/json" && res.Header.Get("X-Inertia") != "":
		raw = res.Body
	case media == "text/html":
		start := bytes.Index(res.Body, []byte("<script data-page="))
		if start < 0 {
			return nil
		}
		script := res.Body[start:]
		open := bytes.IndexByte(script, '>')
		end := bytes.Index(script, []byte("</script>"))
		if open < 0 || end < open {
			return nil
		}
		raw = []byte(html.UnescapeString(string(script[open+1 : end])))
	default:
		return nil
	}
	var page map[string]any
	if json.Unmarshal(raw, &page) != nil || page["component"] == nil {
		return nil
	}

	return page
}

func (d *Debugbar) inject(r *web.Request, res *web.Response, id uint64, stacked []uint64) {
	boot, err := json.Marshal(map[string]any{
		"id":       id,
		"language": "go",
		"editor":   d.cfg.Editor,
		"root":     d.cfg.editorRoot(d.root),
		"prefix":   d.cfg.RoutePrefix,
		"stacked":  orEmpty(stacked),
		"features": map[string]bool{
			"logs":             d.cfg.LogTail,
			"config":           d.cfg.CollectConfig,
			"explain":          d.cfg.Explain,
			"query_result":     d.cfg.ShowQueryResult,
			"timeline_queries": d.cfg.TimelineQueries,
			"annotations":      d.history.annotations() != nil,
		},
	})
	if err != nil {
		return
	}
	snippet := fmt.Appendf(nil,
		`<script>window.__debugbar = %s;</script><script src="%s" defer></script>`,
		bytes.ReplaceAll(boot, []byte("</"), []byte(`<\/`)),
		view.VendorAsset(r, "debugbar", "debugbar.js"),
	)
	res.Body = insertBeforeBody(res.Body, snippet)
	if res.Header.Get("Content-Length") != "" {
		res.Header.Set("Content-Length", strconv.Itoa(len(res.Body)))
	}
}

func insertBeforeBody(page, snippet []byte) []byte {
	at := bytes.LastIndex(page, []byte("</body>"))
	if at < 0 {
		return append(page, snippet...)
	}

	return bytes.Join([][]byte{page[:at], snippet, page[at:]}, nil)
}

func stackedIDs(r *web.Request) []uint64 {
	cookie, err := r.Cookie(stackCookie)
	if err != nil {
		return nil
	}
	var ids []uint64
	for part := range strings.SplitSeq(cookie.Value, ".") {
		if id, err := strconv.ParseUint(part, 10, 64); err == nil {
			ids = append(ids, id)
		}
	}

	return ids
}

func environment(r *web.Request) map[string]any {
	cfg := config.From(r)

	return map[string]any{
		"laravel_version": laravel.Version,
		"go_version":      runtime.Version(),
		"app_name":        cfg.App.Name,
		"environment":     string(cfg.App.Env),
		"debug":           cfg.App.Debug,
		"url":             cfg.App.URL,
		"locale":          cfg.App.Locale,
	}
}

func (d *Debugbar) subViews(rec *recorder) {
	for _, note := range rec.subViews() {
		name := note.site.name
		if d.cfg.excludesView(name) {
			continue
		}
		fields := Pairs{{"view", name}}
		file := d.location(note.site)
		if name != unnamedRender {
			file = d.viewFile(name)
		}
		if file != "" {
			fields = append(fields, [2]string{"file", file})
		}
		rec.addActivity(Activity{Kind: ActivityViews, Message: name, Fields: fields, AtMS: rec.since(note.at)})
	}
}

func (d *Debugbar) location(site *renderSite) string {
	file := site.file
	if relative, err := filepath.Rel(d.root, file); err == nil && !strings.HasPrefix(relative, "..") {
		file = relative
	}

	return filepath.ToSlash(file) + ":" + strconv.Itoa(site.line)
}
