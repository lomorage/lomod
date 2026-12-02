package lomod

import (
	"database/sql"
	"path/filepath"
	"strings"
	"testing"

	"github.com/lomorage/lomod/common/migrator"
)

func TestAssetDateIndexQueryPlan(t *testing.T) {
	dbFile := filepath.Join(t.TempDir(), "assets.db")
	if err := migrator.StartLomod(dbFile, "", SchemaStatements[:21], 0755); err != nil {
		t.Fatal(err)
	}
	db, err := sql.Open("sqlite3", dbFile)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	const insert = `
INSERT INTO asset(user_id, year, month, day, ext_id, hash, device_id, create_time, upload_time)
VALUES (1, 2020, 1, 1, 1, 'existing-asset', 1, 0, 0);
WITH RECURSIVE n(i) AS (VALUES(1) UNION ALL SELECT i+1 FROM n WHERE i < 5000)
INSERT INTO asset(user_id, year, month, day, ext_id, hash, device_id, create_time, upload_time)
SELECT 1, 2021+i%4, 1+i%12, 1+i%27, 1, printf('%040x',i), 1, 0, 0 FROM n;
`
	if _, err := db.Exec(insert); err != nil {
		t.Fatal(err)
	}
	if err := migrator.StartLomod(dbFile, "", SchemaStatements, 0755); err != nil {
		t.Fatal(err)
	}
	// Reopen as the server does after migrating, so SQLite loads the saved statistics.
	if err := db.Close(); err != nil {
		t.Fatal(err)
	}
	db, err = sql.Open("sqlite3", dbFile)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()

	const query = "SELECT id FROM asset WHERE user_id = 1 AND year = 2020 AND month = 1 AND day = 1 ORDER BY hash"
	var assetID int
	if err := db.QueryRow(query).Scan(&assetID); err != nil || assetID != 1 {
		t.Fatalf("asset after migration = %d, err = %v", assetID, err)
	}
	var stats string
	if err := db.QueryRow("SELECT stat FROM sqlite_stat1 WHERE idx = 'idx_asset_user_date'").Scan(&stats); err != nil || stats == "" {
		t.Fatalf("date index statistics = %q, err = %v", stats, err)
	}
	rows, err := db.Query("EXPLAIN QUERY PLAN " + query)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	var plan []string
	for rows.Next() {
		var id, parent, unused int
		var detail string
		if err := rows.Scan(&id, &parent, &unused, &detail); err != nil {
			t.Fatal(err)
		}
		plan = append(plan, detail)
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(strings.Join(plan, "\n"), "idx_asset_user_date") {
		t.Fatalf("query plan = %v", plan)
	}
}
