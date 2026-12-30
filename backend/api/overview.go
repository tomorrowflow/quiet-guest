package api

import (
	"io/fs"
	"os"
	"path/filepath"
	"time"

	"github.com/gofiber/fiber/v2"
	"github.com/rs/zerolog/log"

	"codeberg.org/pluja/whishper/attendee"
	"codeberg.org/pluja/whishper/models"
	"codeberg.org/pluja/whishper/summarize"
)

func (s *Server) registerOverviewRoutes() {
	s.Router.Get("/api/tasks", s.handleListTasks)
	s.Router.Get("/api/system", s.handleGetSystem)
}

// taskList is the action items of one recording. They are changed all at once, with
// PUT /api/transcriptions/:id/action-items.
type taskList struct {
	ID         string              `json:"id"`
	FileName   string              `json:"fileName"`
	RecordedAt *time.Time          `json:"recordedAt,omitempty"`
	SummaryID  string              `json:"summaryId"`
	Items      []models.ActionItem `json:"items"`
}

// handleListTasks returns the action items of all recordings that have some.
func (s *Server) handleListTasks(c *fiber.Ctx) error {
	lists := []taskList{}
	err := s.Db.EachSummary(func(t *models.Transcription) {
		if t.Summary != nil && len(t.Summary.ActionItems) > 0 {
			lists = append(lists, taskList{t.ID.Hex(), t.FileName, t.RecordedAt, t.Summary.ID, t.Summary.ActionItems})
		}
	})
	if err != nil {
		log.Error().Err(err).Msg("Error loading the tasks")
		return fiber.NewError(fiber.StatusInternalServerError, "Error loading the tasks")
	}
	return c.JSON(lists)
}

// handleGetSystem tells which optional parts are set up, and how much space the
// recordings take.
func (s *Server) handleGetSystem(c *fiber.Ctx) error {
	return c.JSON(fiber.Map{
		// Apps may send a recording again, see handlePostTranscription.
		"recordings": true,
		"meetings":   attendee.Enabled(), "summaries": summarize.Enabled(), "bytes": folderSize(os.Getenv("UPLOAD_DIR")),
		// For apps that record before anything was chosen in the settings.
		"device": os.Getenv("DEFAULT_DEVICE"), "model": os.Getenv("DEFAULT_MODEL"),
	})
}

// folderSize ignores what it cannot read, for example files deleted in the meantime.
func folderSize(dir string) int64 {
	var size int64
	if dir == "" {
		return 0
	}
	filepath.WalkDir(dir, func(_ string, entry fs.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		if info, err := entry.Info(); err == nil && info.Mode().IsRegular() {
			size += info.Size()
		}
		return nil
	})
	return size
}
