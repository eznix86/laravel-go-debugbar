package debugbar

import "time"

// Pairs are name and value pairs, kept in order. They encode as [["name", "value"]].
type Pairs [][2]string

// Value returns the value of the first pair with name, or "".
func (p Pairs) Value(name string) string {
	for _, pair := range p {
		if pair[0] == name {
			return pair[1]
		}
	}

	return ""
}

// Kind is what a record recorded: an HTTP request, a console command or a queued job.
type Kind string

const (
	KindRequest Kind = "request"
	KindCommand Kind = "command"
	KindJob     Kind = "job"
)

// ActivityKind is the tab an activity shows in.
type ActivityKind string

const (
	ActivityCache      ActivityKind = "cache"
	ActivityRedis      ActivityKind = "redis"
	ActivityMail       ActivityKind = "mail"
	ActivityViews      ActivityKind = "views"
	ActivityHTTP       ActivityKind = "http"
	ActivityExceptions ActivityKind = "exceptions"

	ActivityNotification ActivityKind = "notification"
	ActivityBroadcast    ActivityKind = "broadcast"
)

// Query is one database statement.
type Query struct {
	SQL            string   `json:"sql"`
	Bindings       []string `json:"bindings"`
	BindingsHidden bool     `json:"bindings_hidden"`
	Origin         *string  `json:"origin"`
	Backtrace      []string `json:"backtrace"`
	Explainable    bool     `json:"explainable"`
	Runnable       bool     `json:"runnable"`
	Connection     string   `json:"connection"`
	Dialect        string   `json:"dialect"`
	Location       string   `json:"location"`
	StartMS        float64  `json:"start_ms"`
	DurationMS     float64  `json:"duration_ms"`
	Duplicate      bool     `json:"duplicate"`
	Slow           bool     `json:"slow"`
}

func (q Query) where() string {
	if q.Origin != nil {
		return *q.Origin
	}

	return q.Location
}

// MessageEntry is one log line or a value passed to [Dump] or [Message].
type MessageEntry struct {
	Level    string  `json:"level"`
	Target   string  `json:"target"`
	Message  string  `json:"message"`
	Fields   Pairs   `json:"fields"`
	AtMS     float64 `json:"at_ms"`
	Location *string `json:"location"`
	Value    any     `json:"value"`
}

// Activity is a cache, mail, notification, broadcast, HTTP client, view or exception entry.
type Activity struct {
	Kind       ActivityKind `json:"kind"`
	Message    string       `json:"message"`
	Fields     Pairs        `json:"fields"`
	AtMS       float64      `json:"at_ms"`
	DurationMS *float64     `json:"duration_ms"`
	Code       *CodeSnippet `json:"code"`
	Value      any          `json:"value,omitempty"`
}

// CodeSnippet is the source around a line.
type CodeSnippet struct {
	File      string   `json:"file"`
	Line      int      `json:"line"`
	StartLine int      `json:"start_line"`
	Lines     []string `json:"lines"`
}

// CustomTab is a tab that [Collect] or a [Collector] filled.
type CustomTab struct {
	Name    string `json:"name"`
	Entries []any  `json:"entries"`
}

// MeasureEntry is a timed part of a record.
type MeasureEntry struct {
	Label      string  `json:"label"`
	StartMS    float64 `json:"start_ms"`
	DurationMS float64 `json:"duration_ms"`
	Params     Pairs   `json:"params"`
}

// Record is everything the bar recorded for one request, command or job.
type Record struct {
	ID               uint64         `json:"id"`
	Kind             Kind           `json:"kind"`
	TimeMS           int64          `json:"time_ms"`
	Method           string         `json:"method"`
	URI              string         `json:"uri"`
	Status           int            `json:"status"`
	DurationMS       float64        `json:"duration_ms"`
	IP               *string        `json:"ip"`
	Details          Pairs          `json:"details"`
	Route            *string        `json:"route"`
	RouteName        *string        `json:"route_name"`
	Handler          *string        `json:"handler"`
	HandlerLocation  *string        `json:"handler_location"`
	Middleware       []string       `json:"middleware"`
	RequestHeaders   Pairs          `json:"request_headers"`
	ResponseHeaders  Pairs          `json:"response_headers"`
	InertiaComponent *string        `json:"inertia_component"`
	InertiaProps     any            `json:"inertia_props"`
	InertiaPageFile  *string        `json:"inertia_page_file"`
	RequestBody      any            `json:"request_body"`
	Cookies          Pairs          `json:"cookies"`
	Session          map[string]any `json:"session"`
	User             map[string]any `json:"user"`
	Environment      map[string]any `json:"environment"`
	MemoryPeakBytes  *uint64        `json:"memory_peak_bytes"`
	Queries          []Query        `json:"queries"`
	QueriesExcluded  int            `json:"queries_excluded"`
	Messages         []MessageEntry `json:"messages"`
	Activity         []Activity     `json:"activity"`
	Measures         []MeasureEntry `json:"measures"`
	Custom           []CustomTab    `json:"custom"`
	AI               []AISpan       `json:"ai"`
	Phases           []Phase        `json:"phases"`
}

func newRecord(id uint64, kind Kind, method, uri string) *Record {
	return &Record{
		ID:              id,
		Kind:            kind,
		TimeMS:          time.Now().UnixMilli(),
		Method:          method,
		URI:             uri,
		Details:         Pairs{},
		Middleware:      []string{},
		RequestHeaders:  Pairs{},
		ResponseHeaders: Pairs{},
		Cookies:         Pairs{},
		Queries:         []Query{},
		Messages:        []MessageEntry{},
		Activity:        []Activity{},
		Measures:        []MeasureEntry{},
		Custom:          []CustomTab{},
		AI:              []AISpan{},
		Phases:          []Phase{},
	}
}

// Summary is the part of a record that the request list shows.
type Summary struct {
	ID         uint64  `json:"id"`
	Kind       Kind    `json:"kind"`
	TimeMS     int64   `json:"time_ms"`
	Method     string  `json:"method"`
	URI        string  `json:"uri"`
	Status     int     `json:"status"`
	DurationMS float64 `json:"duration_ms"`
	IP         *string `json:"ip"`
	Queries    int     `json:"queries"`
	Messages   int     `json:"messages"`
	Exceptions int     `json:"exceptions"`
}

// Summary returns the record's summary.
func (r *Record) Summary() Summary {
	exceptions := 0
	for _, activity := range r.Activity {
		if activity.Kind == ActivityExceptions {
			exceptions++
		}
	}

	return Summary{
		ID:         r.ID,
		Kind:       r.Kind,
		TimeMS:     r.TimeMS,
		Method:     r.Method,
		URI:        r.URI,
		Status:     r.Status,
		DurationMS: r.DurationMS,
		IP:         r.IP,
		Queries:    len(r.Queries),
		Messages:   len(r.Messages),
		Exceptions: exceptions,
	}
}

// Failed reports whether the record is a 5xx request, or a command or job that did not exit with 0.
func (s Summary) Failed() bool {
	if s.Kind == KindRequest {
		return s.Status >= 500
	}

	return s.Status != 0
}

func milliseconds(d time.Duration) float64 {
	return float64(d.Microseconds()) / 1000
}

func ptr[T any](value T) *T {
	return &value
}
