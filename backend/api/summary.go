package api

import (
	"fmt"
	"strings"
	"sync"

	"github.com/goccy/go-json"
	"github.com/gofiber/fiber/v2"
	"github.com/rs/zerolog/log"

	"codeberg.org/pluja/whishper/models"
	"codeberg.org/pluja/whishper/summarize"
)

// summaryJobs tracks summaries being generated. It lives in memory on purpose: a
// restart ends the job, and nothing in the database keeps claiming it still runs.
type summaryJobs struct {
	mu      sync.Mutex
	running map[string]bool
	errors  map[string]string // last failure, until the next attempt
	model   sync.Mutex        // one request at a time, the GPU is shared
}

func newSummaryJobs() *summaryJobs {
	return &summaryJobs{running: map[string]bool{}, errors: map[string]string{}}
}

// start reports false when a job for this transcription is already running.
func (j *summaryJobs) start(id string) bool {
	j.mu.Lock()
	defer j.mu.Unlock()
	if j.running[id] {
		return false
	}
	j.running[id] = true
	delete(j.errors, id)
	return true
}

func (j *summaryJobs) finish(id string, err error) {
	j.mu.Lock()
	defer j.mu.Unlock()
	delete(j.running, id)
	if err != nil {
		j.errors[id] = err.Error()
	}
}

func (j *summaryJobs) state(id string) (bool, string) {
	j.mu.Lock()
	defer j.mu.Unlock()
	return j.running[id], j.errors[id]
}

func (s *Server) registerSummaryRoutes() {
	s.Router.Get("/api/transcriptions/:id/summary", s.handleGetSummary)
	s.Router.Post("/api/transcriptions/:id/summary", s.handleCreateSummary)
	s.Router.Put("/api/transcriptions/:id/action-items", s.handleUpdateActionItems)
}

// handleGetSummary returns the summary and whether one is being generated.
func (s *Server) handleGetSummary(c *fiber.Ctx) error {
	id := c.Params("id")
	// Read before the database: a job that ends in between is then reported as
	// running once more, never as finished without its summary.
	running, failure := s.summaries.state(id)
	t := s.Db.GetTranscription(id)
	if t == nil {
		return fiber.NewError(fiber.StatusNotFound, "Not found")
	}
	return c.JSON(fiber.Map{
		"enabled": summarize.Enabled(),
		"running": running,
		"error":   failure,
		"summary": t.Summary,
	})
}

// handleCreateSummary starts generating a summary in the background. Tasks can only
// be attributed to people once the speakers are named, so it refuses to run before
// that unless the body says {"allowUnnamed": true}.
func (s *Server) handleCreateSummary(c *fiber.Ctx) error {
	id := strings.Clone(c.Params("id")) // fiber reuses the buffer after the request
	if !summarize.Enabled() {
		return fiber.NewError(fiber.StatusServiceUnavailable, "No language model configured")
	}
	var body struct {
		AllowUnnamed bool `json:"allowUnnamed"`
	}
	if len(c.Body()) > 0 {
		if err := json.Unmarshal(c.Body(), &body); err != nil {
			return fiber.NewError(fiber.StatusBadRequest, "Bad request")
		}
	}
	t := s.Db.GetTranscription(id)
	if t == nil {
		return fiber.NewError(fiber.StatusNotFound, "Not found")
	}
	if t.Status != models.TranscriptionStatusDone {
		return fiber.NewError(fiber.StatusConflict, "The transcription is not finished")
	}
	if !body.AllowUnnamed && !t.SpeakersReady() {
		return fiber.NewError(fiber.StatusConflict, "Name all speakers first")
	}

	if s.summaries.start(id) {
		go func() {
			err := s.createSummary(id)
			if err != nil {
				log.Error().Err(err).Msgf("Error summarizing transcription %v", id)
			}
			s.summaries.finish(id, err)
		}()
	}
	return c.SendStatus(fiber.StatusAccepted)
}

func (s *Server) createSummary(id string) (err error) {
	defer func() {
		if r := recover(); r != nil {
			err = fmt.Errorf("internal error: %v", r)
		}
	}()
	s.summaries.model.Lock()
	defer s.summaries.model.Unlock()

	// Loaded only now: the job may have waited while names were still being changed.
	t := s.Db.GetTranscription(id)
	if t == nil {
		return fmt.Errorf("transcription %v no longer exists", id)
	}
	summary, err := summarize.Summarize(t)
	if err != nil {
		return err
	}
	return s.Db.UpdateSummary(id, summary)
}

const (
	maxActionItems      = 500
	maxActionItemLength = 2000
)

// handleUpdateActionItems replaces the action items after the user ticked, edited or
// removed some. The summary they belong to must still be the current one.
func (s *Server) handleUpdateActionItems(c *fiber.Ctx) error {
	id := c.Params("id")
	var body struct {
		SummaryID string              `json:"summaryId"`
		Items     []models.ActionItem `json:"items"`
	}
	if err := json.Unmarshal(c.Body(), &body); err != nil || body.Items == nil || len(body.Items) > maxActionItems {
		return fiber.NewError(fiber.StatusBadRequest, "Body must be {summaryId, items: [...]}")
	}
	for i := range body.Items {
		item := &body.Items[i]
		item.Task = strings.TrimSpace(item.Task)
		item.Owner = strings.TrimSpace(item.Owner)
		item.Due = strings.TrimSpace(item.Due)
		if item.Task == "" || len(item.Task)+len(item.Owner)+len(item.Due)+len(item.Quote) > maxActionItemLength {
			return fiber.NewError(fiber.StatusBadRequest, "Every item needs a task of reasonable length")
		}
	}
	t := s.Db.GetTranscription(id)
	if t == nil {
		return fiber.NewError(fiber.StatusNotFound, "Not found")
	}
	matched, err := s.Db.UpdateActionItems(id, body.SummaryID, body.Items)
	if err != nil {
		log.Error().Err(err).Msgf("Error updating action items of transcription %v", id)
		return fiber.NewError(fiber.StatusInternalServerError, "Internal server error")
	}
	if !matched {
		return fiber.NewError(fiber.StatusConflict, "The summary was replaced, reload and try again")
	}
	return c.SendStatus(fiber.StatusNoContent)
}
