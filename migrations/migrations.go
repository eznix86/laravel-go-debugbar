// Package migrations creates the tables that DEBUGBAR_STORAGE=database keeps records and annotations in.
package migrations

import (
	"context"

	"go.laravel.com/db"
	"go.laravel.com/schema"
)

// All are the debug bar's migrations.
var All = []db.Migration{
	{Name: "2026_12_05_000000_create_debugbar_records_table", Run: createDebugbarRecordsTable},
	{Name: "2026_12_06_000000_create_debugbar_annotations_table", Run: createDebugbarAnnotationsTable},
}

func createDebugbarRecordsTable(ctx context.Context) error {
	return schema.Create(ctx, "debugbar_records", func(table *schema.Blueprint) {
		table.BigInteger("id").Primary()
		table.String("kind")
		table.BigInteger("time_ms")
		table.String("method")
		table.Text("uri")
		table.Integer("status")
		table.Double("duration_ms")
		table.String("ip").Nullable()
		table.Integer("queries")
		table.Integer("messages")
		table.Integer("exceptions")
		table.LongText("record")
	})
}

func createDebugbarAnnotationsTable(ctx context.Context) error {
	return schema.Create(ctx, "debugbar_annotations", func(table *schema.Blueprint) {
		table.BigInteger("id").Primary()
		table.String("status")
		table.BigInteger("created_ms")
		table.LongText("annotation")
	})
}
