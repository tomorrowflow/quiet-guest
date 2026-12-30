package database

import (
	"context"
	"errors"
	"strings"
	"time"

	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/bson/primitive"
	"go.mongodb.org/mongo-driver/mongo"
	"go.mongodb.org/mongo-driver/mongo/options"

	"codeberg.org/pluja/whishper/models"
	"codeberg.org/pluja/whishper/voices"
)

const voiceSettings = "voices"

func (m *MongoDb) voices(collection string) (*mongo.Collection, context.Context, context.CancelFunc) {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	return m.client.Database("whishper").Collection(collection), ctx, cancel
}

// GetVoiceSettings returns empty settings when none were saved.
func (m *MongoDb) GetVoiceSettings() (settings models.VoiceSettings, err error) {
	collection, ctx, cancel := m.voices("settings")
	defer cancel()
	err = collection.FindOne(ctx, bson.M{"_id": voiceSettings}).Decode(&settings)
	if errors.Is(err, mongo.ErrNoDocuments) {
		err = nil
	}
	return settings, err
}

func (m *MongoDb) SaveVoiceSettings(settings models.VoiceSettings) error {
	collection, ctx, cancel := m.voices("settings")
	defer cancel()
	_, err := collection.UpdateOne(ctx, bson.M{"_id": voiceSettings},
		bson.M{"$set": settings}, options.Update().SetUpsert(true))
	return err
}

func (m *MongoDb) GetKnownVoices() ([]models.KnownVoice, error) {
	collection, ctx, cancel := m.voices("voices")
	defer cancel()
	cursor, err := collection.Find(ctx, bson.M{})
	if err != nil {
		return nil, err
	}
	known := []models.KnownVoice{}
	return known, cursor.All(ctx, &known)
}

// SaveKnownVoice adds the voice, or replaces the one with the same ID.
func (m *MongoDb) SaveKnownVoice(voice models.KnownVoice) error {
	collection, ctx, cancel := m.voices("voices")
	defer cancel()
	_, err := collection.ReplaceOne(ctx, bson.M{"_id": voice.ID}, voice, options.Replace().SetUpsert(true))
	return err
}

func (m *MongoDb) DeleteKnownVoice(id primitive.ObjectID) error {
	collection, ctx, cancel := m.voices("voices")
	defer cancel()
	_, err := collection.DeleteOne(ctx, bson.M{"_id": id})
	return err
}

// UpdateVoices replaces only the voice fingerprints of a transcription.
func (m *MongoDb) UpdateVoices(id string, all map[string]models.Voice) error {
	collection, ctx, cancel := m.voices("transcriptions")
	defer cancel()
	oid, err := primitive.ObjectIDFromHex(id)
	if err != nil {
		return err
	}
	update := bson.M{"$set": bson.M{"voices": all}}
	if len(all) == 0 {
		update = bson.M{"$unset": bson.M{"voices": ""}}
	}
	_, err = collection.UpdateOne(ctx, bson.M{"_id": oid}, update)
	return err
}

// ForgetVoice removes the fingerprints of a person from all transcriptions.
func (m *MongoDb) ForgetVoice(name string) error {
	collection, ctx, cancel := m.voices("transcriptions")
	defer cancel()
	cursor, err := collection.Find(ctx, bson.M{"voices": bson.M{"$exists": true}},
		options.Find().SetProjection(bson.M{"speaker_names": 1}))
	if err != nil {
		return err
	}
	var found []struct {
		ID    primitive.ObjectID `bson:"_id"`
		Names map[string]string  `bson:"speaker_names"`
	}
	if err := cursor.All(ctx, &found); err != nil {
		return err
	}
	for _, t := range found {
		fields := bson.M{}
		for label, given := range t.Names {
			if strings.EqualFold(strings.TrimSpace(given), strings.TrimSpace(name)) {
				fields["voices."+label] = ""
			}
		}
		if len(fields) == 0 {
			continue
		}
		if _, err := collection.UpdateOne(ctx, bson.M{"_id": t.ID}, bson.M{"$unset": fields}); err != nil {
			return err
		}
	}
	return nil
}

// ForgetAllVoices removes the known voices, and the fingerprints of all transcriptions.
func (m *MongoDb) ForgetAllVoices() error {
	collection, ctx, cancel := m.voices("voices")
	defer cancel()
	if _, err := collection.DeleteMany(ctx, bson.M{}); err != nil {
		return err
	}
	transcriptions, ctx, cancel := m.voices("transcriptions")
	defer cancel()
	_, err := transcriptions.UpdateMany(ctx, bson.M{"voices": bson.M{"$exists": true}}, bson.M{"$unset": bson.M{"voices": ""}})
	return err
}

// suggestNames proposes names for the speakers: those of the meeting platform, and
// those of known voices.
func (m *MongoDb) suggestNames(t *models.Transcription) error {
	t.SuggestedNames = t.SuggestSpeakerNames()
	if len(t.Voices) == 0 {
		return nil
	}
	settings, err := m.GetVoiceSettings()
	if err != nil || !settings.Enabled {
		return err
	}
	known, err := m.GetKnownVoices()
	if err != nil {
		return err
	}
	names, alike := voices.Match(t, known)
	t.VoiceNames = alike
	t.SuggestedNames = mergeNames(t.SuggestedNames, names)
	return nil
}

// mergeNames prefers the platform, unless it has one name for several speakers. They
// share a device then, and only their voices tell them apart.
func mergeNames(platform, byVoice map[string]string) map[string]string {
	speakers := map[string]int{}
	for _, name := range platform {
		speakers[name]++
	}
	merged := map[string]string{}
	for label, name := range platform {
		merged[label] = name
	}
	for label, name := range byVoice {
		if own := platform[label]; own == "" || speakers[own] > 1 {
			merged[label] = name
		}
	}
	return merged
}
