package dbx

import (
	"context"
	"database/sql"
	"errors"
	"testing"
)

func TestInQueryContextRollsBackOnCancel(t *testing.T) {
	db, err := sql.Open("sqlite3", t.TempDir()+"/test.db")
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if _, err := db.Exec("create table sample (id integer)"); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	err = InQueryContext(ctx, db, func(ctx context.Context, tx *sql.Tx) error {
		if _, err := tx.ExecContext(ctx, "insert into sample values (1)"); err != nil {
			return err
		}
		cancel()
		return ctx.Err()
	})
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("got %v after cancellation, want context.Canceled", err)
	}
	var count int
	if err := db.QueryRow("select count(*) from sample").Scan(&count); err != nil || count != 0 {
		t.Fatalf("rows after cancellation = %d, err = %v", count, err)
	}
}
