package dbwrappers

import (
	"fmt"

	"github.com/david-garcia-garcia/traefik-geoblock/pkg/dbprovider"
	"github.com/david-garcia-garcia/traefik-geoblock/pkg/dbsource"
)

// Named BIN fieldsPreconfigured values (IP2Location product ids).
const (
	PresetIP2Location     = "ip2location"
	PresetIP2LocationLite = "ip2location_lite"
	PresetIP2LocationASN  = "ip2location_asn"
)

// registerBINPresets adds IP2Location DB1–DB26, LITE DB1–DB11, and ASN LITE.
// Column sets follow the official IP2Location package comparison (Record keys only).
func registerBINPresets() {
	// Official matrix: https://github.com/ip2location/sample-databases
	// coords follows the vendor latitude_position table (ip2location-go v9):
	// DB5, DB6, DB8, DB9, DB10 and DB11 up carry latitude/longitude.
	db := map[int]ip2locPackageColumns{
		1:  {},
		2:  {isp: true},
		3:  {city: true},
		4:  {city: true, isp: true},
		5:  {city: true, coords: true},
		6:  {city: true, isp: true, coords: true},
		7:  {city: true, isp: true, domain: true},
		8:  {city: true, isp: true, domain: true, coords: true},
		9:  {city: true, coords: true},
		10: {city: true, isp: true, domain: true, coords: true},
		11: {city: true, coords: true},
		12: {city: true, isp: true, domain: true, coords: true},
		13: {city: true, coords: true},
		14: {city: true, isp: true, domain: true, coords: true},
		15: {city: true, coords: true},
		16: {city: true, isp: true, domain: true, coords: true},
		17: {city: true, coords: true},
		18: {city: true, isp: true, domain: true, coords: true},
		19: {city: true, isp: true, domain: true, coords: true},
		20: {city: true, isp: true, domain: true, coords: true},
		21: {city: true, coords: true},
		22: {city: true, isp: true, domain: true, coords: true},
		23: {city: true, isp: true, domain: true, coords: true},
		24: {city: true, isp: true, domain: true, coords: true},
		25: {city: true, isp: true, domain: true, coords: true},
		26: {city: true, isp: true, domain: true, asn: true, coords: true},
	}
	for n, c := range db {
		register(fmt.Sprintf("ip2location_db%d", n), dbsource.TypeBIN, ip2locMap(c))
	}
	for n := 1; n <= 11; n++ {
		register(fmt.Sprintf("ip2location_lite_db%d", n), dbsource.TypeBIN, ip2locMap(db[n]))
	}
	// Generic commercial package: best effort. A package without a column
	// leaves it empty (unavailable strings, 0,0 coordinates).
	register(PresetIP2Location, dbsource.TypeBIN, ip2locMap(ip2locPackageColumns{city: true, isp: true, domain: true, coords: true}))
	register(PresetIP2LocationLite, dbsource.TypeBIN, ip2locMap(ip2locPackageColumns{}))
	register(PresetIP2LocationASN, dbsource.TypeBIN, FieldMap{"asn": {Key: dbprovider.MetaAsn}})
}

// ip2locPackageColumns is which optional Get_all columns one IP2Location package has.
type ip2locPackageColumns struct{ city, isp, domain, asn, coords bool }

// ip2locMap is the IP2Location Record keys for the enabled columns.
func ip2locMap(columns ip2locPackageColumns) FieldMap {
	m := FieldMap{
		"country_short": {Key: dbprovider.MetaCountry},
		"country_long":  {Key: dbprovider.MetaCountryName},
	}
	if columns.city {
		m["region"] = Field{Key: dbprovider.MetaRegion}
		m["city"] = Field{Key: dbprovider.MetaCity}
	}
	if columns.isp {
		m["isp"] = Field{Key: dbprovider.MetaIsp}
	}
	if columns.domain {
		m["domain"] = Field{Key: dbprovider.MetaDomain}
	}
	if columns.asn {
		m["asn"] = Field{Key: dbprovider.MetaAsn}
	}
	if columns.coords {
		m[binLatitudePath] = Field{Key: dbprovider.MetaLatitude}
		m[binLongitudePath] = Field{Key: dbprovider.MetaLongitude}
	}
	return m
}
