package api

import (
	"github.com/gofiber/fiber/v2"
	"github.com/rs/zerolog/log"

	"codeberg.org/pluja/whishper/models"
	"codeberg.org/pluja/whishper/search"
)

func (s *Server) registerSearchRoutes() {
	s.Router.Get("/api/search", s.handleSearch)
}

// handleSearch finds the words of `q` in the text of all transcriptions.
func (s *Server) handleSearch(c *fiber.Ctx) error {
	results := []*search.Result{}
	terms := search.Terms(c.Query("q"))
	if terms == nil {
		return c.JSON(results)
	}
	err := s.Db.EachTranscript(func(t *models.Transcription) {
		if result := search.Find(t, terms); result != nil {
			results = append(results, result)
		}
	})
	if err != nil {
		log.Error().Err(err).Msg("Error searching the transcriptions")
		return fiber.NewError(fiber.StatusInternalServerError, "Error searching the transcriptions")
	}
	return c.JSON(results)
}
