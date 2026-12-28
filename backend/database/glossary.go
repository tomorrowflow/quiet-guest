package database

import (
	"context"
	"time"

	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/bson/primitive"
	"go.mongodb.org/mongo-driver/mongo"
	"go.mongodb.org/mongo-driver/mongo/options"

	"codeberg.org/pluja/whishper/models"
)

func (m *MongoDb) glossary() (*mongo.Collection, context.Context, context.CancelFunc) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	return m.client.Database("whishper").Collection("glossary"), ctx, cancel
}

func (m *MongoDb) GetGlossary() ([]models.GlossaryTerm, error) {
	collection, ctx, cancel := m.glossary()
	defer cancel()
	terms := []models.GlossaryTerm{}
	cursor, err := collection.Find(ctx, bson.M{})
	if err != nil {
		return nil, err
	}
	return terms, cursor.All(ctx, &terms)
}

// SaveGlossaryTerm adds the term, or replaces the one with the same ID.
func (m *MongoDb) SaveGlossaryTerm(term models.GlossaryTerm) error {
	collection, ctx, cancel := m.glossary()
	defer cancel()
	_, err := collection.ReplaceOne(ctx, bson.M{"_id": term.ID}, term, options.Replace().SetUpsert(true))
	return err
}

func (m *MongoDb) DeleteGlossaryTerm(id primitive.ObjectID) error {
	collection, ctx, cancel := m.glossary()
	defer cancel()
	_, err := collection.DeleteOne(ctx, bson.M{"_id": id})
	return err
}
