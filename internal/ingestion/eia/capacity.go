package eia

import (
	"context"
	"database/sql"
	"fmt"
	"log/slog"
	"sort"
	"strings"

	"github.com/reactorlog/api/internal/ingestion/textarray"
)

type reactorUnit struct {
	SiteName   string
	UnitNumber string
}

type capacityRow struct {
	SiteName   string
	UnitNumber string
	CapacityMW float64
}

func assignments(matched []MatchedPlant, units []reactorUnit, generators map[string][]Generator) ([]capacityRow, error) {
	var rows []capacityRow
	for _, matchedPlant := range matched {
		siteRows, err := rowsForMatch(matchedPlant, unitsForSite(units, matchedPlant.SiteName), generators[matchedPlant.Plant.Code])
		if err != nil {
			return nil, err
		}
		rows = append(rows, siteRows...)
	}
	sortCapacityRows(rows)
	return rows, nil
}

func unitsForSite(units []reactorUnit, site string) []reactorUnit {
	var out []reactorUnit
	for _, unit := range units {
		if unit.SiteName == site {
			out = append(out, unit)
		}
	}
	return out
}

func rowsForMatch(matched MatchedPlant, units []reactorUnit, gens []Generator) ([]capacityRow, error) {
	byID, err := nameplates(matched.Plant.Code, gens)
	if err != nil {
		return nil, err
	}
	ids, err := unitSet(matched.SiteName, units)
	if err != nil {
		return nil, err
	}
	rows, ok := alignCapacity(matched.SiteName, ids, byID)
	if ok {
		return rows, nil
	}
	slog.Warn(
		"eia capacity skipped",
		"site", matched.SiteName,
		"plant", matched.Plant.Code,
		"units", strings.Join(keysOfSet(ids), ", "),
		"generators", strings.Join(keysOfMW(byID), ", "),
	)
	return nil, nil
}

func alignCapacity(site string, units map[string]struct{}, gens map[string]float64) ([]capacityRow, bool) {
	if sameKeys(units, gens) {
		return rowsForIDs(site, gens), true
	}
	if len(units) == 1 && len(gens) == 1 {
		unit, mw := solePair(units, gens)
		return []capacityRow{{
			SiteName:   site,
			UnitNumber: unit,
			CapacityMW: mw,
		}}, true
	}
	return nil, false
}

func rowsForIDs(site string, gens map[string]float64) []capacityRow {
	rows := make([]capacityRow, 0, len(gens))
	for id, mw := range gens {
		rows = append(rows, capacityRow{SiteName: site, UnitNumber: id, CapacityMW: mw})
	}
	return rows
}

func solePair(units map[string]struct{}, gens map[string]float64) (string, float64) {
	var unit string
	var mw float64
	for id := range units {
		unit = id
	}
	for _, value := range gens {
		mw = value
	}
	return unit, mw
}

func nameplates(code string, gens []Generator) (map[string]float64, error) {
	out := make(map[string]float64, len(gens))
	for _, generator := range gens {
		if _, ok := out[generator.ID]; ok {
			return nil, fmt.Errorf("plant %s: duplicate generator id %s", code, generator.ID)
		}
		out[generator.ID] = generator.NameplateMW
	}
	return out, nil
}

func unitSet(site string, units []reactorUnit) (map[string]struct{}, error) {
	out := make(map[string]struct{}, len(units))
	for _, unit := range units {
		if _, ok := out[unit.UnitNumber]; ok {
			return nil, fmt.Errorf("site %s: duplicate unit number %s", site, unit.UnitNumber)
		}
		out[unit.UnitNumber] = struct{}{}
	}
	return out, nil
}

func sameKeys(units map[string]struct{}, gens map[string]float64) bool {
	if len(units) != len(gens) {
		return false
	}
	for id := range units {
		if _, ok := gens[id]; !ok {
			return false
		}
	}
	return true
}

func keysOfSet(units map[string]struct{}) []string {
	ids := make([]string, 0, len(units))
	for id := range units {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	return ids
}

func keysOfMW(gens map[string]float64) []string {
	ids := make([]string, 0, len(gens))
	for id := range gens {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	return ids
}

func sortCapacityRows(rows []capacityRow) {
	sort.Slice(rows, func(i, j int) bool {
		if rows[i].SiteName != rows[j].SiteName {
			return rows[i].SiteName < rows[j].SiteName
		}
		return rows[i].UnitNumber < rows[j].UnitNumber
	})
}

func listReactorUnits(ctx context.Context, tx *sql.Tx, sites []string) ([]reactorUnit, error) {
	rows, err := tx.QueryContext(ctx, reactorsForSitesSQL, textarray.TextArray(sites))
	if err != nil {
		return nil, fmt.Errorf("list reactors for capacity: %w", err)
	}
	defer rows.Close()
	return scanReactorUnits(rows)
}

func scanReactorUnits(rows *sql.Rows) ([]reactorUnit, error) {
	var units []reactorUnit
	for rows.Next() {
		var unit reactorUnit
		if err := rows.Scan(&unit.SiteName, &unit.UnitNumber); err != nil {
			return nil, fmt.Errorf("scan reactor unit: %w", err)
		}
		units = append(units, unit)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return units, nil
}

func writeCapacity(ctx context.Context, tx *sql.Tx, rows []capacityRow) (int, error) {
	if len(rows) == 0 {
		return 0, nil
	}
	res, err := tx.ExecContext(ctx, capacitySQL, capacityArgs(rows)...)
	if err != nil {
		return 0, fmt.Errorf("update reactor capacity: %w", err)
	}
	n, err := res.RowsAffected()
	if err != nil {
		return 0, err
	}
	return int(n), nil
}

func capacityArgs(rows []capacityRow) []any {
	sites := make(textarray.TextArray, len(rows))
	units := make(textarray.TextArray, len(rows))
	mw := make(floatArray, len(rows))
	for i, row := range rows {
		sites[i] = row.SiteName
		units[i] = row.UnitNumber
		mw[i] = row.CapacityMW
	}
	return []any{sites, units, mw}
}
