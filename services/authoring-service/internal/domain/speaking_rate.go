package domain

import "math"

// wordsPerMinute is the fallback speaking rate per content language, used
// when the project's voice has no measured calibration of its own.
var wordsPerMinute = map[string]float64{
	"vi": 140,
	"en": 150,
}

// BeatSheetWordsPerMinute is the speaking rate a narration budget is converted
// at: the voice's measured rate when there is one (calibratedWPM > 0), else
// the language default, else English.
func BeatSheetWordsPerMinute(language string, calibratedWPM float64) float64 {
	if calibratedWPM > 0 && !math.IsInf(calibratedWPM, 0) {
		return calibratedWPM
	}
	if wpm, ok := wordsPerMinute[language]; ok {
		return wpm
	}
	return wordsPerMinute["en"]
}
