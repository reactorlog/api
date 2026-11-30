package eia

import (
	"os"
	"strings"
	"testing"

	"github.com/reactorlog/api/internal/ingestion/nrc"
)

func TestPlantsFromZipLive(t *testing.T) {
	body := readEIAZip(t)
	plants, _, err := PlantsFromZip(body)
	if err != nil {
		t.Fatal(err)
	}
	if len(plants) < 50 {
		t.Fatalf("expected dozens of nuclear plants, got %d", len(plants))
	}
	found := false
	for _, p := range plants {
		if p.Code == "6099" && p.Name == "Diablo Canyon" {
			found = true
			if p.MatchKey != "diablo canyon" || p.State != "CA" {
				t.Fatalf("%+v", p)
			}
		}
	}
	if !found {
		t.Fatal("Diablo Canyon missing")
	}
}

func TestLiveZipAssignsColumbiaDespiteUnitID(t *testing.T) {
	body := readEIAZip(t)
	plants, generators, err := PlantsFromZip(body)
	if err != nil {
		t.Fatal(err)
	}
	gens := generators["371"]
	if len(gens) != 1 || gens[0].ID != "2" || gens[0].NameplateMW != 1200 {
		t.Fatalf("plant 371 generators = %+v", gens)
	}
	nrcHTML, err := os.ReadFile("../nrc/testdata/operating-units.html")
	if err != nil {
		t.Fatal(err)
	}
	reactors, err := nrc.Parse(strings.NewReader(string(nrcHTML)))
	if err != nil {
		t.Fatal(err)
	}
	units := make([]reactorUnit, 0, len(reactors))
	seen := map[string]bool{}
	var sites []string
	for _, reactor := range reactors {
		units = append(units, reactorUnit{SiteName: reactor.SiteName, UnitNumber: reactor.UnitNumber})
		if !seen[reactor.SiteName] {
			seen[reactor.SiteName] = true
			sites = append(sites, reactor.SiteName)
		}
	}
	matched, err := Match(sites, plants)
	if err != nil {
		t.Fatal(err)
	}
	if len(matched.UnmatchedSites) != 0 {
		t.Fatalf("unmatched sites: %s", strings.Join(matched.UnmatchedSites, ", "))
	}
	rows, err := assignments(matched.Matched, units, generators)
	if err != nil {
		t.Fatal(err)
	}
	if len(rows) != len(reactors) {
		t.Fatalf("capacity rows=%d reactors=%d", len(rows), len(reactors))
	}
	for _, row := range rows {
		if row.SiteName == "Columbia Generating Station" && row.UnitNumber == "1" && row.CapacityMW == 1200 {
			return
		}
	}
	t.Fatal("Columbia capacity row missing")
}

func readEIAZip(t *testing.T) []byte {
	t.Helper()
	path := os.Getenv("EIA860_ZIP")
	if path == "" {
		t.Skip("set EIA860_ZIP to run against a real archive")
	}
	body, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return body
}
