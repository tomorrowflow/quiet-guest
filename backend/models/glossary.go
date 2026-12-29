package models

import "go.mongodb.org/mongo-driver/bson/primitive"

// GlossaryTerm is a name or term with its correct spelling, and the misspellings that
// transcriptions are known to contain instead.
type GlossaryTerm struct {
	ID         primitive.ObjectID `bson:"_id" json:"id"`
	Term       string             `bson:"term" json:"term"`
	SoundsLike []string           `bson:"sounds_like" json:"soundsLike"`
	Context    string             `bson:"context" json:"context"`
}

// Correction is a place in a segment's text that was replaced with a glossary term.
type Correction struct {
	From string `json:"from"` // what the speech recognition wrote
	To   string `json:"to"`
	// Start is the position of To in the corrected text, in UTF-16 units as used by
	// JavaScript. Edits made later can move it.
	Start int `json:"start"`
}

// What the language model takes an unusual word for.
const (
	TermMisheard = "misheard" // a name or term in a wrong spelling
	TermName     = "name"     // a name or term that may well be right
	TermOrdinary = "ordinary" // no name or term
)

// TermAdvice is what the language model said about an unusual word of a transcription.
type TermAdvice struct {
	Word    string `bson:"word"`
	Kind    string `bson:"kind"`
	Heard   string `bson:"heard,omitempty"`   // the misspelling, if it is longer than Word
	Correct string `bson:"correct,omitempty"` // the spelling it proposes
}

// TermSuggestion is an unusual word the user may want to add to the glossary.
type TermSuggestion struct {
	Word     string   `json:"word"`
	Count    int      `json:"count"`
	Start    float64  `json:"start"` // where it is said first, in seconds
	Excerpts []string `json:"excerpts"`
	Kind     string   `json:"kind"` // empty until the language model was asked
	Heard    string   `json:"heard"`
	Correct  string   `json:"correct,omitempty"`
}

// SpokenLanguage is the ISO code of the language the transcription is written in.
func (t *Transcription) SpokenLanguage() string {
	if t.Result.Language != "" {
		return t.Result.Language
	}
	return t.Language
}

// SegmentChange replaces the text of one segment.
type SegmentChange struct {
	Index       int          `json:"index"`
	Start       float64      `json:"start"` // of the segment, to recognize it
	Was         string       `json:"was"`   // the text that is replaced
	Text        string       `json:"text"`
	Corrections []Correction `json:"corrections"` // all of the new text
}
