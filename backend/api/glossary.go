package api

import (
	"errors"

	"github.com/goccy/go-json"
	"github.com/gofiber/fiber/v2"
	"github.com/rs/zerolog/log"
	"go.mongodb.org/mongo-driver/bson/primitive"

	"codeberg.org/pluja/whishper/glossary"
	"codeberg.org/pluja/whishper/models"
)

const maxGlossaryFile = 1024 * 1024 // bytes

func (s *Server) registerGlossaryRoutes() {
	s.Router.Get("/api/glossary", s.handleGetGlossary)
	s.Router.Get("/api/glossary/export", s.handleExportGlossary)
	s.Router.Post("/api/glossary/import", s.handleImportGlossary)
	s.Router.Post("/api/glossary", s.handleSaveGlossaryTerm)
	s.Router.Put("/api/glossary/:id", s.handleSaveGlossaryTerm)
	s.Router.Delete("/api/glossary/:id", s.handleDeleteGlossaryTerm)
}

// glossaryError answers with what the user can correct, or with a plain server error.
func glossaryError(c *fiber.Ctx, err error) error {
	var problem *glossary.Problem
	if errors.As(err, &problem) {
		return c.Status(fiber.StatusBadRequest).JSON(problem)
	}
	log.Error().Err(err).Msgf("Error handling %v %v", c.Method(), c.Path())
	return fiber.NewError(fiber.StatusInternalServerError, "Internal server error")
}

func (s *Server) handleGetGlossary(c *fiber.Ctx) error {
	terms, err := s.Db.GetGlossary()
	if err != nil {
		return glossaryError(c, err)
	}
	glossary.Sort(terms)
	return c.JSON(terms)
}

// handleSaveGlossaryTerm adds a term, or replaces the one named in the path.
func (s *Server) handleSaveGlossaryTerm(c *fiber.Ctx) error {
	var term models.GlossaryTerm
	if err := json.Unmarshal(c.Body(), &term); err != nil {
		return fiber.NewError(fiber.StatusBadRequest, "Body must be {term, soundsLike, context}")
	}
	term, err := glossary.Clean(term)
	if err != nil {
		return glossaryError(c, err)
	}

	s.glossary.Lock()
	defer s.glossary.Unlock()
	terms, err := s.Db.GetGlossary()
	if err != nil {
		return glossaryError(c, err)
	}
	if c.Params("id") == "" {
		term.ID = primitive.NewObjectID()
		terms = append(terms, term)
	} else {
		found := false
		for i := range terms {
			if terms[i].ID.Hex() == c.Params("id") {
				term.ID = terms[i].ID
				terms[i] = term
				found = true
			}
		}
		if !found {
			return fiber.NewError(fiber.StatusNotFound, "Not found")
		}
	}
	if err := glossary.Check(terms); err != nil {
		return glossaryError(c, err)
	}
	if err := s.Db.SaveGlossaryTerm(term); err != nil {
		return glossaryError(c, err)
	}
	return c.JSON(term)
}

func (s *Server) handleDeleteGlossaryTerm(c *fiber.Ctx) error {
	id, err := primitive.ObjectIDFromHex(c.Params("id"))
	if err != nil {
		return fiber.NewError(fiber.StatusNotFound, "Not found")
	}
	s.glossary.Lock()
	defer s.glossary.Unlock()
	if err := s.Db.DeleteGlossaryTerm(id); err != nil {
		return glossaryError(c, err)
	}
	return c.SendStatus(fiber.StatusNoContent)
}

func (s *Server) handleExportGlossary(c *fiber.Ctx) error {
	terms, err := s.Db.GetGlossary()
	if err != nil {
		return glossaryError(c, err)
	}
	glossary.Sort(terms)
	data, err := glossary.WriteCSV(terms)
	if err != nil {
		return glossaryError(c, err)
	}
	c.Attachment("glossary.csv")
	c.Set(fiber.HeaderContentType, "text/csv; charset=utf-8")
	return c.Send(data)
}

// handleImportGlossary adds the terms of a CSV file, sent as the body. Either all of
// them fit into the glossary or nothing is changed.
func (s *Server) handleImportGlossary(c *fiber.Ctx) error {
	if len(c.Body()) > maxGlossaryFile {
		return fiber.NewError(fiber.StatusRequestEntityTooLarge, "File too large")
	}
	imported, err := glossary.ReadCSV(c.Body())
	if err != nil {
		return glossaryError(c, err)
	}

	s.glossary.Lock()
	defer s.glossary.Unlock()
	terms, err := s.Db.GetGlossary()
	if err != nil {
		return glossaryError(c, err)
	}
	all, changed, err := glossary.Merge(terms, imported)
	if err != nil {
		return glossaryError(c, err)
	}
	for _, term := range changed {
		if err := s.Db.SaveGlossaryTerm(term); err != nil {
			return glossaryError(c, err)
		}
	}
	glossary.Sort(all)
	return c.JSON(fiber.Map{"imported": len(changed), "terms": all})
}
