package dbprovider

import "testing"

func TestRecordFieldAndKnownMetaKey(t *testing.T) {
	rec := Record{
		Country: "US", CountryName: "United States", Continent: "North America", ContinentCode: "NA",
		Region: "California", City: "Mountain View", Latitude: "37.4056", Longitude: "-122.0775", Isp: "Google LLC", Domain: "google.com", Asn: "15169",
	}
	cases := []struct {
		key, want string
		known     bool
	}{
		{"country", "US", true},
		{"country_name", "United States", true},
		{"continent", "North America", true},
		{"continent_code", "NA", true},
		{"region", "California", true},
		{"city", "Mountain View", true},
		{"latitude", "37.4056", true},
		{"longitude", "-122.0775", true},
		{"Latitude", "37.4056", true},
		{"lat", "", false},
		{"isp", "Google LLC", true},
		{"domain", "google.com", true},
		{"asn", "15169", true},
		{"ASN", "15169", true},
		{"as", "", false},
	}
	for _, tc := range cases {
		if got := rec.Field(tc.key); got != tc.want {
			t.Errorf("Field(%q)=%q, want %q", tc.key, got, tc.want)
		}
		if got := KnownMetaKey(tc.key); got != tc.known {
			t.Errorf("KnownMetaKey(%q)=%v, want %v", tc.key, got, tc.known)
		}
	}
}

func TestRecordSet(t *testing.T) {
	var rec Record
	rec.Set(MetaCountry, "US")
	rec.Set("ASN", "AS15169")
	rec.Set("unknown", "x")
	if rec.Country != "US" || rec.Asn != "AS15169" {
		t.Errorf("Set: %+v", rec)
	}
}

func TestRecordCoordinates(t *testing.T) {
	const lat, lon = "51.5142", "-0.0931"
	var rec Record
	rec.Set(MetaLatitude, lat)
	rec.Set(MetaLongitude, lon)
	if rec.Latitude != lat || rec.Longitude != lon {
		t.Fatalf("Set: %+v", rec)
	}

	filled := Record{Country: "GB"}.FillEmpty(rec)
	if filled.Latitude != lat || filled.Longitude != lon {
		t.Errorf("FillEmpty copies empty coordinates: %+v", filled)
	}
	kept := Record{Latitude: "1"}.FillEmpty(rec)
	if kept.Latitude != "1" || kept.Longitude != lon {
		t.Errorf("FillEmpty keeps a set coordinate and fills the other key: %+v", kept)
	}

	keys := MetaKeys()
	idx := map[string]int{}
	for i, key := range keys {
		idx[key] = i
	}
	if idx[MetaLatitude] != idx[MetaCity]+1 || idx[MetaLongitude] != idx[MetaLatitude]+1 {
		t.Errorf("MetaKeys order: %v", keys)
	}
}

func TestRecord_CloneHasEveryKey(t *testing.T) {
	var rec Record
	for _, key := range MetaKeys() {
		rec.Set(key, "value of "+key)
	}
	if got := rec.Clone(); got != rec {
		t.Fatalf("Clone()=%+v, want %+v", got, rec)
	}
}
