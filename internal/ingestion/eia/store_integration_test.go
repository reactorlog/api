package eia

import (
	"context"
	"database/sql"
	"testing"

	"github.com/reactorlog/api/internal/dbtest"
)

func testDatabase(t *testing.T) *sql.DB {
	t.Helper()
	return dbtest.Open(t, "eia_capacity_test").DB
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
