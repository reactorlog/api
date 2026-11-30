package eia

import (
	"context"
	"database/sql"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/stdlib"
	"github.com/reactorlog/api/migrations"
)

func testDatabase(t *testing.T) *sql.DB {
	t.Helper()
	url := os.Getenv("TEST_DATABASE_URL")
	if url == "" {
		t.Skip("TEST_DATABASE_URL is not set")
	}
	ctx := context.Background()
	config, err := pgx.ParseConfig(url)
	if err != nil {
		t.Fatal(err)
	}
	admin := sql.OpenDB(stdlib.GetConnector(*config))
	schema := fmt.Sprintf("eia_capacity_test_%d", time.Now().UnixNano())
	if _, err := admin.ExecContext(ctx, "create schema "+schema); err != nil {
		admin.Close()
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if _, err := admin.ExecContext(context.Background(), "drop schema "+schema+" cascade"); err != nil {
			t.Error(err)
		}
		admin.Close()
	})
	config.RuntimeParams["search_path"] = schema
	db := sql.OpenDB(stdlib.GetConnector(*config))
	t.Cleanup(func() { db.Close() })
	if _, err := migrations.Run(ctx, db, migrations.All); err != nil {
		t.Fatal(err)
	}
	return db
}

func insertDiablo(t *testing.T, db *sql.DB, unit string) {
	t.Helper()
	insertReactor(t, db, "Diablo Canyon", "Diablo Canyon 1", unit, "05000323")
}

func insertReactor(t *testing.T, db *sql.DB, site, name, unit, docket string) {
	t.Helper()
	insertReactorOnSite(t, db, insertSite(t, db, site), name, unit, docket)
}

func insertSite(t *testing.T, db *sql.DB, site string) string {
	t.Helper()
	var siteID string
	if err := db.QueryRowContext(context.Background(), `insert into sites (name) values ($1) returning id::text`, site).Scan(&siteID); err != nil {
		t.Fatal(err)
	}
	return siteID
}

func insertReactorOnSite(t *testing.T, db *sql.DB, siteID, name, unit, docket string) {
	t.Helper()
	_, err := db.ExecContext(context.Background(), `
		insert into reactors (site_id, name, unit_number, docket_number, reactor_type)
		values ($1::uuid, $2, $3, $4, 'PWR')
	`, siteID, name, unit, docket)
	if err != nil {
		t.Fatal(err)
	}
}

func assertCapacity(t *testing.T, db *sql.DB, docket string, mw float64, code string) {
	t.Helper()
	var gotMW float64
	var gotCode string
	err := db.QueryRowContext(context.Background(), `
		select reactor.capacity_mw, site.eia_plant_code
		from reactors as reactor
		join sites as site on site.id = reactor.site_id
		where reactor.docket_number = $1
	`, docket).Scan(&gotMW, &gotCode)
	if err != nil {
		t.Fatal(err)
	}
	if gotMW != mw || gotCode != code {
		t.Fatalf("docket %s capacity=%v code=%s", docket, gotMW, gotCode)
	}
}

func TestCapacityPersistsAndSkipsWhenUnchanged(t *testing.T) {
	db := testDatabase(t)
	ctx := context.Background()
	insertDiablo(t, db, "1")
	plant := samplePlant("6099", "Diablo Canyon", "Diablo Canyon")
	generators := diabloGenerators(1138.5)

	first, err := store(ctx, db, []Plant{plant}, generators)
	if err != nil || first.Updated != 1 || first.ReactorsUpdated != 1 {
		t.Fatalf("%+v %v", first, err)
	}
	var mw float64
	var updated string
	if err := db.QueryRowContext(ctx, `select capacity_mw, updated_at::text from reactors`).Scan(&mw, &updated); err != nil {
		t.Fatal(err)
	}
	if mw != 1138.5 {
		t.Fatalf("capacity=%v", mw)
	}

	second, err := store(ctx, db, []Plant{plant}, generators)
	if err != nil || second.Updated != 0 || second.ReactorsUpdated != 0 {
		t.Fatalf("%+v %v", second, err)
	}
	var mw2 float64
	var updated2 string
	if err := db.QueryRowContext(ctx, `select capacity_mw, updated_at::text from reactors`).Scan(&mw2, &updated2); err != nil {
		t.Fatal(err)
	}
	if mw2 != 1138.5 || updated2 != updated {
		t.Fatalf("capacity=%v updated_at=%s want %s", mw2, updated2, updated)
	}
}

func TestSolePairCapacityPersistsWithOtherPlant(t *testing.T) {
	db := testDatabase(t)
	ctx := context.Background()
	insertDiablo(t, db, "1")
	insertReactor(t, db, "Columbia Generating Station", "Columbia Generating Station", "1", "05000397")
	plants := []Plant{
		samplePlant("6099", "Diablo Canyon", "Diablo Canyon"),
		samplePlant("371", "Columbia Generating Station", "Columbia Generating Station"),
	}
	generators := diabloGenerators(1138.5)
	generators["371"] = []Generator{{PlantCode: "371", ID: "2", NameplateMW: 1200}}

	result, err := store(ctx, db, plants, generators)
	if err != nil || result.Updated != 2 || result.ReactorsUpdated != 2 {
		t.Fatalf("%+v %v", result, err)
	}
	assertCapacity(t, db, "05000323", 1138.5, "6099")
	assertCapacity(t, db, "05000397", 1200, "371")
}

func TestMultiUnitMismatchDoesNotRollBack(t *testing.T) {
	db := testDatabase(t)
	ctx := context.Background()
	insertDiablo(t, db, "1")
	siteID := insertSite(t, db, "Vogtle")
	insertReactorOnSite(t, db, siteID, "Vogtle 1", "1", "05000424")
	insertReactorOnSite(t, db, siteID, "Vogtle 2", "2", "05000425")
	plants := []Plant{
		samplePlant("6099", "Diablo Canyon", "Diablo Canyon"),
		samplePlant("649", "Vogtle", "Vogtle"),
	}
	generators := diabloGenerators(1138.5)
	generators["649"] = []Generator{
		{PlantCode: "649", ID: "1", NameplateMW: 1101},
		{PlantCode: "649", ID: "3", NameplateMW: 1103},
	}

	result, err := store(ctx, db, plants, generators)
	if err != nil || result.Updated != 2 || result.ReactorsUpdated != 1 {
		t.Fatalf("%+v %v", result, err)
	}
	assertCapacity(t, db, "05000323", 1138.5, "6099")
	var code string
	if err := db.QueryRowContext(ctx, `select eia_plant_code from sites where name = 'Vogtle'`).Scan(&code); err != nil {
		t.Fatal(err)
	}
	if code != "649" {
		t.Fatalf("vogtle code=%s", code)
	}
	var filled int
	if err := db.QueryRowContext(ctx, `
		select count(*) from reactors
		where docket_number in ('05000424', '05000425') and capacity_mw is not null
	`).Scan(&filled); err != nil {
		t.Fatal(err)
	}
	if filled != 0 {
		t.Fatalf("vogtle capacity rows=%d", filled)
	}
}

func TestStateDoesNotFlipAcrossNRCAndEIA(t *testing.T) {
	db := testDatabase(t)
	ctx := context.Background()
	importNRC(t, ctx, db, "AR", "Here")
	plant := disagreeingPlant("")
	runEIA(t, ctx, db, plant, 1)
	assertSite(t, ctx, db, "AR", "Avila Beach", "Here")
	plant.State = "TX"
	runEIA(t, ctx, db, plant, 0)
	assertSite(t, ctx, db, "AR", "Avila Beach", "Here")
	importNRC(t, ctx, db, "LA", "Here")
	assertSite(t, ctx, db, "LA", "Avila Beach", "Here")
	plant.State = ""
	runEIA(t, ctx, db, plant, 0)
	assertSite(t, ctx, db, "LA", "Avila Beach", "Here")
}

func importNRC(t *testing.T, ctx context.Context, db *sql.DB, state, location string) {
	t.Helper()
	script, err := os.ReadFile(nrcImportPath(t))
	if err != nil {
		t.Fatal(err)
	}
	_, err = db.ExecContext(ctx, string(script), nrcArgs(state, location)...)
	if err != nil {
		t.Fatal(err)
	}
}

func nrcImportPath(t *testing.T) string {
	t.Helper()
	_, file, _, ok := runtime.Caller(0)
	if !ok {
		t.Fatal("nrc import path")
	}
	return filepath.Join(filepath.Dir(file), "..", "nrc", "sql", "import.sql")
}

func nrcArgs(state, location string) []any {
	return []any{
		textArray{"Diablo Canyon 1"},
		textArray{"1"},
		textArray{"05000323"},
		textArray{"PWR"},
		textArray{"Diablo Canyon"},
		textArray{location},
		textArray{state},
	}
}

func disagreeingPlant(state string) Plant {
	plant := samplePlant("6099", "Diablo Canyon", "Diablo Canyon")
	plant.State = state
	plant.City = "Avila Beach"
	return plant
}

func runEIA(t *testing.T, ctx context.Context, db *sql.DB, plant Plant, updated int) {
	t.Helper()
	result, err := store(ctx, db, []Plant{plant}, diabloGenerators(1138.5))
	if err != nil || result.Updated != updated {
		t.Fatalf("%+v %v", result, err)
	}
}

func assertSite(t *testing.T, ctx context.Context, db *sql.DB, state, city, location string) {
	t.Helper()
	gotState, gotCity, gotLocation := readSite(t, ctx, db)
	if gotState != state || gotCity != city || gotLocation != location {
		t.Fatalf("state=%q city=%q location=%q", gotState, gotCity, gotLocation)
	}
}

func readSite(t *testing.T, ctx context.Context, db *sql.DB) (string, string, string) {
	t.Helper()
	var state, city, location string
	err := db.QueryRowContext(ctx, `select state, city, location from sites`).Scan(&state, &city, &location)
	if err != nil {
		t.Fatal(err)
	}
	return state, city, location
}
