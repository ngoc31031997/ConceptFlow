package domain

import (
	"regexp"
	"strings"
)

// AssetTypeHuman is the type of an asset drawn from the kit's <Person>. The
// person draws its own body (head, arms, legs, face) as rig bones, not as
// <Part>s, so the shot builder cannot move one body part from a timeline.
const AssetTypeHuman = "human"

// personSideWords mark a side inside a part name; they are dropped before the
// name is read.
var personSideWords = wordSet("left", "right", "l", "r", "near", "far", "trai", "phai")

// personBodyWords name the body parts <Person> draws. The same list is in
// rendering's illustration_style.py (PERSON_BODY_WORDS), which lets step 11
// and step 15 accept these names without a <Part> in the code.
var personBodyWordList = []string{
	"head", "neck", "face", "eye", "eyes", "brow", "brows", "mouth", "jaw", "torso", "body", "chest", "spine",
	"hip", "hips", "arm", "arms", "upper", "fore", "forearm", "elbow", "wrist", "hand", "hands", "finger",
	"fingers", "leg", "legs", "thigh", "knee", "shin", "ankle", "foot", "feet", "lower", "calf", "shoulder",
	"shoulders", "palm", "thumb", "toe", "toes", "pelvis", "waist", "belly", "abdomen", "stomach", "back",
	"cheek", "cheeks", "nose", "ear", "ears", "lip", "lips", "chin", "forehead", "hair", "skin", "eyebrow",
	"eyebrows", "eyelid", "eyelids", "eyelash", "eyelashes", "pupil", "pupils", "iris", "teeth", "tongue"}

var personBodyWords = wordSet(personBodyWordList...)

// PersonBodyWords lists the body part words <Person> draws, in the order the
// code keeps them, for a prompt that tells the model which words name a place
// to attach to on a human asset.
func PersonBodyWords() []string {
	return append([]string(nil), personBodyWordList...)
}

// personLightWords name light and shade layers of the body (body_rim_light),
// which the kit's materials draw on <Person>.
var personLightWords = wordSet("rim", "light", "lighting", "highlight", "shadow", "shade", "shading", "outline")

var (
	partNameSplit = regexp.MustCompile(`[_\-\s]+`)
	partNameCamel = regexp.MustCompile(`([a-z0-9])([A-Z])`)
)

func wordSet(words ...string) map[string]bool {
	set := make(map[string]bool, len(words))
	for _, w := range words {
		set[w] = true
	}
	return set
}

// IsPersonBodyPart says whether a moving part name is a body part <Person>
// draws itself (left_arm, forearm_r, head, body_rim_light). The name is
// lower-cased and split on _, -, spaces and lower-to-upper case changes; side
// words are dropped; every other word must be a body or light word, and at
// least one a body word.
func IsPersonBodyPart(name string) bool {
	spaced := partNameCamel.ReplaceAllString(strings.TrimSpace(name), "$1 $2")
	body := false
	for _, w := range partNameSplit.Split(strings.ToLower(spaced), -1) {
		switch {
		case w == "" || personSideWords[w] || personLightWords[w]:
		case personBodyWords[w]:
			body = true
		default:
			return false
		}
	}
	return body
}

// IsPersonBodyPartOf says whether part is a body part of an asset of type
// assetType that <Person> draws.
func IsPersonBodyPartOf(assetType, part string) bool {
	return assetType == AssetTypeHuman && part != "" && IsPersonBodyPart(part)
}
