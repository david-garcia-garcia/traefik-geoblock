package dbprovider

import (
	"context"
	"errors"
	"testing"
)

type stubProvider struct {
	rec Record
	err error
}

func (s stubProvider) Lookup(_ context.Context, _ string) (Record, error) { return s.rec, s.err }
func (s stubProvider) Close() error                                       { return nil }

func TestCombined_FirstNonEmptyWins(t *testing.T) {
	c := NewCombined([]Named{
		{Key: "b_ipinfo", Provider: stubProvider{rec: Record{Country: "US", Asn: "AS1"}}},
		{Key: "a_maxmind", Provider: stubProvider{rec: Record{Country: "GB", City: "London"}}},
	})
	got, err := c.Lookup(context.Background(), "8.8.8.8")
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
	got, err := c.Lookup(context.Background(), "1.1.1.1")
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
	_, err := c.Lookup(context.Background(), "1.1.1.1")
	if err == nil || err.Error() != "one" {
		t.Fatalf("got %v want first error", err)
	}
}

// countingProvider records how many times it was asked.
type countingProvider struct {
	stubProvider
	calls *int
}

func (c countingProvider) Lookup(ctx context.Context, ip string) (Record, error) {
	*c.calls++
	return c.stubProvider.Lookup(ctx, ip)
}

func TestCombined_HigherPriorityWins(t *testing.T) {
	c := NewCombined([]Named{
		{Key: "a", Provider: stubProvider{rec: Record{Country: "US"}}},
		{Key: "m", Priority: -1, Provider: stubProvider{rec: Record{Country: "FR", City: "Paris"}}},
		{Key: "z", Priority: 10, Provider: stubProvider{rec: Record{Country: "GB"}}},
	})
	got, err := c.Lookup(context.Background(), "8.8.8.8")
	if err != nil {
		t.Fatal(err)
	}
	if got.Country != "GB" || got.City != "Paris" {
		t.Errorf("got %+v want GB from z and Paris from m", got)
	}
}

func TestCombined_SourceIsCalledOnlyForMissingKeys(t *testing.T) {
	tests := []struct {
		name  string
		first Record
		fill  []string
		calls int
	}{
		{"country known", Record{Country: "US"}, []string{MetaCountry}, 0},
		{"country missing", Record{}, []string{MetaCountry}, 1},
		{"no fill keys", Record{Country: "US"}, nil, 1},
		{"city missing", Record{Country: "US"}, []string{MetaCountry, MetaCity}, 1},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			calls := 0
			c := NewCombined([]Named{
				{Key: "first", Provider: stubProvider{rec: tt.first}},
				{Key: "second", Priority: -100, FillKeys: tt.fill,
					Provider: countingProvider{stubProvider{rec: Record{Country: "ES", City: "Madrid"}}, &calls}},
			})
			if _, err := c.Lookup(context.Background(), "8.8.8.8"); err != nil {
				t.Fatal(err)
			}
			if calls != tt.calls {
				t.Errorf("second source calls: got %d want %d", calls, tt.calls)
			}
		})
	}
}

func TestCombined_FailedSourceIsSkipped(t *testing.T) {
	down := errors.New("source down")
	for _, priority := range []int{-1, 1} {
		got, err := NewCombined([]Named{
			{Key: "works", Provider: stubProvider{rec: Record{Country: "US"}}},
			{Key: "fails", Priority: priority, FillKeys: []string{MetaCity}, Provider: stubProvider{err: down}},
		}).Lookup(context.Background(), "8.8.8.8")
		if err != nil || got.Country != "US" {
			t.Errorf("priority %d: got %+v, %v", priority, got, err)
		}
	}
	if _, err := NewCombined([]Named{{Key: "fails", Provider: stubProvider{err: down}}}).Lookup(context.Background(), "8.8.8.8"); !errors.Is(err, down) {
		t.Errorf("only source: got %v want its error", err)
	}
}

func TestCombined_CanceledRequestIsNotAnAnswer(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	_, err := NewCombined([]Named{
		{Key: "a", Provider: stubProvider{err: context.Canceled}},
		{Key: "b", Provider: stubProvider{rec: Record{Asn: "AS1"}}},
	}).Lookup(ctx, "8.8.8.8")
	if !errors.Is(err, context.Canceled) {
		t.Errorf("got %v want context.Canceled", err)
	}
}
