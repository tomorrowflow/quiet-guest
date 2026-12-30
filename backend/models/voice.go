package models

import (
	"time"

	"go.mongodb.org/mongo-driver/bson/primitive"
)

// Voice is the fingerprint of one speaker of a recording: similar voices have
// embeddings that point in a similar direction.
type Voice struct {
	Embedding []float64 `bson:"embedding" json:"embedding"`
	Seconds   float64   `bson:"seconds" json:"seconds"` // of speech it was made from
}

// KnownVoice is a person whose voice is recognized in new recordings.
type KnownVoice struct {
	ID        primitive.ObjectID `bson:"_id"`
	Name      string             `bson:"name"`
	Samples   []VoiceSample      `bson:"samples"` // oldest first
	UpdatedAt time.Time          `bson:"updated_at"`
}

// VoiceSample is a voice that the user gave a name in a recording.
type VoiceSample struct {
	TranscriptionID primitive.ObjectID `bson:"transcription_id"`
	Voice           `bson:",inline"`
}

// VoiceSettings are off by default: voice fingerprints are biometric data.
type VoiceSettings struct {
	Enabled bool `bson:"enabled" json:"enabled"`
}
