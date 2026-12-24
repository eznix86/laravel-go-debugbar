package debugbar_test

import (
	"context"

	"go.laravel.com/db"
)

func noisyQuery(ctx context.Context) error {
	rows, err := db.From(ctx).QueryContext(ctx, "select 2")
	if err != nil {
		return err
	}

	return rows.Close()
}
