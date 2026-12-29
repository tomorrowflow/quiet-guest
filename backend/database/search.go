package database

import (
	"context"
	"time"

	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/mongo/options"

	"codeberg.org/pluja/whishper/models"
)

// EachTranscript calls found with every transcription, one after the other. Only what was
// said when and by whom is loaded, which is a small part of the stored data.
func (m *MongoDb) EachTranscript(found func(*models.Transcription)) error {
	return m.each(bson.M{}, bson.M{
		"speaker_names":           1,
		"result.segments.start":   1,
		"result.segments.text":    1,
		"result.segments.speaker": 1,
	}, found)
}

// EachSummary calls found with every transcription that has a summary. Only its file name,
// its time and the action items are loaded.
func (m *MongoDb) EachSummary(found func(*models.Transcription)) error {
	return m.each(bson.M{"summary.id": bson.M{"$exists": true}}, bson.M{
		"fileName":             1,
		"recorded_at":          1,
		"summary.id":           1,
		"summary.action_items": 1,
	}, found)
}

func (m *MongoDb) each(filter, fields bson.M, found func(*models.Transcription)) error {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	cursor, err := m.client.Database("whishper").Collection("transcriptions").
		Find(ctx, filter, options.Find().SetProjection(fields))
	if err != nil {
		return err
	}
	defer cursor.Close(ctx)
	for cursor.Next(ctx) {
		var t models.Transcription
		if err := cursor.Decode(&t); err != nil {
			return err
		}
		found(&t)
	}
	return cursor.Err()
}
