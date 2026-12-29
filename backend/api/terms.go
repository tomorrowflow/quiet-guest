package api

import (
	"fmt"
	"strings"

	"github.com/goccy/go-json"
	"github.com/gofiber/fiber/v2"
	"github.com/rs/zerolog/log"

	"codeberg.org/pluja/whishper/glossary"
	"codeberg.org/pluja/whishper/models"
	"codeberg.org/pluja/whishper/summarize"
)

func (s *Server) registerTermRoutes() {
	s.Router.Get("/api/transcriptions/:id/terms", s.handleGetTerms)
	s.Router.Post("/api/transcriptions/:id/terms/check", s.handleCheckTerms)
	s.Router.Get("/api/transcriptions/:id/terms/common", s.handleIsCommon)
	s.Router.Post("/api/glossary/learn", s.handleLearnTerm)
	s.Router.Post("/api/glossary/ignore", s.handleIgnoreWord)
	s.Router.Post("/api/glossary/unignore", s.handleIgnoreWord)
}

// suggestTerms finds the unusual words of a transcription, with the advice on them.
func (s *Server) suggestTerms(t *models.Transcription) ([]models.TermSuggestion, []models.GlossaryTerm, error) {
	terms, err := s.Db.GetGlossary()
	if err != nil {
		return nil, nil, err
	}
	ignored, err := s.Db.GetIgnoredWords()
	if err != nil {
		return nil, nil, err
	}
	suggestions := glossary.Suggest(t, terms, ignored)
	glossary.Advise(t, terms, suggestions)
	return suggestions, terms, nil
}

// handleGetTerms returns the unusual words of a transcription, and whether the
// language model is looking at them.
func (s *Server) handleGetTerms(c *fiber.Ctx) error {
	id := c.Params("id")
	running, failure := s.termChecks.state(id) // before the database, as for summaries
	t := s.Db.GetTranscription(id)
	if t == nil {
		return fiber.NewError(fiber.StatusNotFound, "Not found")
	}
	suggestions, _, err := s.suggestTerms(t)
	if err != nil {
		return glossaryError(c, err)
	}
	return c.JSON(fiber.Map{
		"enabled":     summarize.Enabled(),
		"supported":   glossary.CanSuggest(t.SpokenLanguage()),
		"running":     running,
		"error":       failure,
		"suggestions": suggestions,
	})
}

// handleCheckTerms has the language model look at the unusual words, in the background.
func (s *Server) handleCheckTerms(c *fiber.Ctx) error {
	id := strings.Clone(c.Params("id")) // fiber reuses the buffer after the request
	if !summarize.Enabled() {
		return fiber.NewError(fiber.StatusServiceUnavailable, "No language model configured")
	}
	t := s.Db.GetTranscription(id)
	if t == nil {
		return fiber.NewError(fiber.StatusNotFound, "Not found")
	}
	if t.Status != models.TranscriptionStatusDone {
		return fiber.NewError(fiber.StatusConflict, "The transcription is not finished")
	}
	if s.termChecks.start(id) {
		go func() {
			err := s.checkTerms(id)
			if err != nil {
				log.Error().Err(err).Msgf("Error checking the terms of transcription %v", id)
			}
			s.termChecks.finish(id, err)
		}()
	}
	return c.SendStatus(fiber.StatusAccepted)
}

func (s *Server) checkTerms(id string) (err error) {
	defer func() {
		if r := recover(); r != nil {
			err = fmt.Errorf("internal error: %v", r)
		}
	}()
	s.summaries.model.Lock()
	defer s.summaries.model.Unlock()

	t := s.Db.GetTranscription(id)
	if t == nil {
		return fmt.Errorf("transcription %v no longer exists", id)
	}
	suggestions, terms, err := s.suggestTerms(t)
	if err != nil {
		return err
	}
	open := []models.TermSuggestion{}
	for _, suggestion := range suggestions {
		if suggestion.Kind == "" {
			open = append(open, suggestion)
		}
	}
	if len(open) == 0 {
		return nil
	}
	known := []string{}
	for _, term := range terms {
		if term.Context != "" {
			known = append(known, fmt.Sprintf("%s (%s)", term.Term, term.Context))
		} else {
			known = append(known, term.Term)
		}
	}
	for _, name := range t.SpeakerNames {
		known = append(known, name+" (speaker)")
	}
	advice, err := summarize.CheckTerms(open, known)
	if err != nil {
		return err
	}
	return s.Db.UpdateTermAdvice(id, append(t.TermAdvice, advice...))
}

// handleIsCommon tells whether ?text= consists of ordinary words. As a misspelling in the
// glossary, it would then be replaced where it is right.
func (s *Server) handleIsCommon(c *fiber.Ctx) error {
	t := s.Db.GetTranscription(c.Params("id"))
	if t == nil {
		return fiber.NewError(fiber.StatusNotFound, "Not found")
	}
	return c.JSON(fiber.Map{"common": glossary.IsCommon(t.SpokenLanguage(), c.Query("text"))})
}

// handleLearnTerm adds a misspelling to a term, and the term itself if it is new.
func (s *Server) handleLearnTerm(c *fiber.Ctx) error {
	var body struct {
		Heard string `json:"heard"`
		Term  string `json:"term"`
	}
	if err := json.Unmarshal(c.Body(), &body); err != nil {
		return fiber.NewError(fiber.StatusBadRequest, "Body must be {heard, term}")
	}
	s.glossary.Lock()
	defer s.glossary.Unlock()
	terms, err := s.Db.GetGlossary()
	if err != nil {
		return glossaryError(c, err)
	}
	term, err := glossary.Learn(terms, body.Heard, body.Term)
	if err != nil {
		return glossaryError(c, err)
	}
	if err := s.Db.SaveGlossaryTerm(term); err != nil {
		return glossaryError(c, err)
	}
	return c.JSON(term)
}

// handleIgnoreWord stops a word from being suggested in any transcription, or undoes that.
func (s *Server) handleIgnoreWord(c *fiber.Ctx) error {
	var body struct {
		Word string `json:"word"`
	}
	if err := json.Unmarshal(c.Body(), &body); err != nil || glossary.IgnoreKey(body.Word) == "" {
		return fiber.NewError(fiber.StatusBadRequest, "Body must be {word}")
	}
	change := s.Db.IgnoreWord
	if strings.HasSuffix(c.Path(), "/unignore") {
		change = s.Db.UnignoreWord
	}
	if err := change(glossary.IgnoreKey(body.Word)); err != nil {
		return glossaryError(c, err)
	}
	return c.SendStatus(fiber.StatusNoContent)
}
