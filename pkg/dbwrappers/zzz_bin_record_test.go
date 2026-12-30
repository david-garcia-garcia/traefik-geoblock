package dbwrappers

import (
	"archive/zip"
	"bytes"
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/david-garcia-garcia/traefik-geoblock/pkg/dbprovider"
	"github.com/david-garcia-garcia/traefik-geoblock/pkg/dbsource"
	"github.com/david-garcia-garcia/traefik-geoblock/pkg/fileutils"
	ip2loc "github.com/ip2location/ip2location-go/v9"
)

func TestBIN_LookupWithoutASN(t *testing.T) {
	Reset()
	t.Cleanup(Reset)

	bin, err := openBINFile(holdCtx(t), BINConfig{Source: dbsource.Config{Path: testBIN}}, testLogger())
	if err != nil {
		t.Fatalf("openBINFile: %v", err)
	}
	rec, err := bin.LookupRecord("8.8.8.8", mustFields(t, PresetIP2Location))
	if err != nil {
		t.Fatalf("Lookup: %v", err)
	}
	if rec.Country != "US" {
		t.Errorf("country: got %q", rec.Country)
	}
	if rec.Asn != "" {
		t.Errorf("expected empty ASN without ASN BIN, got %q", rec.Asn)
	}
}

func TestBIN_LookupDB8(t *testing.T) {
	db8 := filepath.Join("..", "..", "testdata", "IP2LOCATION-DB8.BIN")
	if !fileutils.Exists(db8) {
		t.Skip("paid DB8 BIN not present; place testdata/IP2LOCATION-DB8.BIN")
	}

	Reset()
	t.Cleanup(Reset)

	bin, err := openBINFile(holdCtx(t), BINConfig{Source: dbsource.Config{Path: db8}}, testLogger())
	if err != nil {
		t.Fatalf("openBINFile: %v", err)
	}
	rec, err := bin.LookupRecord("8.8.8.8", mustFields(t, PresetIP2Location))
	if err != nil {
		t.Fatalf("Lookup: %v", err)
	}
	if rec.Country != "US" || rec.Region != "California" || rec.City != "Mountain View" {
		t.Errorf("geo: %+v", rec)
	}
	if rec.Isp != "Google LLC" || rec.Domain != "google.com" {
		t.Errorf("isp/domain: isp=%q domain=%q", rec.Isp, rec.Domain)
	}
	if rec.Asn != "" {
		t.Errorf("DB8 has no ASN, got %q", rec.Asn)
	}
}

func TestBIN_CloseDoesNotBreakSharedWrapper(t *testing.T) {
	Reset()
	t.Cleanup(Reset)

	cfg := BINConfig{Source: dbsource.Config{Path: testBIN}}
	first, err := openBINFile(holdCtx(t), cfg, testLogger())
	if err != nil {
		t.Fatalf("first openBINFile: %v", err)
	}
	second, err := openBINFile(holdCtx(t), cfg, testLogger())
	if err != nil {
		t.Fatalf("second openBINFile: %v", err)
	}
	if err := dbprovider.Bind(func(_ context.Context, ip string) (dbprovider.Record, error) {
		return first.LookupRecord(ip, mustFields(t, PresetIP2Location))
	}).Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}
	rec, err := second.LookupRecord("8.8.8.8", mustFields(t, PresetIP2Location))
	if err != nil || rec.Country != "US" {
		t.Fatalf("shared lookup after Close: rec=%+v err=%v", rec, err)
	}
}

func TestBIN_DownloadThroughComponent(t *testing.T) {
	src, err := os.ReadFile(testBIN)
	if err != nil {
		t.Fatal(err)
	}
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	w, err := zw.Create("IP2LOCATION-LITE-DB1.IPV6.BIN")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := w.Write(src); err != nil {
		t.Fatal(err)
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write(buf.Bytes())
	}))
	t.Cleanup(srv.Close)

	Reset()
	t.Cleanup(Reset)

	dir := storedBINDir(t)
	dl := dbsource.Config{
		Key:          "litezip",
		URL:          srv.URL + "/db.ZIP",
		DatabaseType: dbsource.TypeBIN,
		Archive:      dbsource.ArchiveZIP,
		Dir:          dir,
	}
	path, err := dbsource.Update(dl, testLogger())
	if err != nil {
		t.Fatalf("download: %v", err)
	}
	if !strings.Contains(filepath.Base(path), "_litezip.BIN") {
		t.Errorf("dated name: %s", path)
	}

	bin, err := openBINFile(holdCtx(t), BINConfig{
		Dir: dir,
		Source: dbsource.Config{
			Key:          "litezip",
			DatabaseType: dbsource.TypeBIN,
		},
	}, testLogger())
	if err != nil {
		t.Fatalf("openBINFile: %v", err)
	}
	rec, err := bin.LookupRecord("8.8.8.8", mustFields(t, PresetIP2Location))
	if err != nil || rec.Country != "US" {
		t.Fatalf("downloaded lookup: rec=%+v err=%v", rec, err)
	}
}

func TestBIN_UnknownCountryIsEmptySoCombinedCanFill(t *testing.T) {
	Reset()
	t.Cleanup(Reset)

	bin, err := openBINFile(holdCtx(t), BINConfig{Source: dbsource.Config{Path: testBIN}}, testLogger())
	if err != nil {
		t.Fatalf("openBINFile: %v", err)
	}
	miss, err := bin.LookupRecord("203.0.113.7", mustFields(t, PresetIP2Location))
	if err != nil {
		t.Fatalf("Lookup: %v", err)
	}
	if miss.Country != "" {
		t.Errorf("BIN miss country %q want empty", miss.Country)
	}

	merged := dbprovider.NewCombined([]dbprovider.Named{
		{Key: "a_bin", Provider: dbprovider.Bind(func(_ context.Context, ip string) (dbprovider.Record, error) {
			return bin.LookupRecord(ip, mustFields(t, PresetIP2Location))
		})},
		{Key: "b_later", Provider: dbprovider.Bind(func(context.Context, string) (dbprovider.Record, error) {
			return dbprovider.Record{Country: "GB"}, nil
		})},
	})
	got, err := merged.Lookup(context.Background(), "203.0.113.7")
	if err != nil {
		t.Fatalf("Combined: %v", err)
	}
	if got.Country != "GB" {
		t.Errorf("merged country %q want GB", got.Country)
	}
}

func TestBIN_FieldsAsnOnlyDoesNotWriteCountry(t *testing.T) {
	Reset()
	t.Cleanup(Reset)

	bin, err := openBINFile(holdCtx(t), BINConfig{Source: dbsource.Config{Path: testBIN}}, testLogger())
	if err != nil {
		t.Fatalf("openBINFile: %v", err)
	}
	rec, err := bin.LookupRecord("8.8.8.8", mustFields(t, PresetIP2LocationASN))
	if err != nil {
		t.Fatalf("Lookup: %v", err)
	}
	if rec.Country != "" {
		t.Errorf("fields [asn] must not write country, country=%q", rec.Country)
	}
}

func TestBIN_LookupWithASNFile(t *testing.T) {
	asnPath := os.Getenv("IP2LOCATION_ASN_BIN")
	if asnPath == "" {
		for _, candidate := range []string{
			filepath.Join("..", "..", "IP2LOCATION-LITE-ASN.IPV6.BIN"),
			filepath.Join("..", "..", "testdata", "IP2LOCATION-LITE-ASN.IPV6.BIN"),
			`D:\IP2LOCATION-LITE-ASN.IPV6.BIN`,
			filepath.Join("..", "..", "IP-ASN.BIN"),
		} {
			if fileutils.Exists(candidate) {
				asnPath = candidate
				break
			}
		}
	}
	if asnPath == "" {
		t.Skip("no ASN BIN; set IP2LOCATION_ASN_BIN or place IP2LOCATION-LITE-ASN.IPV6.BIN at repo root")
	}

	Reset()
	t.Cleanup(Reset)

	geo, err := openBINFile(holdCtx(t), BINConfig{Source: dbsource.Config{Path: testBIN}}, testLogger())
	if err != nil {
		t.Fatalf("geo openBINFile: %v", err)
	}
	asn, err := openBINFile(holdCtx(t), BINConfig{Source: dbsource.Config{Path: asnPath}}, testLogger())
	if err != nil {
		t.Fatalf("asn openBINFile: %v", err)
	}
	merged := dbprovider.NewCombined([]dbprovider.Named{
		{Key: "geo", Provider: dbprovider.Bind(func(_ context.Context, ip string) (dbprovider.Record, error) {
			return geo.LookupRecord(ip, mustFields(t, PresetIP2Location))
		})},
		{Key: "asn", Provider: dbprovider.Bind(func(_ context.Context, ip string) (dbprovider.Record, error) {
			return asn.LookupRecord(ip, mustFields(t, PresetIP2LocationASN))
		})},
	})
	rec, err := merged.Lookup(context.Background(), "8.8.8.8")
	if err != nil {
		t.Fatalf("Lookup: %v", err)
	}
	if rec.Country != "US" {
		t.Errorf("country: got %q", rec.Country)
	}
	if rec.Asn == "" {
		t.Error("expected ASN from ASN BIN for 8.8.8.8")
	}
}

func TestBINColumn_Coordinates(t *testing.T) {
	cases := []struct {
		lat, lon         float32
		wantLat, wantLon string
	}{
		{41.85003, -87.65005, "41.85003", "-87.65005"},
		{0, 0, "", ""},
		{0, 32.5, "0", "32.5"},
		{-1.5, 0, "-1.5", "0"},
	}
	for _, tc := range cases {
		rec := ip2loc.IP2Locationrecord{Latitude: tc.lat, Longitude: tc.lon}
		if got := binColumn(rec, binLatitudePath); got != tc.wantLat {
			t.Errorf("lat(%v,%v)=%q want %q", tc.lat, tc.lon, got, tc.wantLat)
		}
		if got := binColumn(rec, binLongitudePath); got != tc.wantLon {
			t.Errorf("lon(%v,%v)=%q want %q", tc.lat, tc.lon, got, tc.wantLon)
		}
	}
}

func TestBIN_LiteDB1CoordinatesEmpty(t *testing.T) {
	Reset()
	t.Cleanup(Reset)

	bin, err := openBINFile(holdCtx(t), BINConfig{Source: dbsource.Config{Path: testBIN}}, testLogger())
	if err != nil {
		t.Fatalf("openBINFile: %v", err)
	}
	// The generic preset maps coordinates; DB1 has no column, so Get_all returns 0,0.
	rec, err := bin.LookupRecord("8.8.8.8", mustFields(t, PresetIP2Location))
	if err != nil {
		t.Fatalf("Lookup: %v", err)
	}
	if rec.Country != "US" {
		t.Errorf("country: %q", rec.Country)
	}
	if rec.Latitude != "" || rec.Longitude != "" {
		t.Errorf("DB1 coordinates must be empty: lat=%q lon=%q", rec.Latitude, rec.Longitude)
	}
}
