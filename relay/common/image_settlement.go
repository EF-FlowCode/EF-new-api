package common

type ImageSettlement struct {
	Requested int
	Returned  int
	Billed    int
}

// ReconcileImageCount applies only to a reliable final result. Disconnects
// cannot lower the reservation, and extra output cannot raise it.
func (info *RelayInfo) ReconcileImageCount(returned int, finished bool) {
	if info == nil || !info.PriceData.UsePrice || info.TieredBillingSnapshot != nil || !finished || returned < 0 {
		return
	}
	requested := 1
	if n := info.PriceData.OtherRatios["n"]; n >= 1 {
		requested = int(n)
	}
	billed := min(requested, returned)
	info.ImageSettlement = &ImageSettlement{Requested: requested, Returned: returned, Billed: billed}
	// AddOtherRatio rejects zero for configuration. A confirmed empty result
	// has a legitimate zero factor during settlement only.
	if info.PriceData.OtherRatios == nil {
		info.PriceData.OtherRatios = make(map[string]float64)
	}
	info.PriceData.OtherRatios["n"] = float64(billed)
}
