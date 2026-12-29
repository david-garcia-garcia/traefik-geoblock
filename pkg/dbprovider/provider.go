package dbprovider

import (
	"context"
	"fmt"
	"strings"
)

// Metadata keys a Provider may return. A BIN may leave fields empty
// (IP2Location LITE DB1 is country-only; ISP/domain need DB8; ASN needs ASN LITE).
const (
	MetaCountry       = "country"
	MetaCountryName   = "country_name"
	MetaContinent     = "continent"
	MetaContinentCode = "continent_code"
	MetaRegion        = "region"
	MetaCity          = "city"
	MetaLatitude      = "latitude"
	MetaLongitude     = "longitude"
	MetaIsp           = "isp"
	MetaDomain        = "domain"
	MetaAsn           = "asn"
)

// MetaKeys is the requestHeaderEnrich value list, in docs order.
func MetaKeys() []string {
	return []string{
		MetaCountry, MetaCountryName, MetaContinent, MetaContinentCode,
		MetaRegion, MetaCity, MetaLatitude, MetaLongitude,
		MetaIsp, MetaDomain, MetaAsn,
	}
}

// Record is the geo metadata for one IP. Country is used for allow/block rules.
// Latitude and Longitude are decimal strings; empty when the source has none.
// The JSON names are stored in Redis by the http lookup cache.
type Record struct {
	Country       string `json:"country,omitempty"`
	CountryName   string `json:"country_name,omitempty"`
	Continent     string `json:"continent,omitempty"`
	ContinentCode string `json:"continent_code,omitempty"`
	Region        string `json:"region,omitempty"`
	City          string `json:"city,omitempty"`
	Latitude      string `json:"latitude,omitempty"`
	Longitude     string `json:"longitude,omitempty"`
	Isp           string `json:"isp,omitempty"`
	Domain        string `json:"domain,omitempty"`
	Asn           string `json:"asn,omitempty"`
}

// Field returns the metadata value for key.
func (r Record) Field(key string) string {
	switch strings.ToLower(strings.TrimSpace(key)) {
	case MetaCountry:
		return r.Country
	case MetaCountryName:
		return r.CountryName
	case MetaContinent:
		return r.Continent
	case MetaContinentCode:
		return r.ContinentCode
	case MetaRegion:
		return r.Region
	case MetaCity:
		return r.City
	case MetaLatitude:
		return r.Latitude
	case MetaLongitude:
		return r.Longitude
	case MetaIsp:
		return r.Isp
	case MetaDomain:
		return r.Domain
	case MetaAsn:
		return r.Asn
	default:
		return ""
	}
}

// Set writes value onto the named Record key. Unknown keys are ignored.
func (r *Record) Set(key, value string) {
	switch strings.ToLower(strings.TrimSpace(key)) {
	case MetaCountry:
		r.Country = value
	case MetaCountryName:
		r.CountryName = value
	case MetaContinent:
		r.Continent = value
	case MetaContinentCode:
		r.ContinentCode = value
	case MetaRegion:
		r.Region = value
	case MetaCity:
		r.City = value
	case MetaLatitude:
		r.Latitude = value
	case MetaLongitude:
		r.Longitude = value
	case MetaIsp:
		r.Isp = value
	case MetaDomain:
		r.Domain = value
	case MetaAsn:
		r.Asn = value
	}
}

// Clone copies the text of r, which may point into a larger buffer that a kept Record would
// hold in memory.
func (r Record) Clone() Record {
	return Record{
		Country:       strings.Clone(r.Country),
		CountryName:   strings.Clone(r.CountryName),
		Continent:     strings.Clone(r.Continent),
		ContinentCode: strings.Clone(r.ContinentCode),
		Region:        strings.Clone(r.Region),
		City:          strings.Clone(r.City),
		Latitude:      strings.Clone(r.Latitude),
		Longitude:     strings.Clone(r.Longitude),
		Isp:           strings.Clone(r.Isp),
		Domain:        strings.Clone(r.Domain),
		Asn:           strings.Clone(r.Asn),
	}
}

// FillEmpty copies non-empty src fields into empty fields of r.
func (r Record) FillEmpty(src Record) Record {
	if r.Country == "" {
		r.Country = src.Country
	}
	if r.CountryName == "" {
		r.CountryName = src.CountryName
	}
	if r.Continent == "" {
		r.Continent = src.Continent
	}
	if r.ContinentCode == "" {
		r.ContinentCode = src.ContinentCode
	}
	if r.Region == "" {
		r.Region = src.Region
	}
	if r.City == "" {
		r.City = src.City
	}
	if r.Latitude == "" {
		r.Latitude = src.Latitude
	}
	if r.Longitude == "" {
		r.Longitude = src.Longitude
	}
	if r.Isp == "" {
		r.Isp = src.Isp
	}
	if r.Domain == "" {
		r.Domain = src.Domain
	}
	if r.Asn == "" {
		r.Asn = src.Asn
	}
	return r
}

// KnownMetaKey reports whether key is a supported requestHeaderEnrich value.
func KnownMetaKey(key string) bool {
	switch strings.ToLower(strings.TrimSpace(key)) {
	case MetaCountry, MetaCountryName, MetaContinent, MetaContinentCode,
		MetaRegion, MetaCity, MetaLatitude, MetaLongitude,
		MetaIsp, MetaDomain, MetaAsn:
		return true
	default:
		return false
	}
}

// Provider looks up geo metadata for an IP. ctx ends a lookup that waits on the network. Close does not close shared wrappers.
type Provider interface {
	Lookup(ctx context.Context, ip string) (Record, error)
	Close() error
}

// boundLookup is a Lookup function used as a Provider.
type boundLookup struct {
	lookup func(ctx context.Context, ip string) (Record, error)
}

// Bind returns a Provider that calls lookup. Close is a no-op.
func Bind(lookup func(ctx context.Context, ip string) (Record, error)) Provider {
	return boundLookup{lookup: lookup}
}

// Lookup calls the bound function.
func (b boundLookup) Lookup(ctx context.Context, ip string) (Record, error) {
	if b.lookup == nil {
		return Record{}, fmt.Errorf("no lookup")
	}
	return b.lookup(ctx, ip)
}

// Close does not close a shared format wrapper.
func (b boundLookup) Close() error {
	return nil
}
