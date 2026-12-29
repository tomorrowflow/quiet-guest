package database

import (
	"context"
	"errors"
	"time"

	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/bson/primitive"
	"go.mongodb.org/mongo-driver/mongo"
	"go.mongodb.org/mongo-driver/mongo/options"

	"codeberg.org/pluja/whishper/models"
)

// The collection "calendar" holds two documents: the login and the settings.
const (
	calendarLogin    = "login"
	calendarSettings = "settings"
)

func (m *MongoDb) calendar(name string) (*mongo.Collection, context.Context, context.CancelFunc) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	return m.client.Database("whishper").Collection(name), ctx, cancel
}

// GetCalendarLogin returns the encrypted login, or nothing when there is none.
func (m *MongoDb) GetCalendarLogin() (string, error) {
	collection, ctx, cancel := m.calendar("calendar")
	defer cancel()
	var login struct {
		Token string `bson:"token"`
	}
	err := collection.FindOne(ctx, bson.M{"_id": calendarLogin}).Decode(&login)
	if errors.Is(err, mongo.ErrNoDocuments) {
		return "", nil
	}
	return login.Token, err
}

func (m *MongoDb) SaveCalendarLogin(token string) error {
	collection, ctx, cancel := m.calendar("calendar")
	defer cancel()
	_, err := collection.UpdateOne(ctx, bson.M{"_id": calendarLogin},
		bson.M{"$set": bson.M{"token": token}}, options.Update().SetUpsert(true))
	return err
}

// ReplaceCalendarLogin renews the login, unless it was removed or replaced meanwhile.
func (m *MongoDb) ReplaceCalendarLogin(old, token string) error {
	collection, ctx, cancel := m.calendar("calendar")
	defer cancel()
	_, err := collection.UpdateOne(ctx, bson.M{"_id": calendarLogin, "token": old},
		bson.M{"$set": bson.M{"token": token}})
	return err
}

func (m *MongoDb) DeleteCalendarLogin() error {
	collection, ctx, cancel := m.calendar("calendar")
	defer cancel()
	_, err := collection.DeleteOne(ctx, bson.M{"_id": calendarLogin})
	return err
}

func (m *MongoDb) GetCalendarSettings() (settings models.CalendarSettings, err error) {
	collection, ctx, cancel := m.calendar("calendar")
	defer cancel()
	err = collection.FindOne(ctx, bson.M{"_id": calendarSettings}).Decode(&settings)
	if errors.Is(err, mongo.ErrNoDocuments) {
		err = nil
	}
	return settings, err
}

func (m *MongoDb) SaveCalendarSettings(settings models.CalendarSettings) error {
	collection, ctx, cancel := m.calendar("calendar")
	defer cancel()
	_, err := collection.UpdateOne(ctx, bson.M{"_id": calendarSettings},
		bson.M{"$set": settings}, options.Update().SetUpsert(true))
	return err
}

func (m *MongoDb) GetCalendarBookings() ([]models.CalendarBooking, error) {
	collection, ctx, cancel := m.calendar("calendar_bookings")
	defer cancel()
	bookings := []models.CalendarBooking{}
	cursor, err := collection.Find(ctx, bson.M{})
	if err != nil {
		return nil, err
	}
	return bookings, cursor.All(ctx, &bookings)
}

func (m *MongoDb) SaveCalendarBooking(booking models.CalendarBooking) error {
	collection, ctx, cancel := m.calendar("calendar_bookings")
	defer cancel()
	_, err := collection.ReplaceOne(ctx, bson.M{"_id": booking.EventID}, booking, options.Replace().SetUpsert(true))
	return err
}

func (m *MongoDb) DeleteCalendarBooking(eventID string) error {
	collection, ctx, cancel := m.calendar("calendar_bookings")
	defer cancel()
	_, err := collection.DeleteOne(ctx, bson.M{"_id": eventID})
	return err
}

// SkipCalendarBooking remembers that the user does not want this recording. It does
// nothing for meetings that are not from the calendar.
func (m *MongoDb) SkipCalendarBooking(meetingID primitive.ObjectID) error {
	collection, ctx, cancel := m.calendar("calendar_bookings")
	defer cancel()
	_, err := collection.UpdateOne(ctx, bson.M{"meeting_id": meetingID}, bson.M{"$set": bson.M{"skipped": true}})
	return err
}
