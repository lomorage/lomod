package album

import (
	"context"
	"database/sql"
	"os"
	"strconv"
	. "testing"
	"time"

	"github.com/lomorage/lomod/common"
	"github.com/lomorage/lomod/common/asset"
	"github.com/lomorage/lomod/common/dbx"
	"github.com/lomorage/lomod/common/ext"
	"github.com/lomorage/lomod/common/migrator"
	"github.com/lomorage/lomod/common/types"
	"github.com/lomorage/lomod/migrations/sqls/lomod"
	. "gopkg.in/check.v1"
)

const testAssetCount = 10

type albumSuite struct {
	dbfile   string
	assetIDs map[int]string
}

var _ = Suite(&albumSuite{})

func TestAlbumSuite(t *T) {
	TestingT(t)
}

func (as *albumSuite) SetUpTest(c *C) {
	f, err := os.CreateTemp("", "")
	c.Assert(err, IsNil)
	c.Assert(f.Close(), IsNil)

	as.dbfile = f.Name()

	c.Assert(migrator.StartLomod(as.dbfile, ".", lomod.SchemaStatements, common.DefaultFolderPermission), IsNil)

	// insert 200 asset IDs for testing
	db, err := sql.Open("sqlite3", as.dbfile)
	c.Assert(err, IsNil)
	defer db.Close()

	// #1-2 is for user 0
	// #3-200 is for user 1
	as.assetIDs = make(map[int]string, testAssetCount)
	c.Assert(dbx.InQuery(db, func(ctx context.Context, tx *sql.Tx) error {
		for i := 0; i < 2; i++ {
			id, err := asset.InsertAsset(ctx, tx, 0, 0, 0, &types.Asset{Hash: strconv.Itoa(i)}, 0, 0, time.Now())
			if err != nil {
				return err
			}
			as.assetIDs[int(id)] = ""
		}
		for i := 2; i < testAssetCount; i++ {
			id, err := asset.InsertAsset(ctx, tx, 1, 0, 0, &types.Asset{Hash: strconv.Itoa(i)}, 0, 0, time.Now())
			if err != nil {
				return err
			}
			as.assetIDs[int(id)] = ""
		}
		return nil
	}), IsNil)
}

func (as *albumSuite) TearDownTest(c *C) {
	c.Assert(os.Remove(as.dbfile), IsNil)
}

func (as *albumSuite) TestAlbumBasic(c *C) {
	// 1. create 10 album
	// 2. list all albums
	// 3. add all asset into one album
	// 4. list all assets in the album
	// 5. delete the 10th album
	// 6. list all albums
	// 7. delete the asset, and it should be removed from album too

	db, err := sql.Open("sqlite3", as.dbfile)
	c.Assert(err, IsNil)
	defer db.Close()

	count := 10
	albums := make([]Album, count)
	for i := 0; i < count; i++ {
		albums[i] = Album{Title: "title: " + strconv.Itoa(i)}
	}
	ids := map[int64]Album{}
	for i := 0; i < count; i++ {
		c.Assert(dbx.InQuery(db, func(ctx context.Context, tx *sql.Tx) error {
			id, err := CreateAlbum(ctx, tx, 0, albums[i])
			albums[i].ID = int(id)
			ids[id] = albums[i]
			return err
		}), IsNil)
	}
	c.Assert(len(ids), Equals, count)

	var albumsReply *Albums
	c.Assert(dbx.InQuery(db, func(ctx context.Context, tx *sql.Tx) error {
		albumsReply, err = ListAlbums(ctx, tx, 0)
		if err != nil {
			return err
		}
		return nil
	}), IsNil)
	c.Assert(albumsReply, NotNil)
	c.Assert(len(albumsReply.Albums), Equals, count)

	c.Assert(dbx.InQuery(db, func(ctx context.Context, tx *sql.Tx) error {
		return AddAssets(ctx, tx, albums[0].ID, as.assetIDs)
	}), IsNil)

	var aids []types.AssetName
	c.Assert(dbx.InQuery(db, func(ctx context.Context, tx *sql.Tx) error {
		aids, err = ListAssets(ctx, tx, albums[0].ID, 0, 50)
		return err
	}), IsNil)

	c.Assert(len(aids), Equals, len(as.assetIDs))
	for _, a := range aids {
		id, err := ext.GetAssetIDByName(a.Name)
		c.Assert(err, IsNil)
		_, ok := as.assetIDs[id]
		c.Assert(ok, Equals, true)
	}

	deleteID := 0
	for id := range as.assetIDs {
		deleteID = id
		delete(as.assetIDs, id)
		break
	}
	c.Assert(dbx.InQuery(db, func(ctx context.Context, tx *sql.Tx) error {
		return DeleteAssets(ctx, tx, albums[0].ID, []int{deleteID})
	}), IsNil)

	c.Assert(dbx.InQuery(db, func(ctx context.Context, tx *sql.Tx) error {
		aids, err = ListAssets(ctx, tx, albums[0].ID, 0, 50)
		return err
	}), IsNil)

	c.Assert(len(aids), Equals, len(as.assetIDs))
	for _, a := range aids {
		id, err := ext.GetAssetIDByName(a.Name)
		c.Assert(err, IsNil)
		_, ok := as.assetIDs[id]
		c.Assert(ok, Equals, true)
	}
}

func TestAssetAlbumBatches(t *T) {
	ctx := context.Background()
	db, err := sql.Open("sqlite3", ":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback()
	if _, err := tx.Exec("create table asset_album(asset_id integer, album_id integer, unique(asset_id, album_id))"); err != nil {
		t.Fatal(err)
	}
	ids := make([]int, 1100)
	names := make([]string, len(ids))
	for i := range ids {
		ids[i] = i + 1
		names[i] = strconv.Itoa(ids[i]) + ".jpg"
		if _, err := tx.Exec("insert into asset_album values (?, 1), (?, 2)", ids[i], ids[i]); err != nil {
			t.Fatal(err)
		}
	}
	if err := DeleteAssets(ctx, tx, 1, ids); err != nil {
		t.Fatal(err)
	}
	for _, albumID := range []int{1, 2} {
		existing, missing, err := asset.SplitAssetIDs(ctx, tx, albumID, append(names, "1.png"))
		want := 0
		if albumID == 2 {
			want = len(ids)
		}
		if err != nil || len(existing) != want || len(missing) != len(ids)-want {
			t.Fatalf("album %d: existing=%d missing=%d err=%v", albumID, len(existing), len(missing), err)
		}
	}
}
