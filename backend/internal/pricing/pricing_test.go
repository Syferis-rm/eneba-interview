package pricing_test

import (
	"testing"

	"github.com/Syferis-rm/eneba-interview/backend/internal/pricing"
)

func TestDiscountPercent(t *testing.T) {
	ptr := func(n int) *int { return &n }
	tests := []struct {
		name        string
		price, msrp *int
		want        *int
	}{
		{"normal", ptr(3000), ptr(5999), ptr(49)}, // 49.99% rounds down
		{"no msrp", ptr(3000), nil, nil},
		{"sold out", nil, ptr(5999), nil},
		{"above msrp", ptr(2100), ptr(2000), nil},
		{"under 1%", ptr(1995), ptr(2000), nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := pricing.DiscountPercent(tt.price, tt.msrp)
			if (got == nil) != (tt.want == nil) || (got != nil && *got != *tt.want) {
				t.Errorf("got %v, want %v", deref(got), deref(tt.want))
			}
		})
	}
}

func deref(p *int) any {
	if p == nil {
		return nil
	}
	return *p
}
