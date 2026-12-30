package database

import (
	"context"
	"errors"
	"fmt"
	"os"
	"time"

	"github.com/rs/zerolog/log"
	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/bson/primitive"
	"go.mongodb.org/mongo-driver/mongo"
	"go.mongodb.org/mongo-driver/mongo/options"

	"codeberg.org/pluja/whishper/models"
)

type MongoDb struct {
	client *mongo.Client
}

func NewMongoDb() *MongoDb {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	var client *mongo.Client
	var err error
	mongoUri := fmt.Sprintf("mongodb://%v", os.Getenv("DB_ENDPOINT"))
	credentials := options.Credential{
		Username: os.Getenv("DB_USER"),
		Password: os.Getenv("DB_PASS"),
	}

	// Set auth method to PLAIN if using FerretDB
	if os.Getenv("FERRETDB_ENABLED") != "" {
		log.Printf("FerretDB enabled, setting auth mechanism to PLAIN...")
		credentials.AuthMechanism = "PLAIN"
	}

	client, err = mongo.Connect(ctx, options.Client().ApplyURI(mongoUri).SetAuth(credentials))
	if err != nil {
		log.Error().Err(err).Msg("Error connecting to mongodb")
	}
	return &MongoDb{
		client: client,
	}
}

func (m *MongoDb) GetTranscription(id string) *models.Transcription {
	collection := m.client.Database("whishper").Collection("transcriptions")
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	oid, err := primitive.ObjectIDFromHex(id)
	if err != nil {
		log.Printf("Error converting id to object id: %v", err)
		return nil
	}
	filter := bson.D{primitive.E{Key: "_id", Value: oid}}
	var result models.Transcription
	err = collection.FindOne(ctx, filter).Decode(&result)
	if err != nil {
		log.Printf("Error getting transcription: %v", err)
		return nil
	}
	if result.Summary != nil {
		result.Summary.Stale = result.Summary.SourceHash != result.SummarySourceHash()
	}
	if err := m.suggestNames(&result); err != nil {
		log.Error().Err(err).Msg("Error recognizing voices")
	}
	return &result
}

func (m *MongoDb) DeleteTranscription(id string) error {
	collection := m.client.Database("whishper").Collection("transcriptions")
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	oid, err := primitive.ObjectIDFromHex(id)
	if err != nil {
		log.Debug().Msg("Error converting id to object id.")
		return err
	}

	filter := bson.D{primitive.E{Key: "_id", Value: oid}}
	_, err = collection.DeleteOne(ctx, filter)
	if err != nil {
		log.Debug().Msg("Error deleting transcription")
		return err
	}
	return nil
}

func (m *MongoDb) NewTranscription(t *models.Transcription) (*models.Transcription, error) {
	collection := m.client.Database("whishper").Collection("transcriptions")
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	// Create a new mongodb object id
	i, err := collection.InsertOne(ctx, t)
	if err != nil {
		log.Printf("Error creating new transcription: %v", err)
		return nil, err
	}
	// Set the id of the transcription to the mongodb object id
	t.ID = i.InsertedID.(primitive.ObjectID)
	return t, nil
}

func (s *MongoDb) GetAllTranscriptions() []*models.Transcription {
	collection := s.client.Database("whishper").Collection("transcriptions")
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	cursor, err := collection.Find(ctx, bson.D{})
	if err != nil {
		log.Printf("Error getting transcriptions: %v", err)
		return nil
	}
	defer cursor.Close(ctx)

	var transcriptions []*models.Transcription
	for cursor.Next(ctx) {
		var result models.Transcription
		err := cursor.Decode(&result)
		if err != nil {
			log.Printf("Error decoding transcription: %v", err)
			return nil
		}
		transcriptions = append(transcriptions, &result)
	}
	if err := cursor.Err(); err != nil {
		log.Printf("Error getting transcriptions: %v", err)
		return nil
	}
	return transcriptions
}

func (s *MongoDb) GetPendingTranscriptions() []*models.Transcription {
	collection := s.client.Database("whishper").Collection("transcriptions")
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	filter := bson.D{primitive.E{Key: "status", Value: models.TranscriptionStatusPending}}
	cursor, err := collection.Find(ctx, filter)
	if err != nil {
		log.Printf("Error getting transcriptions: %v", err)
		return nil
	}

	defer cursor.Close(ctx)
	var transcriptions []*models.Transcription
	for cursor.Next(ctx) {
		var result models.Transcription
		err := cursor.Decode(&result)
		if err != nil {
			log.Printf("Error decoding transcription: %v", err)
			return nil
		}
		transcriptions = append(transcriptions, &result)
	}

	return transcriptions
}

func (s *MongoDb) GetRunningTranscription() []*models.Transcription {
	collection := s.client.Database("whishper").Collection("transcriptions")
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	filter := bson.D{primitive.E{Key: "status", Value: models.TranscriptionStatusRunning}}
	cursor, err := collection.Find(ctx, filter)
	if err != nil {
		log.Printf("Error getting transcriptions: %v", err)
		return nil
	}
	defer cursor.Close(ctx)
	var transcriptions []*models.Transcription
	for cursor.Next(ctx) {
		var result models.Transcription
		err := cursor.Decode(&result)
		if err != nil {
			log.Printf("Error decoding transcription: %v", err)
			return nil
		}
		transcriptions = append(transcriptions, &result)
	}
	return transcriptions
}

func (m *MongoDb) UpdateTranscription(t *models.Transcription) (*models.Transcription, error) {
	collection := m.client.Database("whishper").Collection("transcriptions")
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	filter := bson.D{primitive.E{Key: "_id", Value: t.ID}}
	// The summary, the advice on terms and the voices have their own updates. Leaving them out keeps
	// a full-document save (editor, translation) from bringing back older ones.
	doc := *t
	doc.Summary = nil
	doc.TermAdvice = nil
	doc.Voices = nil
	updateQuery := bson.D{primitive.E{Key: "$set", Value: &doc}}
	updateResult, err := collection.UpdateOne(ctx, filter, updateQuery)
	if err != nil {
		return nil, err
	}

	if updateResult.MatchedCount == 0 {
		return nil, errors.New("no documents matched the filter")
	}
	if updateResult.ModifiedCount == 0 {
		return nil, errors.New("no documents were modified")
	}

	return t, nil
}

// UpdateSpeakerNames replaces only the speaker name mapping of a transcription, so
// renaming speakers never races with a full-document save from the editor. An empty
// mapping removes the field, which restores the default "Speaker N" names.
func (m *MongoDb) UpdateSpeakerNames(id string, names map[string]string) (*models.Transcription, error) {
	collection := m.client.Database("whishper").Collection("transcriptions")
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	oid, err := primitive.ObjectIDFromHex(id)
	if err != nil {
		return nil, err
	}

	filter := bson.D{primitive.E{Key: "_id", Value: oid}}
	var update bson.D
	if len(names) == 0 {
		update = bson.D{primitive.E{Key: "$unset", Value: bson.D{primitive.E{Key: "speaker_names", Value: ""}}}}
	} else {
		update = bson.D{primitive.E{Key: "$set", Value: bson.D{primitive.E{Key: "speaker_names", Value: names}}}}
	}

	updateResult, err := collection.UpdateOne(ctx, filter, update)
	if err != nil {
		return nil, err
	}
	if updateResult.MatchedCount == 0 {
		return nil, errors.New("no documents matched the filter")
	}

	return m.GetTranscription(id), nil
}

// UpdateSegmentSpeakers sets the speaker of individual segments. `paths` maps a
// document path ("result.segments.12.speaker") to the new label; only those fields
// are written, so a correction never overwrites text edited elsewhere.
func (m *MongoDb) UpdateSegmentSpeakers(id string, paths map[string]string) (*models.Transcription, error) {
	collection := m.client.Database("whishper").Collection("transcriptions")
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	oid, err := primitive.ObjectIDFromHex(id)
	if err != nil {
		return nil, err
	}

	set := bson.D{}
	for path, speaker := range paths {
		set = append(set, primitive.E{Key: path, Value: speaker})
	}

	filter := bson.D{primitive.E{Key: "_id", Value: oid}}
	update := bson.D{primitive.E{Key: "$set", Value: set}}
	updateResult, err := collection.UpdateOne(ctx, filter, update)
	if err != nil {
		return nil, err
	}
	if updateResult.MatchedCount == 0 {
		return nil, errors.New("no documents matched the filter")
	}

	return m.GetTranscription(id), nil
}

// UpdateSegmentTexts changes the text of single segments, and the full text along with
// them, provided the segments still have the text they are changed from. It reports
// whether they did.
func (m *MongoDb) UpdateSegmentTexts(id string, changes []models.SegmentChange, fullText string) (bool, error) {
	where := bson.D{}
	fields := bson.D{primitive.E{Key: "result.text", Value: fullText}}
	for _, change := range changes {
		segment := fmt.Sprintf("result.segments.%d.", change.Index)
		where = append(where, primitive.E{Key: segment + "text", Value: change.Was})
		fields = append(fields,
			primitive.E{Key: segment + "text", Value: change.Text},
			primitive.E{Key: segment + "corrections", Value: change.Corrections})
	}
	return m.setFields(id, where, fields)
}

// UpdateSummary replaces only the summary of a transcription.
func (m *MongoDb) UpdateSummary(id string, summary *models.Summary) error {
	matched, err := m.setFields(id, nil, bson.D{primitive.E{Key: "summary", Value: summary}})
	if err == nil && !matched {
		return errors.New("no documents matched the filter")
	}
	return err
}

// UpdateActionItems replaces the action items, provided summaryID is still the
// current summary. It reports whether it was.
func (m *MongoDb) UpdateActionItems(id string, summaryID string, items []models.ActionItem) (bool, error) {
	return m.setFields(id,
		bson.D{primitive.E{Key: "summary.id", Value: summaryID}},
		bson.D{primitive.E{Key: "summary.action_items", Value: items}})
}

// setFields sets single fields of a transcription that also matches `where`.
func (m *MongoDb) setFields(id string, where bson.D, fields bson.D) (bool, error) {
	collection := m.client.Database("whishper").Collection("transcriptions")
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	oid, err := primitive.ObjectIDFromHex(id)
	if err != nil {
		return false, err
	}
	filter := append(bson.D{primitive.E{Key: "_id", Value: oid}}, where...)
	result, err := collection.UpdateOne(ctx, filter, bson.D{primitive.E{Key: "$set", Value: fields}})
	if err != nil {
		return false, err
	}
	return result.MatchedCount > 0, nil
}
