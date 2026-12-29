package dbprovider

import (
	"errors"
	"testing"
)

type stubProvider struct {
	rec Record
	err error
}

func (s stubProvider) Lookup(string) (Record, error) { return s.rec, s.err }
func (s stubProvider) Close() error                  { return nil }

func TestCombined_FirstNonEmptyWins(t *testing.T) {
	c := NewCombined([]Named{
		{Key: "b_ipinfo", Provider: stubProvider{rec: Record{Country: "US", Asn: "AS1"}}},
		{Key: "a_maxmind", Provider: stubProvider{rec: Record{Country: "GB", City: "London"}}},
	})
	got, err := c.Lookup("8.8.8.8")
	if err != nil {
		t.Fatal(err)
	}
	if got.Country != "GB" {
		t.Errorf("country: got %q want GB (a_maxmind first)", got.Country)
	}
	if got.City != "London" {
		t.Errorf("city: got %q", got.City)
	}
	if got.Asn != "AS1" {
		t.Errorf("asn: got %q want AS1", got.Asn)
	}
}

func TestCombined_SkipErrorThenFill(t *testing.T) {
	c := NewCombined([]Named{
		{Key: "a", Provider: stubProvider{err: errors.New("missing")}},
		{Key: "b", Provider: stubProvider{rec: Record{Country: "US"}}},
	})
	got, err := c.Lookup("1.1.1.1")
	if err != nil {
		t.Fatal(err)
	}
	if got.Country != "US" {
		t.Errorf("country: got %q", got.Country)
	}
}

func TestCombined_AllErrors(t *testing.T) {
	c := NewCombined([]Named{
		{Key: "a", Provider: stubProvider{err: errors.New("one")}},
		{Key: "b", Provider: stubProvider{err: errors.New("two")}},
	})
	_, err := c.Lookup("1.1.1.1")
	if err == nil || err.Error() != "one" {
		t.Fatalf("got %v want first error", err)
	}
}

// countingProvider records how many times it was asked.
type countingProvider struct {
	stubProvider
	calls *int
}

func (c countingProvider) Lookup(ip string) (Record, error) {
	*c.calls++
	return c.stubProvider.Lookup(ip)
}

func TestCombined_HigherPriorityWins(t *testing.T) {
	c := NewCombined([]Named{
		{Key: "a", Provider: stubProvider{rec: Record{Country: "US"}}},
		{Key: "m", Priority: -1, Provider: stubProvider{rec: Record{Country: "FR", City: "Paris"}}},
		{Key: "z", Priority: 10, Provider: stubProvider{rec: Record{Country: "GB"}}},
	})
	got, err := c.Lookup("8.8.8.8")
	if err != nil {
		t.Fatal(err)
	}
	if got.Country != "GB" || got.City != "Paris" {
		t.Errorf("got %+v want GB from z and Paris from m", got)
	}
}

func TestCombined_RemoteIsCalledOnlyForMissingKeys(t *testing.T) {
	tests := []struct {
		name  string
		local Record
		fill  []string
		calls int
	}{
		{"country known", Record{Country: "US"}, []string{MetaCountry}, 0},
		{"country missing", Record{}, []string{MetaCountry}, 1},
		{"city missing", Record{Country: "US"}, []string{MetaCountry, MetaCity}, 1},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			calls := 0
			c := NewCombined([]Named{
				{Key: "local", Provider: stubProvider{rec: tt.local}},
				{Key: "remote", Priority: -100, Remote: true, FillKeys: tt.fill,
					Provider: countingProvider{stubProvider{rec: Record{Country: "ES", City: "Madrid"}}, &calls}},
			})
			if _, err := c.Lookup("8.8.8.8"); err != nil {
				t.Fatal(err)
			}
			if calls != tt.calls {
				t.Errorf("remote calls: got %d want %d", calls, tt.calls)
			}
		})
	}
}

func TestCombined_RemoteFailure(t *testing.T) {
	remoteErr := errors.New("remote down")
	lookup := func(localCountry string, priority int, fill ...string) (Record, error) {
		return NewCombined([]Named{
			{Key: "local", Provider: stubProvider{rec: Record{Country: localCountry}}},
			{Key: "remote", Priority: priority, Remote: true, FillKeys: fill, Provider: stubProvider{err: remoteErr}},
		}).Lookup("8.8.8.8")
	}
	if _, err := lookup("", -100, MetaCountry); !errors.Is(err, remoteErr) {
		t.Errorf("no country: got %v want the remote error", err)
	}
	if got, err := lookup("US", 10, MetaCountry); err != nil || got.Country != "US" {
		t.Errorf("local fallback: got %+v, %v", got, err)
	}
	// This remote was only asked for the city, so an unknown country is not its failure.
	if _, err := lookup("", -100, MetaCity); err != nil {
		t.Errorf("city only: %v", err)
	}
}
