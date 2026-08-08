package opt

import "testing"

func TestOptimizerPassFactHasStableReportSiteIdentity(t *testing.T) {
	fact := optimizerPassFact(5, PassReport{Name: "licm-pure-invariant"})
	if fact.SiteID != "optimizer-pass:005:licm-pure-invariant" {
		t.Fatalf("optimizer pass site_id = %q", fact.SiteID)
	}
}
