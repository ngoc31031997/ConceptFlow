package domain

import (
	"errors"
	"reflect"
	"strings"
	"testing"
)

// approvedWithStates gives the black hole two states so a repeated reference
// can name either the same state or a different one.
func approvedWithStates() map[string]StoryboardAsset {
	approved := sbApproved(astAstronaut, astBlackHole)
	hole := approved[astBlackHole]
	hole.States = []AssetState{{StateID: "calm", Description: "yên"}, {StateID: "flaring", Description: "loé sáng"}}
	approved[astBlackHole] = hole
	return approved
}

func findingFixWithRefs(refs string) []byte {
	return []byte(strings.Replace(findingFixBody(findingFixComp), `["AST-ASTRONAUT-001","AST-BLACKHOLE-001"]`, refs, 1))
}

func TestFindingFixReplyDropsExactRepeatedAssetRef(t *testing.T) {
	got, err := ParseFindingFixReply(findingFixWithRefs(
		`["AST-ASTRONAUT-001",{"asset_id":"AST-BLACKHOLE-001","state":"calm"},{"asset_id":"AST-BLACKHOLE-001","state":"calm"}]`), approvedWithStates())
	if err != nil {
		t.Fatalf("an asset written twice with the same state must be read, got %v", err)
	}
	want := []AssetRef{{AssetID: astAstronaut}, {AssetID: astBlackHole, State: "calm"}}
	if !reflect.DeepEqual(got.AssetRefs, want) {
		t.Errorf("the exact repeat must be dropped, keeping the first entry: got %+v, want %+v", got.AssetRefs, want)
	}
}

func TestFindingFixReplyRefusesAssetWithTwoStates(t *testing.T) {
	_, err := ParseFindingFixReply(findingFixWithRefs(
		`["AST-ASTRONAUT-001",{"asset_id":"AST-BLACKHOLE-001","state":"calm"},{"asset_id":"AST-BLACKHOLE-001","state":"flaring"}]`), approvedWithStates())
	if !errors.Is(err, ErrUnreadableReply) || !strings.Contains(err.Error(), "hai lần") {
		t.Errorf("an asset written with two different states must be refused as unusable, got %v", err)
	}
}

func TestShotFixReplyDropsExactRepeatedAssetRef(t *testing.T) {
	raw := `{"composition":` + findingFixComp + `,"asset_refs":["AST-ASTRONAUT-001","AST-BLACKHOLE-001","AST-ASTRONAUT-001"]}`
	got, err := ParseShotFixReply([]byte(raw), sbApproved(astAstronaut, astBlackHole))
	if err != nil {
		t.Fatalf("an asset written twice with the same state must be read, got %v", err)
	}
	if !reflect.DeepEqual(got.AssetRefs, RefsOf(astAstronaut, astBlackHole)) {
		t.Errorf("the exact repeat must be dropped: got %+v", got.AssetRefs)
	}
}
