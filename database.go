package debugbar

import (
	"context"
	"encoding/json"

	"go.laravel.com/db"
)

// DatabaseStorage keeps records in the application's database, in the table
// that the package's migration creates. DEBUGBAR_STORAGE=database selects it.
type DatabaseStorage struct {
	Table string
}

type summaryRow struct {
	ID         int64   `db:"id"`
	Kind       string  `db:"kind"`
	TimeMS     int64   `db:"time_ms"`
	Method     string  `db:"method"`
	URI        string  `db:"uri"`
	Status     int     `db:"status"`
	DurationMS float64 `db:"duration_ms"`
	IP         *string `db:"ip"`
	Queries    int     `db:"queries"`
	Messages   int     `db:"messages"`
	Exceptions int     `db:"exceptions"`
}

func (s *DatabaseStorage) Save(ctx context.Context, rec *Record) error {
	encoded, err := json.Marshal(rec)
	if err != nil {
		return err
	}
	summary := rec.Summary()

	return db.Table(s.Table).Insert(ctx, db.Values{
		"id":          int64(summary.ID),
		"kind":        string(summary.Kind),
		"time_ms":     summary.TimeMS,
		"method":      summary.Method,
		"uri":         summary.URI,
		"status":      summary.Status,
		"duration_ms": summary.DurationMS,
		"ip":          summary.IP,
		"queries":     summary.Queries,
		"messages":    summary.Messages,
		"exceptions":  summary.Exceptions,
		"record":      string(encoded),
	})
}

func (s *DatabaseStorage) Find(ctx context.Context, id uint64) (*Record, error) {
	encoded, err := db.Table(s.Table).WhereEq("id", int64(id)).Pluck[string](ctx, "record")
	if err != nil || len(encoded) == 0 {
		return nil, err
	}
	var rec Record
	if json.Unmarshal([]byte(encoded[0]), &rec) != nil {
		return nil, nil
	}

	return &rec, nil
}

func (s *DatabaseStorage) Summaries(ctx context.Context) ([]Summary, error) {
	rows, err := db.Table(s.Table).
		Select("id", "kind", "time_ms", "method", "uri", "status", "duration_ms", "ip", "queries", "messages", "exceptions").
		OrderByDesc("id").
		Get[summaryRow](ctx)
	if err != nil {
		return nil, err
	}
	summaries := make([]Summary, 0, len(rows))
	for _, row := range rows {
		summaries = append(summaries, Summary{
			ID: uint64(row.ID), Kind: Kind(row.Kind), TimeMS: row.TimeMS, Method: row.Method, URI: row.URI,
			Status: row.Status, DurationMS: row.DurationMS, IP: row.IP,
			Queries: row.Queries, Messages: row.Messages, Exceptions: row.Exceptions,
		})
	}

	return summaries, nil
}

func (s *DatabaseStorage) Clear(ctx context.Context) error {
	_, err := db.Table(s.Table).Delete(ctx)

	return err
}

func (s *DatabaseStorage) Prune(ctx context.Context, keep int, oldest uint64) error {
	if _, err := db.Table(s.Table).WhereLt("id", int64(oldest)).Delete(ctx); err != nil {
		return err
	}
	cutoff, err := db.Table(s.Table).OrderByDesc("id").Offset(keep).Limit(1).Pluck[int64](ctx, "id")
	if err != nil || len(cutoff) == 0 {
		return err
	}
	_, err = db.Table(s.Table).Where("id", "<=", cutoff[0]).Delete(ctx)

	return err
}

const annotationsTable = "debugbar_annotations"

func (s *DatabaseStorage) SaveAnnotation(ctx context.Context, annotation *Annotation) error {
	encoded, err := json.Marshal(annotation)
	if err != nil {
		return err
	}

	return db.Transaction(ctx, func(ctx context.Context) error {
		if _, err := db.Table(annotationsTable).WhereEq("id", int64(annotation.ID)).Delete(ctx); err != nil {
			return err
		}

		return db.Table(annotationsTable).Insert(ctx, db.Values{
			"id":         int64(annotation.ID),
			"status":     annotation.Status,
			"created_ms": annotation.CreatedMS,
			"annotation": string(encoded),
		})
	})
}

func (s *DatabaseStorage) Annotations(ctx context.Context) ([]Annotation, error) {
	rows, err := db.Table(annotationsTable).OrderBy("id").Pluck[string](ctx, "annotation")
	if err != nil {
		return nil, err
	}
	annotations := make([]Annotation, 0, len(rows))
	for _, encoded := range rows {
		var annotation Annotation
		if json.Unmarshal([]byte(encoded), &annotation) == nil {
			annotations = append(annotations, annotation)
		}
	}

	return annotations, nil
}

func (s *DatabaseStorage) DeleteAnnotation(ctx context.Context, id uint64) error {
	_, err := db.Table(annotationsTable).WhereEq("id", int64(id)).Delete(ctx)

	return err
}
