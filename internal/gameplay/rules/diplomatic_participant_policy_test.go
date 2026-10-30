package rules

import "testing"

func participantDiplomaticProgram(t *testing.T) *OriginalAIProgram {
	t.Helper()
	files := map[string][]byte{}
	for _, name := range OriginalAIFilenames() {
		files[name] = []byte("ROOT {}")
	}
	files["personalities.txt"] = []byte("P0 {} P1 { Trustworthiness:Lawful ThreatFollowThrough 0.5 } P2 { Trustworthiness:Chaotic ThreatFollowThrough 0 } P3 { Trustworthiness:Neutral }")
	catalog, err := CompileOriginalAI(OriginalAIInput{Files: files})
	if err != nil {
		t.Fatal(err)
	}
	p, err := NewOriginalAIProgram(catalog)
	if err != nil {
		t.Fatal(err)
	}
	return p
}
func TestDiplomaticParticipantPolicyUsesActualPinnedOwnSourceNotSuppliedChance(t *testing.T) {
	p := participantDiplomaticProgram(t)
	law, err := p.CompileDiplomaticParticipantPolicy("P1")
	if err != nil {
		t.Fatal(err)
	}
	if !law.Lawful || law.ThreatFollowThrough != 0.5 || law.CatalogHash != p.ContentHash() || law.PersonalityID != "P1" {
		t.Fatal("native fixed owned policy binding", law)
	}
	chaos, err := p.CompileDiplomaticParticipantPolicy("P2")
	if err != nil || chaos.Lawful || chaos.ThreatFollowThrough != 0 {
		t.Fatal("explicit known source zero lost", chaos, err)
	}
	// ThreatFollowThrough is a REQUIRED generated Float; actual source constructor
	// initializes absent required numerics to0, unlike an absent old-world policy.
	zero, err := p.CompileDiplomaticParticipantPolicy("P3")
	if err != nil || zero.Lawful || zero.ThreatFollowThrough != 0 {
		t.Fatal("generated required constructor zero", zero, err)
	}
	if _, err := p.CompileDiplomaticParticipantPolicy("not-admitted"); err == nil {
		t.Fatal("missing actual own policy fabricated")
	}
	var missing *OriginalAIProgram
	if _, err := missing.CompileDiplomaticParticipantPolicy("P1"); err == nil {
		t.Fatal("nil actual catalog fabricated")
	}
}
