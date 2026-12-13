package dbwrappers

import (
	"strings"
	"testing"

	"github.com/david-garcia-garcia/traefik-geoblock/pkg/dbprovider"
	"github.com/david-garcia-garcia/traefik-geoblock/pkg/dbsource"
)

// mustFields is the named vendor map or a fatal.
func mustFields(t *testing.T, name string) FieldMap {
	t.Helper()
	_, fields, ok := Preset(name)
	if !ok {
		t.Fatalf("unknown preset %q", name)
	}
	return fields
}

func TestPreset_KnownAndUnknown(t *testing.T) {
	format, fields, ok := Preset(PresetIPinfoLite)
	if !ok || format != dbsource.TypeMMDB || fields["country_code"].Key != dbprovider.MetaCountry {
		t.Fatalf("ipinfo_lite: format=%q fields=%v ok=%v", format, fields, ok)
	}
	fields["country_code"] = Field{Key: "mutated"}
	_, again, _ := Preset(PresetIPinfoLite)
	if again["country_code"].Key != dbprovider.MetaCountry {
		t.Error("Preset must clone")
	}
	if _, _, ok := Preset("not-a-preset"); ok {
		t.Error("unknown preset must fail")
	}
}

func TestPreset_FormatFamilies(t *testing.T) {
	cases := []struct {
		name, format string
	}{
		{PresetIP2LocationLite, dbsource.TypeBIN},
		{PresetIP2LocationASN, dbsource.TypeBIN},
		{"ip2location_db8", dbsource.TypeBIN},
		{"ip2location_lite_db1", dbsource.TypeBIN},
		{PresetIPinfoCore, dbsource.TypeMMDB},
		{PresetMaxMindCountry, dbsource.TypeMMDB},
		{PresetMaxMindASN, dbsource.TypeMMDB},
		{PresetMaxMindISP, dbsource.TypeMMDB},
		{PresetMaxMindDomain, dbsource.TypeMMDB},
		{PresetMaxMindEnterprise, dbsource.TypeMMDB},
		{"geolite2_country", dbsource.TypeMMDB},
		{"geoip2_city", dbsource.TypeMMDB},
		{"geoip2_isp", dbsource.TypeMMDB},
		{"geoip2_enterprise", dbsource.TypeMMDB},
	}
	for _, tc := range cases {
		format, fields, ok := Preset(tc.name)
		if !ok {
			t.Errorf("%s: missing", tc.name)
			continue
		}
		if format != tc.format {
			t.Errorf("%s format: got %q want %q", tc.name, format, tc.format)
		}
		if len(fields) == 0 {
			t.Errorf("%s: empty map", tc.name)
		}
	}
}

func TestPresetNames_IncludesOfficialDB8(t *testing.T) {
	names := strings.Join(PresetNames(), ",")
	for _, want := range []string{"ip2location_db8", "ipinfo_lite", "maxmind_asn", "maxmind_isp", "maxmind_domain", "maxmind_enterprise"} {
		if !strings.Contains(names, want) {
			t.Errorf("PresetNames missing %s: %s", want, names)
		}
	}
}

func TestStringifyMMDB(t *testing.T) {
	if got := stringifyMMDB(dbprovider.MetaAsn, uint32(15169)); got != "AS15169" {
		t.Errorf("asn prefix: %q", got)
	}
	cases := []struct {
		val  any
		want string
	}{
		{float64(51.5142), "51.5142"},
		{float64(-0.0931), "-0.0931"},
		{float64(13), "13"},
		{float64(0.000001), "0.000001"},
	}
	for _, tc := range cases {
		if got := stringifyMMDB(dbprovider.MetaLatitude, tc.val); got != tc.want {
			t.Errorf("stringifyMMDB(%v)=%q, want %q", tc.val, got, tc.want)
		}
	}
}

func TestParseField_StringAndObject(t *testing.T) {
	plain, err := ParseField(dbprovider.MetaCountry)
	if err != nil || plain.Key != dbprovider.MetaCountry || plain.Type != FieldTypeString {
		t.Fatalf("string: %+v err=%v", plain, err)
	}
	typed, err := ParseField(map[string]any{fieldYAMLKey: dbprovider.MetaAsn, fieldYAMLType: FieldTypeUint32})
	if err != nil || typed.Key != dbprovider.MetaAsn || typed.Type != FieldTypeUint32 {
		t.Fatalf("object: %+v err=%v", typed, err)
	}
	coord, err := ParseField(map[string]any{fieldYAMLKey: dbprovider.MetaLatitude, fieldYAMLType: "float64"})
	if err != nil || coord.Key != dbprovider.MetaLatitude || coord.Type != FieldTypeFloat64 {
		t.Fatalf("float64: %+v err=%v", coord, err)
	}
	if _, err := ParseField(map[string]any{fieldYAMLKey: dbprovider.MetaCity, fieldYAMLType: "int32"}); err == nil {
		t.Fatal("unknown type must fail")
	}
}

func TestPreset_MaxMindASN_Uint32(t *testing.T) {
	fields := mustFields(t, PresetMaxMindASN)
	asn := fields["autonomous_system_number"]
	if asn.Key != dbprovider.MetaAsn || asn.Type != FieldTypeUint32 {
		t.Fatalf("autonomous_system_number: %+v", asn)
	}
	if fields["autonomous_system_organization"].Type != "" && fields["autonomous_system_organization"].Type != FieldTypeString {
		t.Fatalf("org should default string: %+v", fields["autonomous_system_organization"])
	}
	ipinfo := mustFields(t, PresetIPinfoLite)
	if ipinfo["asn"].Type != "" && ipinfo["asn"].Type != FieldTypeString {
		t.Fatalf("IPinfo asn is a string column: %+v", ipinfo["asn"])
	}
}

// TestPreset_MaxMindISPDomainEnterprise checks GeoIP2 ISP/Domain/Enterprise maps.
func TestPreset_MaxMindISPDomainEnterprise(t *testing.T) {
	isp := mustFields(t, PresetMaxMindISP)
	if isp["isp"].Key != dbprovider.MetaIsp {
		t.Fatalf("isp: %+v", isp["isp"])
	}
	if isp["autonomous_system_number"].Type != FieldTypeUint32 {
		t.Fatalf("isp asn type: %+v", isp["autonomous_system_number"])
	}
	domain := mustFields(t, PresetMaxMindDomain)
	if domain["domain"].Key != dbprovider.MetaDomain {
		t.Fatalf("domain: %+v", domain["domain"])
	}
	ent := mustFields(t, PresetMaxMindEnterprise)
	for _, path := range []string{"country.iso_code", "city.names.en", "traits.isp", "traits.domain", "traits.autonomous_system_number"} {
		if _, ok := ent[path]; !ok {
			t.Errorf("enterprise missing %s", path)
		}
	}
	if ent["traits.autonomous_system_number"].Type != FieldTypeUint32 {
		t.Fatalf("enterprise asn type: %+v", ent["traits.autonomous_system_number"])
	}
}

// coordPaths returns the Field map paths whose Record key is latitude or longitude.
func coordPaths(fields FieldMap) map[string]Field {
	out := map[string]Field{}
	for path, field := range fields {
		if field.Key == dbprovider.MetaLatitude || field.Key == dbprovider.MetaLongitude {
			out[path] = field
		}
	}
	return out
}

func TestPreset_MMDBCoordinates(t *testing.T) {
	cases := []struct {
		name     string
		lat, lon string
	}{
		{PresetMaxMindCity, "location.latitude", "location.longitude"},
		{"geolite2_city", "location.latitude", "location.longitude"},
		{PresetMaxMindEnterprise, "location.latitude", "location.longitude"},
		{PresetIPinfoCore, "latitude", "longitude"},
		{PresetIPinfoPlus, "latitude", "longitude"},
	}
	for _, tc := range cases {
		got := coordPaths(mustFields(t, tc.name))
		if len(got) != 2 {
			t.Errorf("%s: coordinate paths %v", tc.name, got)
			continue
		}
		if f := got[tc.lat]; f.Key != dbprovider.MetaLatitude || f.Type != FieldTypeFloat64 {
			t.Errorf("%s %s: %+v", tc.name, tc.lat, f)
		}
		if f := got[tc.lon]; f.Key != dbprovider.MetaLongitude || f.Type != FieldTypeFloat64 {
			t.Errorf("%s %s: %+v", tc.name, tc.lon, f)
		}
	}
	for _, name := range []string{PresetMaxMindCountry, PresetMaxMindASN, PresetMaxMindISP, PresetMaxMindDomain, PresetIPinfoLite} {
		if got := coordPaths(mustFields(t, name)); len(got) != 0 {
			t.Errorf("%s must not map coordinates: %v", name, got)
		}
	}
}

func TestPreset_BINCoordinates(t *testing.T) {
	with := []string{
		"ip2location_db5", "ip2location_db6", "ip2location_db8", "ip2location_db9", "ip2location_db10",
		"ip2location_db11", "ip2location_db24", "ip2location_db26",
		"ip2location_lite_db5", "ip2location_lite_db6", "ip2location_lite_db8", "ip2location_lite_db9",
		"ip2location_lite_db10", "ip2location_lite_db11",
		PresetIP2Location,
	}
	for _, name := range with {
		got := coordPaths(mustFields(t, name))
		if got[binLatitudePath].Key != dbprovider.MetaLatitude || got[binLongitudePath].Key != dbprovider.MetaLongitude || len(got) != 2 {
			t.Errorf("%s: coordinate paths %v", name, got)
		}
	}
	without := []string{
		"ip2location_db1", "ip2location_db2", "ip2location_db3", "ip2location_db4", "ip2location_db7",
		"ip2location_lite_db1", "ip2location_lite_db3", PresetIP2LocationLite, PresetIP2LocationASN,
	}
	for _, name := range without {
		if got := coordPaths(mustFields(t, name)); len(got) != 0 {
			t.Errorf("%s must not map coordinates: %v", name, got)
		}
	}
}
