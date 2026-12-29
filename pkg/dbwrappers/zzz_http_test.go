package dbwrappers

import (
	"bytes"
	"context"
	"log/slog"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/david-garcia-garcia/traefik-geoblock/pkg/dbprovider"
)

// newTestHTTPSource serves handler and returns a source for its /{ip} URL.
func newTestHTTPSource(t *testing.T, handler http.HandlerFunc) *HTTPSource {
	t.Helper()
	srv := httptest.NewServer(handler)
	t.Cleanup(srv.Close)
	return NewHTTPSource(HTTPConfig{Key: "remote", URL: srv.URL + "/{ip}?token=secret", Timeout: 2 * time.Second}, nil)
}

// respondWith answers every request with status and body.
func respondWith(status int, body string) http.HandlerFunc {
	return func(rw http.ResponseWriter, _ *http.Request) {
		rw.WriteHeader(status)
		_, _ = rw.Write([]byte(body))
	}
}

func TestHTTPSource_MapsResponse(t *testing.T) {
	bodyCountry := FieldMap{"$body": {Key: dbprovider.MetaCountry}}
	jsonFields := FieldMap{
		"location.country.code": {Key: dbprovider.MetaCountry},
		"location.lat":          {Key: dbprovider.MetaLatitude},
		"subdivisions.0.name":   {Key: dbprovider.MetaRegion},
		"asn":                   {Key: dbprovider.MetaAsn},
		"city":                  {Key: dbprovider.MetaCity},
	}
	tests := []struct {
		name   string
		fields FieldMap
		body   string
		want   dbprovider.Record
	}{
		{"json", jsonFields,
			`{"location":{"country":{"code":"es"},"lat":40.4168},"subdivisions":[{"name":"Madrid"}],"asn":15169,"city":"Madrid"}`,
			dbprovider.Record{Country: "ES", Latitude: "40.4168", Region: "Madrid", Asn: "AS15169", City: "Madrid"}},
		{"json missing, null and non-scalar are empty", jsonFields,
			`{"location":{"country":null},"subdivisions":[],"city":{"name":"Madrid"}}`, dbprovider.Record{}},
		{"value unsafe as a header is empty", jsonFields,
			`{"location":{"country":{"code":"ES"}},"city":"a\r\nX-Evil: 1"}`, dbprovider.Record{Country: "ES"}},
		{"oversized value is empty", jsonFields,
			`{"location":{"country":{"code":"ES"}},"city":"` + strings.Repeat("a", 257) + `"}`, dbprovider.Record{Country: "ES"}},
		{"text", bodyCountry, "ES\n", dbprovider.Record{Country: "ES"}},
		{"text dash is unknown", bodyCountry, "-", dbprovider.Record{}},
		{"text empty is unknown", bodyCountry, "", dbprovider.Record{}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := newTestHTTPSource(t, respondWith(http.StatusOK, tt.body)).LookupRecord(context.Background(), "8.8.8.8", tt.fields)
			if err != nil {
				t.Fatal(err)
			}
			if got != tt.want {
				t.Errorf("got %+v want %+v", got, tt.want)
			}
		})
	}
}

func TestHTTPSource_FailedResponses(t *testing.T) {
	jsonCountry := FieldMap{"country": {Key: dbprovider.MetaCountry}}
	bodyCountry := FieldMap{"$body": {Key: dbprovider.MetaCountry}}
	tests := []struct {
		name   string
		fields FieldMap
		status int
		body   string
	}{
		{"rate limited", jsonCountry, http.StatusTooManyRequests, `{"country":"ES"}`},
		{"not json", jsonCountry, http.StatusOK, "ES"},
		{"country name", jsonCountry, http.StatusOK, `{"country":"Spain"}`},
		{"html page as text", bodyCountry, http.StatusOK, "<html>\n" + strings.Repeat("x", 500) + "</html>"},
		{"body over the cap", jsonCountry, http.StatusOK, `{"country":"ES","pad":"` + strings.Repeat("x", httpMaxBodyBytes) + `"}`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := newTestHTTPSource(t, respondWith(tt.status, tt.body)).LookupRecord(context.Background(), "8.8.8.8", tt.fields)
			if err == nil {
				t.Fatalf("expected an error, got %+v", got)
			}
		})
	}
}

func TestHTTPSource_SendsNormalizedIPAndHeaders(t *testing.T) {
	var path, auth string
	srv := httptest.NewServer(http.HandlerFunc(func(rw http.ResponseWriter, req *http.Request) {
		path, auth = req.URL.Path, req.Header.Get("Authorization")
		_, _ = rw.Write([]byte("US"))
	}))
	defer srv.Close()
	source := NewHTTPSource(HTTPConfig{
		URL: srv.URL + "/{ip}", Headers: map[string]string{"Authorization": "Bearer k"}, Timeout: time.Second,
	}, nil)
	if _, err := source.LookupRecord(context.Background(), "2001:4860:4860:0:0:0:0:8888", FieldMap{"$body": {Key: dbprovider.MetaCountry}}); err != nil {
		t.Fatal(err)
	}
	if path != "/2001:4860:4860::8888" || auth != "Bearer k" {
		t.Errorf("path %q authorization %q", path, auth)
	}
}

func TestHTTPSource_InternalAddressesAreNotSent(t *testing.T) {
	source := newTestHTTPSource(t, func(http.ResponseWriter, *http.Request) {
		t.Error("the service was called")
	})
	for _, ip := range []string{"10.0.0.1", "127.0.0.1", "169.254.1.1", "fe80::1", "fc00::1", "0.0.0.0", "224.0.0.1", "100.64.1.1"} {
		got, err := source.LookupRecord(context.Background(), ip, FieldMap{"$body": {Key: dbprovider.MetaCountry}})
		if err != nil || got != (dbprovider.Record{}) {
			t.Errorf("%s: got %+v, %v", ip, got, err)
		}
	}
}

func TestHTTPSource_SendsHostHeader(t *testing.T) {
	var host string
	srv := httptest.NewServer(http.HandlerFunc(func(_ http.ResponseWriter, req *http.Request) { host = req.Host }))
	defer srv.Close()
	source := NewHTTPSource(HTTPConfig{
		URL: srv.URL + "/{ip}", Headers: map[string]string{"host": "geo.example"}, Timeout: time.Second,
	}, nil)
	if _, err := source.LookupRecord(context.Background(), "8.8.8.8", FieldMap{"$body": {Key: dbprovider.MetaCountry}}); err != nil {
		t.Fatal(err)
	}
	if host != "geo.example" {
		t.Errorf("host: got %q", host)
	}
}

func TestHTTPSource_FailedLookupsReuseTheConnection(t *testing.T) {
	var opened int32
	srv := httptest.NewUnstartedServer(respondWith(http.StatusNotFound, "no"))
	srv.Config.ConnState = func(_ net.Conn, state http.ConnState) {
		if state == http.StateNew {
			atomic.AddInt32(&opened, 1)
		}
	}
	srv.Start()
	defer srv.Close()
	source := NewHTTPSource(HTTPConfig{URL: srv.URL + "/{ip}", Timeout: time.Second}, nil)
	for i := 0; i < 5; i++ {
		if _, err := source.LookupRecord(context.Background(), "8.8.8.8", FieldMap{"$body": {Key: dbprovider.MetaCountry}}); err == nil {
			t.Fatal("expected an error")
		}
	}
	if got := atomic.LoadInt32(&opened); got != 1 {
		t.Errorf("connections opened: got %d want 1", got)
	}
}

func TestHTTPSource_DoesNotFollowRedirects(t *testing.T) {
	target := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {
		t.Error("the redirect target was called")
	}))
	defer target.Close()
	source := newTestHTTPSource(t, func(rw http.ResponseWriter, req *http.Request) {
		http.Redirect(rw, req, target.URL, http.StatusFound)
	})
	if _, err := source.LookupRecord(context.Background(), "8.8.8.8", FieldMap{"$body": {Key: dbprovider.MetaCountry}}); err == nil {
		t.Fatal("expected an error")
	}
}

func TestHTTPSource_InvalidRedirectOmitsLocation(t *testing.T) {
	source := newTestHTTPSource(t, func(rw http.ResponseWriter, _ *http.Request) {
		rw.Header().Set("Location", "http://%zz/?token=secret")
		rw.WriteHeader(http.StatusFound)
	})
	_, err := source.LookupRecord(context.Background(), "8.8.8.8", FieldMap{"$body": {Key: dbprovider.MetaCountry}})
	if err == nil || strings.Contains(err.Error(), "secret") {
		t.Errorf("got %v", err)
	}
}

func TestHTTPSource_TimeoutErrorAndLogOmitURL(t *testing.T) {
	release := make(chan struct{})
	srv := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { <-release }))
	defer srv.Close()
	defer close(release)
	var logs bytes.Buffer
	source := NewHTTPSource(HTTPConfig{Key: "remote", URL: srv.URL + "/{ip}?token=secret", Timeout: 50 * time.Millisecond},
		slog.New(slog.NewTextHandler(&logs, nil)))
	start := time.Now()
	_, err := source.LookupRecord(context.Background(), "8.8.8.8", FieldMap{"$body": {Key: dbprovider.MetaCountry}})
	if err == nil {
		t.Fatal("expected a timeout")
	}
	if elapsed := time.Since(start); elapsed > 5*time.Second {
		t.Errorf("lookup took %s", elapsed)
	}
	if strings.Contains(err.Error(), "secret") || strings.Contains(logs.String(), "secret") {
		t.Errorf("token leaked: err %v, log %s", err, logs.String())
	}
	if !strings.Contains(logs.String(), "level=WARN") || !strings.Contains(logs.String(), "key=remote") {
		t.Errorf("missing warning with the row key: %s", logs.String())
	}
}

func TestValidateHTTP(t *testing.T) {
	country := FieldMap{"country": {Key: dbprovider.MetaCountry}}
	tests := []struct {
		name   string
		url    string
		fields FieldMap
		ok     bool
	}{
		{"path", "https://geo.example/{ip}.json", country, true},
		{"query", "http://geo.example/?ip={ip}", country, true},
		{"empty", "", country, false},
		{"no placeholder", "https://geo.example/", country, false},
		{"encoded placeholder", "https://geo.example/%7Bip%7D", country, false},
		{"placeholder in fragment", "https://geo.example/lookup#{ip}", country, false},
		{"placeholder in host", "https://{ip}/country", country, false},
		{"placeholder in host and path", "https://{ip}.geo.example/{ip}", country, false},
		{"other scheme", "file:///{ip}", country, false},
		{"body with other paths", "https://geo.example/{ip}",
			FieldMap{"$body": {Key: dbprovider.MetaCountry}, "city": {Key: dbprovider.MetaCity}}, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if err := ValidateHTTP(HTTPConfig{URL: tt.url}, tt.fields); (err == nil) != tt.ok {
				t.Errorf("err = %v, want ok %v", err, tt.ok)
			}
		})
	}
}

// Response shapes of the providers in docs/http-lookups.md, with the fields it tells operators to use.
func TestHTTPSource_ReadmeProviders(t *testing.T) {
	country := func(path string) FieldMap { return FieldMap{path: {Key: dbprovider.MetaCountry}} }
	place := func(countryPath, regionPath, cityPath string) FieldMap {
		return FieldMap{
			countryPath: {Key: dbprovider.MetaCountry},
			regionPath:  {Key: dbprovider.MetaRegion},
			cityPath:    {Key: dbprovider.MetaCity},
		}
	}
	for _, tt := range []struct {
		provider string
		body     string
		fields   FieldMap
	}{
		{"GeoJS", `{"country":"US","country_3":"USA","ip":"8.8.8.8","name":"United States"}`, country("country")},
		{"GeoJS text", "US\n", country("$body")},
		{"country.is", `{"ip":"8.8.8.8","country":"US"}`, country("country")},
		{"ipwho.is", `{"success":true,"country":"United States","country_code":"US","region":"R","city":"C"}`, place("country_code", "region", "city")},
		{"ip-api.com", `{"status":"success","country":"United States","countryCode":"US","region":"VA","regionName":"R","city":"C"}`, place("countryCode", "regionName", "city")},
		{"ipapi.co", `{"country_code":"US","region":"R","city":"C"}`, place("country_code", "region", "city")},
		{"DB-IP", `{"ipAddress":"8.8.8.8","countryCode":"US","stateProvCode":"CA","stateProv":"R","city":"C"}`, place("countryCode", "stateProv", "city")},
		{"IP2Location.io", `{"country_code":"US","country_name":"United States of America","region_name":"R","city_name":"C"}`, place("country_code", "region_name", "city_name")},
		{"IPinfo Lite", `{"ip":"8.8.8.8","asn":"AS15169","country_code":"US","country":"United States"}`, country("country_code")},
		{"MaxMind", `{"registered_country":{"iso_code":"CA"},"country":{"iso_code":"US","names":{"en":"United States"}}}`, country("country.iso_code")},
		{"ipgeolocation.io", `{"ip":"8.8.8.8","location":{"country_code2":"US","country_code3":"USA"},"asn":{"country":"CA"}}`, country("location.country_code2")},
	} {
		t.Run(tt.provider, func(t *testing.T) {
			got, err := newTestHTTPSource(t, respondWith(http.StatusOK, tt.body)).LookupRecord(context.Background(), "8.8.8.8", tt.fields)
			if err != nil {
				t.Fatal(err)
			}
			want := dbprovider.Record{Country: "US"}
			if len(tt.fields) > 1 {
				want.Region, want.City = "R", "C"
			}
			if got != want {
				t.Errorf("got %+v want %+v", got, want)
			}
		})
	}
}

// A malformed response is quoted in the net/http error, and it may repeat the url and its token.
func TestHTTPSource_MalformedResponseOmitsItsContent(t *testing.T) {
	for _, response := range []string{
		"HTTP/1.1 token=secret\r\n\r\n",
		"token=secret\r\n\r\n",
		"HTTP/1.1 200 OK\r\ntoken=secret\r\n\r\n",
		"HTTP/1.1 200 OK\r\nContent-Length: token=secret\r\n\r\n",
		"HTTP/1.1 200 OK\r\nTransfer-Encoding: token=secret\r\n\r\n",
	} {
		source := newTestHTTPSource(t, func(rw http.ResponseWriter, _ *http.Request) {
			conn, _, err := rw.(http.Hijacker).Hijack()
			if err != nil {
				t.Error(err)
				return
			}
			_, _ = conn.Write([]byte(response))
			_ = conn.Close()
		})
		_, err := source.LookupRecord(context.Background(), "8.8.8.8", FieldMap{"$body": {Key: dbprovider.MetaCountry}})
		if err == nil || strings.Contains(err.Error(), "secret") {
			t.Errorf("%q: got %v", response, err)
		}
	}
}

func TestValidateHTTP_Headers(t *testing.T) {
	for _, tt := range []struct {
		name, value string
		valid       bool
	}{
		{"X-Api-Key", "abc", true},
		{"Bad Name", "abc", false},
		{"", "abc", false},
		{"Authorization", "Bearer secret\n", false},
	} {
		err := ValidateHTTP(HTTPConfig{URL: "https://geo.example/{ip}", Headers: map[string]string{tt.name: tt.value}},
			FieldMap{"country": {Key: dbprovider.MetaCountry}})
		if (err == nil) != tt.valid || (err != nil && strings.Contains(err.Error(), "secret")) {
			t.Errorf("%q=%q: got %v", tt.name, tt.value, err)
		}
	}
}

func TestIsCarrierNAT(t *testing.T) {
	for ip, want := range map[string]bool{"100.63.255.255": false, "100.64.0.0": true, "100.127.255.255": true, "100.128.0.0": false} {
		if got := isCarrierNAT(net.ParseIP(ip)); got != want {
			t.Errorf("%s: got %v want %v", ip, got, want)
		}
	}
}
