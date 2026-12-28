package database

import (
	"context"
	"time"

	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/bson/primitive"
	"go.mongodb.org/mongo-driver/mongo"

	"codeberg.org/pluja/whishper/models"
)

func (m *MongoDb) meetings() (*mongo.Collection, context.Context, context.CancelFunc) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	return m.client.Database("whishper").Collection("meetings"), ctx, cancel
}

func (m *MongoDb) NewMeeting(meeting *models.Meeting) error {
	collection, ctx, cancel := m.meetings()
	defer cancel()
	_, err := collection.InsertOne(ctx, meeting)
	return err
}

func (m *MongoDb) GetMeeting(id string) (*models.Meeting, error) {
	oid, err := primitive.ObjectIDFromHex(id)
	if err != nil {
		return nil, err
	}
	collection, ctx, cancel := m.meetings()
	defer cancel()
	var meeting models.Meeting
	err = collection.FindOne(ctx, bson.M{"_id": oid}).Decode(&meeting)
	return &meeting, err
}

func (m *MongoDb) GetMeetings() ([]*models.Meeting, error) {
	collection, ctx, cancel := m.meetings()
	defer cancel()
	meetings := []*models.Meeting{}
	cursor, err := collection.Find(ctx, bson.M{})
	if err != nil {
		return nil, err
	}
	return meetings, cursor.All(ctx, &meetings)
}

// UpdateMeeting does nothing when the meeting was deleted in the meantime.
func (m *MongoDb) UpdateMeeting(meeting *models.Meeting) error {
	collection, ctx, cancel := m.meetings()
	defer cancel()
	_, err := collection.UpdateOne(ctx, bson.M{"_id": meeting.ID}, bson.M{"$set": meeting})
	return err
}

func (m *MongoDb) DeleteMeeting(id primitive.ObjectID) error {
	collection, ctx, cancel := m.meetings()
	defer cancel()
	_, err := collection.DeleteOne(ctx, bson.M{"_id": id})
	return err
}
