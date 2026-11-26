// Package pricing holds money rules shared by several domains, so the
// store grid and the product page can never show different numbers.
package pricing

// DiscountPercent is the percent saved at price vs MSRP, both in cents.
// It rounds down, so we never advertise a bigger saving than the real one.
// Nil when there's no price, no MSRP, or no saving of at least 1%.
func DiscountPercent(price, msrp *int) *int {
	if price == nil || msrp == nil || *msrp <= 0 || *price >= *msrp {
		return nil
	}
	pct := (*msrp - *price) * 100 / *msrp
	if pct == 0 {
		return nil
	}
	return &pct
}
