// Copyright (c) 2026 The OBTC developers
// Use of this source code is governed by an ISC license.

package agentwalletrpc

import "fmt"

// Validate checks the optional query bounds. These only restrict the result set.
func (f *RenewalFilter) Validate() error {
	if f == nil {
		return nil
	}
	if f.NearExpiryBlocks < 0 {
		return fmt.Errorf("near-expiry-blocks must be >= 0")
	}
	if f.UseWindow && (f.WindowEnd < 0 || f.WindowStart < f.WindowEnd) {
		return fmt.Errorf("window-start must be >= window-end >= 0")
	}
	return nil
}

// Matches is shared by the server before truncation and the CLI for older
// servers. Ordinary expiry queries (no filter) retain all statuses.
func (f *RenewalFilter) Matches(status string, remaining int32) bool {
	if f == nil {
		return true
	}
	if status == "expired" {
		if !f.IncludeExpired {
			return false
		}
	} else if !f.IncludeNearExpiry && remaining <= f.NearExpiryBlocks {
		return false
	}
	if f.UseWindow {
		return remaining >= f.WindowEnd && remaining <= f.WindowStart
	}
	return status == "expiring" || status == "expired"
}
