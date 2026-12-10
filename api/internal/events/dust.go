package events

import "math/big"

// DustPolicy decides whether a flow is too small to count. The criterion is
// still open (D2); a nil policy disables quarantine.
type DustPolicy interface {
	IsDust(asset Asset, amount *big.Int) bool
}

// ThresholdPolicy quarantines flows whose magnitude is at or below a limit.
// Limits are expressed in the asset's smallest unit and keyed by Asset.Key.
// Unknown assets fall back to Default; a nil Default leaves them classified.
type ThresholdPolicy struct {
	PerAsset map[string]*big.Int
	Default  *big.Int
}

// IsDust implements DustPolicy.
func (p ThresholdPolicy) IsDust(asset Asset, amount *big.Int) bool {
	if amount == nil || amount.Sign() == 0 {
		return false
	}
	limit, ok := p.PerAsset[asset.Key()]
	if !ok {
		limit = p.Default
	}
	if limit == nil {
		return false
	}
	return new(big.Int).Abs(amount).Cmp(limit) <= 0
}
