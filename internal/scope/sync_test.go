package scope

import "testing"

// Two entries that differ by the case of a platform or by a space are one
// program: apart, each pass would archive one and create the other.
func TestGroupGathersEntriesByProgram(t *testing.T) {
	got := group([]Entry{
		{Platform: "HackerOne", Slug: " acme ", ProgramName: "Acme", Value: "*.acme.com", Type: "web", IsInScope: true, Bounty: true},
		{Platform: "hackerone", Slug: "acme", ProgramName: "Acme", Value: "admin.acme.com", Type: "web"},
		{Platform: "hackerone", Slug: "acme", ProgramName: "Acme", Value: " com.acme.app ", Type: "mobile", IsInScope: true},
		{Platform: "yeswehack", Slug: "acme", ProgramName: " ", Value: "acme.io", Type: "web", IsInScope: true},
		{Platform: "", Slug: "nowhere", Value: "nowhere.com", Type: "web", IsInScope: true},
		{Platform: "hackerone", Slug: " ", Value: "nobody.com", Type: "web", IsInScope: true},
	})
	if len(got) != 2 {
		t.Fatalf("%d programs, want 2: %v", len(got), got)
	}
	h1 := got[programKey{"hackerone", "acme"}]
	if h1 == nil || len(h1.rules) != 2 || !h1.rules[Rule{Include, Apex, "acme.com"}] || !h1.rules[Rule{Exclude, FQDN, "admin.acme.com"}] {
		t.Fatalf("hackerone/acme = %+v", h1)
	}
	if !h1.bounty {
		t.Error("one scope with a bounty makes a program with bounties")
	}
	if len(h1.untracked) != 1 || h1.untracked[0].value != "com.acme.app" || h1.untracked[0].reason == "" {
		t.Errorf("untracked = %+v", h1.untracked)
	}
	if other := got[programKey{"yeswehack", "acme"}]; other == nil || other.name != "acme" {
		t.Errorf("a program without a name takes its slug: %+v", other)
	}
}
