package debugbar

import (
	"cmp"
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"slices"
	"strconv"
	"strings"
	"time"

	laravel "go.laravel.com"
	"go.laravel.com/console"
)

// FindCommand lists the stored records, newest first.
type FindCommand struct {
	bar    *Debugbar
	filter Filter
	issues bool
	json   bool
}

func (*FindCommand) Name() string { return "debugbar:find" }
func (*FindCommand) Description() string {
	return "List the requests, commands, and jobs that the debugbar stored, newest first"
}

func (f *FindCommand) Flags(flags *flag.FlagSet) {
	f.filter = Filter{Limit: 20}
	flags.StringVar(&f.filter.Method, "method", "", "Only this HTTP `method`, such as GET")
	flags.StringVar(&f.filter.URI, "uri", "", "Only URIs that match this `pattern`, such as /users/*")
	flags.StringVar(&f.filter.IP, "ip", "", "Only this client `IP`")
	flags.Func("kind", "Only `request`, command, or job", func(value string) error {
		if !slices.Contains([]Kind{KindRequest, KindCommand, KindJob}, Kind(value)) {
			return fmt.Errorf("use request, command, or job")
		}
		f.filter.Kind = Kind(value)
		return nil
	})
	flags.BoolVar(&f.issues, "issues", false, "Only records with an exception or a failed status")
	flags.IntVar(&f.filter.Limit, "limit", 20, "How many `records` to list")
	flags.BoolVar(&f.json, "json", false, "Print JSON instead of a table")
}

func (f *FindCommand) Run(ctx context.Context, c *console.Console) error {
	limit := f.filter.Limit
	filter := f.filter
	filter.Limit = 0
	all, err := f.bar.history.Summaries(ctx, filter)
	if err != nil {
		return err
	}
	summaries := []Summary{}
	for _, summary := range all {
		if len(summaries) == limit {
			break
		}
		if !f.issues || summary.Exceptions > 0 || summary.Failed() {
			summaries = append(summaries, summary)
		}
	}

	if f.json {
		return printJSON(c, summaries)
	}
	if len(summaries) == 0 {
		c.Info("The debugbar has no stored records.")
		return nil
	}
	rows := make([][]string, 0, len(summaries))
	now := time.Now().UnixMilli()
	for _, s := range summaries {
		rows = append(rows, []string{
			strconv.FormatUint(s.ID, 10), ago(now - s.TimeMS), string(s.Kind), s.Method, s.URI,
			strconv.Itoa(s.Status), fmt.Sprintf("%.1f ms", s.DurationMS), strconv.Itoa(s.Queries), strconv.Itoa(s.Exceptions),
		})
	}
	c.Table([]string{"ID", "When", "Kind", "Method", "URI", "Status", "Duration", "Queries", "Exceptions"}, rows)

	return nil
}

// GetCommand shows one stored record.
type GetCommand struct {
	bar  *Debugbar
	json bool
}

func (*GetCommand) Name() string { return "debugbar:get" }
func (*GetCommand) Description() string {
	return "Show one stored record: a request, a command, or a job"
}

func (g *GetCommand) Flags(flags *flag.FlagSet) {
	flags.BoolVar(&g.json, "json", false, "Print the whole record as JSON")
}

func (*GetCommand) Arguments() []laravel.Argument {
	return []laravel.Argument{{Name: "ID", Description: "The record's ID, or latest", Required: true}}
}

func (g *GetCommand) Run(ctx context.Context, c *console.Console) error {
	rec, err := g.bar.lookup(ctx, c.Args[0])
	if err != nil || rec == nil {
		return cmp.Or(err, missing(c.Args[0]))
	}
	if g.json {
		return printJSON(c, rec)
	}

	activity := map[string]int{}
	for _, entry := range rec.Activity {
		activity[string(entry.Kind)]++
	}
	rows := [][]string{
		{"ID", strconv.FormatUint(rec.ID, 10)},
		{"Kind", string(rec.Kind)},
		{"Method", rec.Method},
		{"URI", rec.URI},
		{"Status", strconv.Itoa(rec.Status)},
		{"Duration", fmt.Sprintf("%.1f ms", rec.DurationMS)},
		{"Route", orDash(rec.Route)},
		{"Inertia", orDash(rec.InertiaComponent)},
		{"Queries", strconv.Itoa(len(rec.Queries))},
		{"Messages", strconv.Itoa(len(rec.Messages))},
		{"Measures", strconv.Itoa(len(rec.Measures))},
	}
	kinds := make([]string, 0, len(activity))
	for kind := range activity {
		kinds = append(kinds, kind)
	}
	slices.Sort(kinds)
	for _, kind := range kinds {
		rows = append(rows, []string{capitalize(kind), strconv.Itoa(activity[kind])})
	}
	for _, detail := range rec.Details {
		rows = append(rows, []string{capitalize(detail[0]), detail[1]})
	}
	c.Table([]string{"Field", "Value"}, rows)

	return nil
}

// QueriesCommand shows the queries of one stored record.
type QueriesCommand struct {
	bar     *Debugbar
	explain bool
	json    bool
}

func (*QueriesCommand) Name() string { return "debugbar:queries" }
func (*QueriesCommand) Description() string {
	return "Show the queries of one stored record, with its duplicates and repeated query shapes"
}

func (q *QueriesCommand) Flags(flags *flag.FlagSet) {
	flags.BoolVar(&q.explain, "explain", false, "Run EXPLAIN on each SELECT and show its plan")
	flags.BoolVar(&q.json, "json", false, "Print JSON instead of tables")
}

func (*QueriesCommand) Arguments() []laravel.Argument {
	return []laravel.Argument{{Name: "ID", Description: "The record's ID, or latest", Required: true}}
}

// Repeated is a query shape that ran more than once, which may be an N+1 query.
type Repeated struct {
	SQL     string  `json:"sql"`
	Count   int     `json:"count"`
	TotalMS float64 `json:"total_ms"`
}

func (q *QueriesCommand) Run(ctx context.Context, c *console.Console) error {
	rec, err := q.bar.lookup(ctx, c.Args[0])
	if err != nil || rec == nil {
		return cmp.Or(err, missing(c.Args[0]))
	}

	plans := map[int][]string{}
	if q.explain {
		plans = explainQueries(ctx, rec.Queries)
	}
	total := queryTime(rec.Queries)
	duplicates := 0
	for _, query := range rec.Queries {
		if query.Duplicate {
			duplicates++
		}
	}
	shapes := repeated(rec.Queries)

	if q.json {
		return printJSON(c, map[string]any{
			"queries": rec.Queries, "excluded": rec.QueriesExcluded, "duplicates": duplicates, "repeated": shapes, "plans": plans,
		})
	}

	c.Info(fmt.Sprintf("%d queries in %.2f ms, %d excluded, %d duplicates, %d repeated shapes.",
		len(rec.Queries), total, rec.QueriesExcluded, duplicates, len(shapes)))
	if len(rec.Queries) == 0 {
		return nil
	}
	printQueryTable(c, rec.Queries)
	printPlans(c, rec.Queries, plans)
	printRepeated(c, shapes)

	return nil
}

func explainQueries(ctx context.Context, queries []Query) map[int][]string {
	plans := map[int][]string{}
	for i, query := range queries {
		if !query.Explainable {
			continue
		}
		lines, err := plan(ctx, query)
		if err != nil {
			lines = []string{"EXPLAIN failed: " + err.Error()}
		}
		plans[i] = lines
	}

	return plans
}

func printQueryTable(c *console.Console, queries []Query) {
	rows := make([][]string, 0, len(queries))
	for i, query := range queries {
		var flags []string
		if query.Duplicate {
			flags = append(flags, "duplicate")
		}
		if query.Slow {
			flags = append(flags, "slow")
		}
		rows = append(rows, []string{strconv.Itoa(i), fmt.Sprintf("%.2f ms", query.DurationMS), query.SQL, query.where(), strings.Join(flags, ", ")})
	}
	c.Table([]string{"#", "Time", "SQL", "Where", "Flags"}, rows)
}

func printPlans(c *console.Console, queries []Query, plans map[int][]string) {
	for i := range queries {
		lines, ok := plans[i]
		if !ok {
			continue
		}
		c.Line(fmt.Sprintf("Plan for query #%d:", i))
		for _, line := range lines {
			c.Line("  " + line)
		}
	}
}

func printRepeated(c *console.Console, shapes []Repeated) {
	if len(shapes) == 0 {
		return
	}
	c.Warn("Repeated query shapes, which may be N+1 queries:")
	rows := make([][]string, 0, len(shapes))
	for _, shape := range shapes {
		rows = append(rows, []string{strconv.Itoa(shape.Count), fmt.Sprintf("%.2f ms", shape.TotalMS), shape.SQL})
	}
	c.Table([]string{"Count", "Total", "SQL"}, rows)
}

// ClearCommand deletes every stored record.
type ClearCommand struct {
	bar *Debugbar
}

func (*ClearCommand) Name() string        { return "debugbar:clear" }
func (*ClearCommand) Description() string { return "Delete every record that the debugbar stored" }

func (cl *ClearCommand) Run(ctx context.Context, c *console.Console) error {
	if err := cl.bar.history.Clear(ctx); err != nil {
		return err
	}
	c.Info("The debugbar's stored records are deleted.")

	return nil
}

// AnnotationsCommand lists the notes that developers pinned to the page.
type AnnotationsCommand struct {
	bar  *Debugbar
	all  bool
	json bool
}

func (*AnnotationsCommand) Name() string { return "debugbar:annotations" }
func (*AnnotationsCommand) Description() string {
	return "Show the pending annotations as markdown, so an agent can act on them"
}

func (a *AnnotationsCommand) Flags(flags *flag.FlagSet) {
	flags.BoolVar(&a.all, "all", false, "Include the resolved annotations")
	flags.BoolVar(&a.json, "json", false, "Print the annotations as JSON")
}

func (a *AnnotationsCommand) Run(ctx context.Context, c *console.Console) error {
	store, err := a.bar.annotationsOf()
	if err != nil {
		return err
	}
	annotations, err := store.Annotations(ctx)
	if err != nil {
		return err
	}
	if !a.all {
		annotations = pendingAnnotations(annotations)
	}
	if a.json {
		return printJSON(c, orEmpty(annotations))
	}
	if len(annotations) == 0 {
		c.Info("There are no pending annotations.")
		return nil
	}
	c.Line(strings.TrimRight(annotationsMarkdown(annotations), "\n"))

	return nil
}

// ResolveAnnotationCommand marks annotations as resolved.
type ResolveAnnotationCommand struct {
	bar *Debugbar
}

func (*ResolveAnnotationCommand) Name() string { return "debugbar:annotations:resolve" }
func (*ResolveAnnotationCommand) Description() string {
	return "Mark one annotation, or all pending ones, as resolved"
}

func (*ResolveAnnotationCommand) Arguments() []laravel.Argument {
	return []laravel.Argument{{Name: "ID", Description: "The annotation's ID, or all", Required: true}}
}

func (r *ResolveAnnotationCommand) Run(ctx context.Context, c *console.Console) error {
	store, err := r.bar.annotationsOf()
	if err != nil {
		return err
	}
	annotations, err := store.Annotations(ctx)
	if err != nil {
		return err
	}
	matching, err := matchingAnnotations(annotations, c.Args[0])
	if err != nil {
		return err
	}
	resolved := 0
	for _, annotation := range matching {
		if annotation.Status == AnnotationResolved {
			continue
		}
		setAnnotationStatus(&annotation, AnnotationResolved)
		if err := store.SaveAnnotation(ctx, &annotation); err != nil {
			return err
		}
		resolved++
	}
	noun := "annotations"
	if resolved == 1 {
		noun = "annotation"
	}
	c.Info(fmt.Sprintf("%d %s resolved.", resolved, noun))

	return nil
}

func matchingAnnotations(annotations []Annotation, target string) ([]Annotation, error) {
	if target == "all" {
		return annotations, nil
	}
	matching := slices.DeleteFunc(slices.Clone(annotations), func(a Annotation) bool { return strconv.FormatUint(a.ID, 10) != target })
	if len(matching) == 0 {
		return nil, &console.ExitError{Code: 1, Err: fmt.Errorf("the debugbar has no annotation %q", target)}
	}

	return matching, nil
}

// WatchAnnotationsCommand prints each pending annotation once, as soon as it is saved.
type WatchAnnotationsCommand struct {
	bar      *Debugbar
	interval time.Duration
	json     bool
}

func (*WatchAnnotationsCommand) Name() string { return "debugbar:annotations:watch" }
func (*WatchAnnotationsCommand) Description() string {
	return "Print the pending annotations, then each new one as it is saved, until stopped"
}

func (w *WatchAnnotationsCommand) Flags(flags *flag.FlagSet) {
	flags.DurationVar(&w.interval, "interval", time.Second, "How often to read the annotations")
	flags.BoolVar(&w.json, "json", false, "Print one JSON object per line instead of markdown")
}

func (*WatchAnnotationsCommand) Signals() []os.Signal { return []os.Signal{os.Interrupt} }

func (w *WatchAnnotationsCommand) Run(ctx context.Context, c *console.Console) error {
	if w.interval <= 0 {
		return &console.ExitError{Code: 1, Err: fmt.Errorf("--interval must be more than zero")}
	}
	store, err := w.bar.annotationsOf()
	if err != nil {
		return err
	}
	printer := &annotationPrinter{console: c, json: w.json, printed: map[uint64]bool{}}

	c.Info("Watching for annotations. Press Ctrl+C to stop.")
	if err := printer.printNew(ctx, store); err != nil {
		return err
	}
	ticker := time.NewTicker(w.interval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return nil
		case <-c.Signals:
			return nil
		case <-ticker.C:
			if err := printer.printNew(ctx, store); err != nil {
				return err
			}
		}
	}
}

type annotationPrinter struct {
	console *console.Console
	json    bool
	printed map[uint64]bool
	count   int
}

func (p *annotationPrinter) printNew(ctx context.Context, store AnnotationStorage) error {
	annotations, err := store.Annotations(ctx)
	if err != nil {
		return err
	}
	for _, annotation := range unseenPending(p.printed, annotations) {
		p.count++
		if !p.json {
			p.console.Line(annotation.markdown(p.count))
			continue
		}
		encoded, err := json.Marshal(annotation)
		if err != nil {
			return err
		}
		p.console.Line(string(encoded))
	}

	return nil
}

// SkillsCommand prints a skill file that teaches an AI agent the debugbar's commands.
type SkillsCommand struct{}

func (*SkillsCommand) Name() string { return "debugbar:skills" }
func (*SkillsCommand) Description() string {
	return "Print a skill file that teaches an AI agent how to use the debugbar"
}

func (*SkillsCommand) Run(_ context.Context, c *console.Console) error {
	c.Line(strings.TrimRight(skill, "\n"))

	return nil
}

func (d *Debugbar) annotationsOf() (AnnotationStorage, error) {
	store := d.history.annotations()
	if store == nil {
		return nil, &console.ExitError{Code: 1, Err: fmt.Errorf("the configured storage does not keep annotations")}
	}

	return store, nil
}

func (d *Debugbar) lookup(ctx context.Context, id string) (*Record, error) {
	if id == "latest" {
		return d.history.Latest(ctx)
	}
	parsed, err := strconv.ParseUint(id, 10, 64)
	if err != nil {
		return nil, nil
	}

	return d.history.Find(ctx, parsed)
}

func missing(id string) error {
	return &console.ExitError{Code: 1, Err: fmt.Errorf("the debugbar has no record %q", id)}
}

func repeated(queries []Query) []Repeated {
	var shapes []Repeated
	for _, query := range queries {
		i := slices.IndexFunc(shapes, func(shape Repeated) bool { return shape.SQL == query.SQL })
		if i < 0 {
			shapes = append(shapes, Repeated{SQL: query.SQL, Count: 1, TotalMS: query.DurationMS})
			continue
		}
		shapes[i].Count++
		shapes[i].TotalMS += query.DurationMS
	}
	shapes = slices.DeleteFunc(shapes, func(shape Repeated) bool { return shape.Count < 2 })
	slices.SortStableFunc(shapes, func(a, b Repeated) int { return b.Count - a.Count })

	return orEmpty(shapes)
}

func printJSON(c *console.Console, value any) error {
	encoded, err := json.MarshalIndent(value, "", "  ")
	if err != nil {
		return err
	}
	c.Line(string(encoded))

	return nil
}

func ago(ms int64) string {
	switch seconds := ms / 1000; {
	case seconds < 60:
		return fmt.Sprintf("%ds ago", seconds)
	case seconds < 3600:
		return fmt.Sprintf("%dm ago", seconds/60)
	case seconds < 86400:
		return fmt.Sprintf("%dh ago", seconds/3600)
	default:
		return fmt.Sprintf("%dd ago", seconds/86400)
	}
}

func orDash(value *string) string {
	if value == nil {
		return "-"
	}

	return *value
}

func capitalize(text string) string {
	if text == "" {
		return text
	}

	return strings.ToUpper(text[:1]) + text[1:]
}
