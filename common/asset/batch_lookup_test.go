package asset

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strconv"
	"testing"
	"time"

	"github.com/lomorage/lomod/common"
	"github.com/lomorage/lomod/common/types"
)

func TestBatchValidationAndScopedLookup(t *testing.T) {
	db, err := sql.Open("sqlite3", ":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	tx, err := db.Begin()
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback()
	if _, err := tx.Exec("create table asset (id integer primary key, user_id integer, hash text, ext_id integer, status integer default 0, create_time text default '2020-01-01 00:00:00+00:00', year integer default 2020, month integer default 1, day integer default 1, unique(user_id, hash))"); err != nil {
		t.Fatal(err)
	}

	ctx := context.Background()
	keys := make([]string, 0, 2204)
	names := make([]string, 0, 1102)
	for id := 1; id <= 1100; id++ {
		hash := fmt.Sprintf("%040x", id)
		if _, err := tx.Exec("insert into asset(id, user_id, hash, ext_id) values (?, 1, ?, 1)", id, hash); err != nil {
			t.Fatal(err)
		}
		keys = append(keys, strconv.Itoa(id), hash)
		names = append(names, strconv.Itoa(id))
	}
	shared := fmt.Sprintf("%040x", 1)
	if _, err := tx.Exec("insert into asset(id, user_id, hash, ext_id) values (1101, 2, ?, 2)", shared); err != nil {
		t.Fatal(err)
	}
	keys = append(keys, "1101", shared, "1.jpg")
	ids, missing, err := ValidateAssetIDs(ctx, tx, 1, keys)
	if err != nil || len(ids) != 1100 || len(missing) != 1 || missing[0] != "1101" {
		t.Fatalf("validation returned %d IDs, missing %v, err %v", len(ids), missing, err)
	}

	updated, err := UpdateAssetsStatus(ctx, tx, 1, types.AssetStatusFavorite, append(names, "1101", "1.jpg"), true)
	if err != nil || len(updated) != 1100 || updated["1.jpg"].Status != types.SetAssetStatus(0, types.AssetStatusFavorite) {
		t.Fatalf("status update returned %d assets, first update %v, err %v", len(updated), updated["1.jpg"], err)
	}
	var otherStatus int
	if err := tx.QueryRowContext(ctx, "select status from asset where id = 1101").Scan(&otherStatus); err != nil || otherStatus != 0 {
		t.Fatalf("other user's asset status = %d, err %v", otherStatus, err)
	}
	id, extID, err := GetAssetIDByHash(ctx, tx, 2, shared)
	if err != nil || id != 1101 || extID != 2 {
		t.Fatalf("lookup returned %d, %d, %v", id, extID, err)
	}
	if _, _, err := GetAssetIDByHash(ctx, tx, 0, shared); err != common.ErrAssetNotExistForUser {
		t.Fatalf("lookup without an owner returned %v", err)
	}
	if _, err := tx.Exec("create table user(id integer primary key, home_dir text); insert into user values (3, ?)", t.TempDir()); err != nil {
		t.Fatal(err)
	}
	if err := MoveAsset(ctx, tx, 3, shared, time.Time{}, 0755); !errors.Is(err, sql.ErrNoRows) {
		t.Fatalf("move of an asset owned by another user returned %v", err)
	}
}
