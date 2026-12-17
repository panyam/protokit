package gorm

import (
	"context"
	"testing"

	"github.com/panyam/protokit/names"
	"gorm.io/gorm/schema"

	"github.com/panyam/protokit/dal/tests/gen/gorm/dal/gorm"
	gormgen "github.com/panyam/protokit/dal/tests/gen/gorm/gorm"
)

// TestDALPrimaryKeyColumnMd5Sum checks the DAL's queries against GORM's own column for a primary
// key whose Go name puts a digit before a word. GORM names the Md5Sum field's column md5_sum.
func TestDALPrimaryKeyColumnMd5Sum(t *testing.T) {
	db := setupTestDB(t)
	if err := db.AutoMigrate(&gormgen.BlobGORM{}); err != nil {
		t.Fatalf("Failed to migrate: %v", err)
	}
	ctx := context.Background()
	blobs := &dal.BlobGORMDAL{}

	for _, sum := range []string{"abc", "def"} {
		if err := blobs.Create(ctx, db, &gormgen.BlobGORM{Md5Sum: sum, Name: "blob " + sum}); err != nil {
			t.Fatalf("Create(%s) failed: %v", sum, err)
		}
	}

	got, err := blobs.Get(ctx, db, "abc")
	if err != nil {
		t.Fatalf("Get failed: %v", err)
	}
	if got.Name != "blob abc" {
		t.Errorf("Get returned %q, want %q", got.Name, "blob abc")
	}

	if err := blobs.Save(ctx, db, &gormgen.BlobGORM{Md5Sum: "abc", Name: "renamed"}); err != nil {
		t.Fatalf("Save failed: %v", err)
	}

	batch, err := blobs.BatchGet(ctx, db, []string{"abc", "def"})
	if err != nil {
		t.Fatalf("BatchGet failed: %v", err)
	}
	if len(batch) != 2 {
		t.Errorf("BatchGet returned %d blobs, want 2", len(batch))
	}

	if err := blobs.Delete(ctx, db, "abc"); err != nil {
		t.Fatalf("Delete failed: %v", err)
	}
	if got, _ := blobs.Get(ctx, db, "abc"); got != nil {
		t.Errorf("Get after Delete returned %+v, want nil", got)
	}
}

// TestDALPrimaryKeyColumnBlobID checks Save against GORM's column for a primary key whose Go
// name ends in an initialism. GORM names the BlobID field's column blob_id.
func TestDALPrimaryKeyColumnBlobID(t *testing.T) {
	db := setupTestDB(t)
	if err := db.AutoMigrate(&gormgen.BlobRefGORM{}); err != nil {
		t.Fatalf("Failed to migrate: %v", err)
	}
	ctx := context.Background()
	refs := &dal.BlobRefGORMDAL{}

	if err := refs.Save(ctx, db, &gormgen.BlobRefGORM{BlobID: "r1", Note: "first"}); err != nil {
		t.Fatalf("Save (create) failed: %v", err)
	}
	if err := refs.Save(ctx, db, &gormgen.BlobRefGORM{BlobID: "r1", Note: "second"}); err != nil {
		t.Fatalf("Save (update) failed: %v", err)
	}
	got, err := refs.Get(ctx, db, "r1")
	if err != nil {
		t.Fatalf("Get failed: %v", err)
	}
	if got.Note != "second" {
		t.Errorf("Get returned %q, want %q", got.Note, "second")
	}
}

// TestSnakeCaserMatchesGORM checks names.SnakeCaser{} against GORM's NamingStrategy, which builds
// the column names AutoMigrate creates. common.GetColumnName relies on the two agreeing. The Go
// names are what protoc-gen-go makes of the proto names beside them.
func TestSnakeCaserMatchesGORM(t *testing.T) {
	gormNames := schema.NamingStrategy{}
	for _, goName := range []string{
		"Line2Name",   // line2_name
		"UserId",      // user_id
		"Oauth2Token", // oauth2Token
		"ApiUrl",      // api_url
		"Http2Server", // http2_server
		"UserIds",     // user_ids
		"Id2Name",     // id2_name
		"AB",          // a_b
		"XYZ",         // x_y_z
		"IndexV2",     // index_v2
		"Ipv6Addr",    // ipv6_addr
		"S3Bucket",    // s3_bucket
		"Md5Sum",      // md5sum
		"Base64Data",  // base64_data
		"CreatedAt",   // created_at
		"UserID",      // userID
		"BlobID",      // blobID
		"HTTPCode",    // HTTPCode
		"Sha256Hash",  // sha256_hash
	} {
		want := gormNames.ColumnName("", goName)
		if got := (names.SnakeCaser{}).ToSnakeCase(goName); got != want {
			t.Errorf("SnakeCaser{}.ToSnakeCase(%q) = %q, GORM gives %q", goName, got, want)
		}
	}
}
