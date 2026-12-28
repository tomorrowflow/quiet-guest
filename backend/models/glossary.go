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
