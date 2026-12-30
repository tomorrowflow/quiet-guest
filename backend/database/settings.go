package database

import (
	"errors"

	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/mongo"
	"go.mongodb.org/mongo-driver/mongo/options"

	"codeberg.org/pluja/whishper/models"
)

const (
	meetingSettings = "meetings"
	botPicture      = "bot_picture"
)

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

// GetBotPicture returns nothing if the user did not choose a picture.
func (m *MongoDb) GetBotPicture() ([]byte, error) {
	collection, ctx, cancel := m.calendar("settings")
	defer cancel()
	var saved struct {
		Data []byte `bson:"data"`
	}
	err := collection.FindOne(ctx, bson.M{"_id": botPicture}).Decode(&saved)
	if errors.Is(err, mongo.ErrNoDocuments) {
		err = nil
	}
	return saved.Data, err
}

// SaveBotPicture deletes the picture if there is no data.
func (m *MongoDb) SaveBotPicture(data []byte) error {
	collection, ctx, cancel := m.calendar("settings")
	defer cancel()
	if len(data) == 0 {
		_, err := collection.DeleteOne(ctx, bson.M{"_id": botPicture})
		return err
	}
	_, err := collection.UpdateOne(ctx, bson.M{"_id": botPicture},
		bson.M{"$set": bson.M{"data": data}}, options.Update().SetUpsert(true))
	return err
}
