package domain

import "testing"

func TestIsPersonBodyPartReadsBodyPartNames(t *testing.T) {
	body := []string{"head", "eyebrows", "left_upper_arm", "right_forearm", "forearm_r", "leftHand", "body_rim_light", "Left-Foot", " neck "}
	for _, name := range body {
		if !IsPersonBodyPart(name) {
			t.Errorf("%q should read as a body part <Person> draws", name)
		}
	}
	other := []string{"", "helmet_visor", "left", "rim_light", "head_lamp", "backpack", "badge"}
	for _, name := range other {
		if IsPersonBodyPart(name) {
			t.Errorf("%q should not read as a body part <Person> draws", name)
		}
	}
}

func TestIsPersonBodyPartOfOnlyHumanAssets(t *testing.T) {
	if !IsPersonBodyPartOf(AssetTypeHuman, "head") {
		t.Fatal("head of a human asset is drawn by <Person>")
	}
	if IsPersonBodyPartOf("animal", "head") {
		t.Fatal("head of a non-human asset is a <Part> of its own code")
	}
	if IsPersonBodyPartOf(AssetTypeHuman, "") {
		t.Fatal("a whole-asset action has no body part")
	}
}
