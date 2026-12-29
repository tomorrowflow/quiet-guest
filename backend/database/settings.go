package database

import (
	"errors"

	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/mongo"
	"go.mongodb.org/mongo-driver/mongo/options"

	"codeberg.org/pluja/whishper/models"
)

const meetingSettings = "meetings"

// GetMeetingSettings returns empty settings when none were saved.
func (m *MongoDb) GetMeetingSettings() (settings models.MeetingSettings, err error) {
	collection, ctx, cancel := m.calendar("settings")
	defer cancel()
	err = collection.FindOne(ctx, bson.M{"_id": meetingSettings}).Decode(&settings)
	if errors.Is(err, mongo.ErrNoDocuments) {
		err = nil
	}
	return settings, err
}

func (m *MongoDb) SaveMeetingSettings(settings models.MeetingSettings) error {
	collection, ctx, cancel := m.calendar("settings")
	defer cancel()
	_, err := collection.UpdateOne(ctx, bson.M{"_id": meetingSettings},
		bson.M{"$set": settings}, options.Update().SetUpsert(true))
	return err
}
