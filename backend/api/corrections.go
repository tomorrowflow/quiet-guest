package api

import (
	"fmt"
	"math"
	"strings"

	"github.com/goccy/go-json"
	"github.com/gofiber/fiber/v2"
	"github.com/rs/zerolog/log"

	"codeberg.org/pluja/whishper/models"
)

const (
	maxSegmentText  = 100_000 // bytes
	maxStartDrift   = 0.001   // seconds by which a segment's start may differ
	segmentsChanged = "The text has changed, reload and try again"
)

func (s *Server) registerCorrectionRoutes() {
	s.Router.Put("/api/transcriptions/:id/segment-texts", s.handleUpdateSegmentTexts)
}

// handleUpdateSegmentTexts changes the text of single segments, and nothing else, so
// that a correction never overwrites what was edited elsewhere. Either all segments
// still have the text the change is based on, or nothing is saved.
func (s *Server) handleUpdateSegmentTexts(c *fiber.Ctx) error {
	id := c.Params("id")
	var changes []models.SegmentChange
	if err := json.Unmarshal(c.Body(), &changes); err != nil || len(changes) == 0 {
		return fiber.NewError(fiber.StatusBadRequest, "Body must be a non-empty JSON array of {index, start, was, text, corrections}")
	}

	s.corrections.Lock()
	defer s.corrections.Unlock()
	t := s.Db.GetTranscription(id)
	if t == nil {
		return fiber.NewError(fiber.StatusNotFound, "Not found")
	}
	segments := t.Result.Segments
	seen := map[int]bool{}
	for i := range changes {
		change := &changes[i]
		if seen[change.Index] || len(change.Text) > maxSegmentText || len(change.Corrections) > len(change.Text) {
			return fiber.NewError(fiber.StatusBadRequest, fmt.Sprintf("Invalid change of segment %d", change.Index))
		}
		seen[change.Index] = true
		if change.Index < 0 || change.Index >= len(segments) || segments[change.Index].Text != change.Was ||
			math.Abs(segments[change.Index].Start-change.Start) > maxStartDrift {
			return fiber.NewError(fiber.StatusConflict, segmentsChanged)
		}
		if change.Corrections == nil {
			change.Corrections = []models.Correction{}
		}
		segments[change.Index].Text = change.Text
	}
	texts := make([]string, len(segments))
	for i := range segments {
		texts[i] = segments[i].Text
	}
	fullText := strings.Join(strings.Fields(strings.Join(texts, " ")), " ")

	matched, err := s.Db.UpdateSegmentTexts(id, changes, fullText)
	if err != nil {
		log.Error().Err(err).Msgf("Error updating the text of transcription %v", id)
		return fiber.NewError(fiber.StatusInternalServerError, "Internal server error")
	}
	if !matched {
		return fiber.NewError(fiber.StatusConflict, segmentsChanged)
	}
	updated := s.Db.GetTranscription(id)
	if updated == nil {
		return fiber.NewError(fiber.StatusNotFound, "Not found")
	}
	s.BroadcastTranscription(updated)
	return c.JSON(updated)
}
