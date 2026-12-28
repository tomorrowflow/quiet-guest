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

// ignoredWords holds the words that are not to be suggested for the glossary, as IDs.
func (m *MongoDb) ignoredWords() (*mongo.Collection, context.Context, context.CancelFunc) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	return m.client.Database("whishper").Collection("glossary_ignored"), ctx, cancel
}

func (m *MongoDb) GetIgnoredWords() ([]string, error) {
	collection, ctx, cancel := m.ignoredWords()
	defer cancel()
	cursor, err := collection.Find(ctx, bson.M{})
	if err != nil {
		return nil, err
	}
	var docs []struct {
		Word string `bson:"_id"`
	}
	if err := cursor.All(ctx, &docs); err != nil {
		return nil, err
	}
	words := []string{}
	for _, d := range docs {
		words = append(words, d.Word)
	}
	return words, nil
}

func (m *MongoDb) IgnoreWord(word string) error {
	collection, ctx, cancel := m.ignoredWords()
	defer cancel()
	_, err := collection.ReplaceOne(ctx, bson.M{"_id": word}, bson.M{"_id": word}, options.Replace().SetUpsert(true))
	return err
}

func (m *MongoDb) UnignoreWord(word string) error {
	collection, ctx, cancel := m.ignoredWords()
	defer cancel()
	_, err := collection.DeleteOne(ctx, bson.M{"_id": word})
	return err
}

// UpdateTermAdvice replaces only what the language model said about unusual words.
func (m *MongoDb) UpdateTermAdvice(id string, advice []models.TermAdvice) error {
	matched, err := m.setFields(id, nil, bson.D{primitive.E{Key: "term_advice", Value: advice}})
	if err == nil && !matched {
		return mongo.ErrNoDocuments
	}
	return err
}
