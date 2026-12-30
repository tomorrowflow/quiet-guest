package api

import (
	"errors"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"time"
	"unicode"

	"github.com/goccy/go-json"
	"github.com/gofiber/fiber/v2"
	"github.com/rs/zerolog/log"
	"go.mongodb.org/mongo-driver/bson/primitive"
	"go.mongodb.org/mongo-driver/mongo"

	"codeberg.org/pluja/whishper/attendee"
	"codeberg.org/pluja/whishper/models"
)

const (
	meetingPollInterval = 10 * time.Second
	maxMeetingTitle     = 120
	defaultBotName      = "Quiet Guest (recording)"
)

func (s *Server) registerMeetingRoutes() {
	s.Router.Get("/api/meetings", s.handleListMeetings)
	s.Router.Post("/api/meetings", s.handleCreateMeeting)
	s.Router.Delete("/api/meetings/:id", s.handleStopMeeting)
}

func (s *Server) handleListMeetings(c *fiber.Ctx) error {
	meetings, err := s.Db.GetMeetings()
	if err != nil {
		log.Error().Err(err).Msg("Error loading meetings")
		return fiber.NewError(fiber.StatusInternalServerError, "Internal server error")
	}
	skipped, err := s.skippedMeetings(meetings)
	if err != nil {
		return calendarError(err)
	}
	return c.JSON(fiber.Map{
		"enabled": attendee.Enabled(), "meetings": meetings, "unlinked": s.calendar.withoutLink(), "skipped": skipped,
	})
}

// handleCreateMeeting sends a bot to an online meeting. The recording is transcribed
// with speaker detection once the meeting is over.
func (s *Server) handleCreateMeeting(c *fiber.Ctx) error {
	if !attendee.Enabled() {
		return fiber.NewError(fiber.StatusServiceUnavailable, "Attendee is not configured")
	}
	var body struct {
		URL       string     `json:"url"`
		Title     string     `json:"title"`
		BotName   string     `json:"botName"`
		JoinAt    *time.Time `json:"joinAt"`
		Language  string     `json:"language"`
		ModelSize string     `json:"modelSize"`
		Device    string     `json:"device"`
	}
	if err := json.Unmarshal(c.Body(), &body); err != nil {
		return fiber.NewError(fiber.StatusBadRequest, "Bad request")
	}
	link, err := url.Parse(strings.TrimSpace(body.URL))
	if err != nil || link.Scheme != "https" || link.Host == "" {
		return fiber.NewError(fiber.StatusBadRequest, "The meeting link must start with https://")
	}
	if body.ModelSize == "" || body.Language == "" {
		return fiber.NewError(fiber.StatusBadRequest, "modelSize and language are required")
	}
	if body.Device != "cuda" {
		body.Device = "cpu"
	}
	name := strings.TrimSpace(body.BotName)
	if name == "" {
		name = defaultBotName
	}
	title := cleanTitle(body.Title)
	if title == "" {
		title = "Meeting"
	}

	bot, err := attendee.CreateBot(link.String(), name, s.botPicture(), body.JoinAt, "")
	if err != nil {
		log.Error().Err(err).Msg("Error creating meeting bot")
		return fiber.NewError(fiber.StatusBadGateway, err.Error())
	}
	phase, _ := bot.Phase()
	meeting := &models.Meeting{
		ID: primitive.NewObjectID(), BotID: bot.ID, Title: title, JoinAt: body.JoinAt, Phase: phase,
		Language: body.Language, ModelSize: body.ModelSize, Device: body.Device,
	}
	if err := s.Db.NewMeeting(meeting); err != nil {
		log.Error().Err(err).Msgf("Error saving the meeting of bot %v", bot.ID)
		// A bot nobody can see or stop must not stay in a meeting.
		if attendee.Leave(bot.ID) != nil {
			attendee.Cancel(bot.ID)
		}
		return fiber.NewError(fiber.StatusInternalServerError, "Internal server error")
	}
	return c.Status(fiber.StatusCreated).JSON(meeting)
}

// cleanTitle makes a title usable as a file name and in the URL of the recording.
func cleanTitle(title string) string {
	title = strings.Map(func(r rune) rune {
		if unicode.IsControl(r) || strings.ContainsRune(`/\:*?"<>|%#`, r) {
			return ' '
		}
		return r
	}, title)
	title = strings.Trim(strings.Join(strings.Fields(title), " "), ".")
	if runes := []rune(title); len(runes) > maxMeetingTitle {
		title = string(runes[:maxMeetingTitle])
	}
	return title
}

// handleStopMeeting cancels a scheduled bot, clears a failed meeting, or makes the bot
// leave. In the last case the meeting stays listed until its recording is imported. The
// calendar does not send a bot again, unless the previous one failed.
func (s *Server) handleStopMeeting(c *fiber.Ctx) error {
	s.calendar.bots.Lock()
	defer s.calendar.bots.Unlock()
	id := c.Params("id")
	meeting, err := s.Db.GetMeeting(id)
	if err != nil {
		return fiber.NewError(fiber.StatusNotFound, "Not found")
	}
	switch meeting.Phase {
	case models.MeetingFailed:
	case models.MeetingScheduled:
		if err := attendee.Cancel(meeting.BotID); err != nil && !errors.Is(err, attendee.ErrNotFound) {
			return fiber.NewError(fiber.StatusBadGateway, err.Error())
		}
	default:
		if err := attendee.Leave(meeting.BotID); err != nil {
			return fiber.NewError(fiber.StatusBadGateway, err.Error())
		}
		if err := s.Db.SkipCalendarBooking(meeting.ID); err != nil {
			return calendarError(err)
		}
		return c.SendStatus(fiber.StatusAccepted)
	}
	if meeting.Phase == models.MeetingScheduled {
		if err := s.Db.SkipCalendarBooking(meeting.ID); err != nil {
			return calendarError(err)
		}
	}
	if err := s.Db.DeleteMeeting(meeting.ID); err != nil {
		return fiber.NewError(fiber.StatusInternalServerError, "Internal server error")
	}
	return c.SendStatus(fiber.StatusNoContent)
}

// WatchMeetings follows the bots and imports their recordings. The meetings are kept in
// the database, so it picks up again after a restart.
func (s *Server) WatchMeetings() {
	if !attendee.Enabled() {
		return
	}
	for ; ; time.Sleep(meetingPollInterval) {
		meetings, err := s.Db.GetMeetings()
		if err != nil {
			log.Error().Err(err).Msg("Error loading meetings")
			continue
		}
		for _, meeting := range meetings {
			if meeting.Phase != models.MeetingFailed {
				s.updateMeeting(meeting)
			}
		}
	}
}

func (s *Server) updateMeeting(m *models.Meeting) {
	before := *m
	done := false
	bot, err := attendee.GetBot(m.BotID)
	if err == nil {
		var ended bool
		m.Phase, ended = bot.Phase()
		m.Error = ""
		if bot.IsRecording() && !m.Announced {
			s.announce(m)
		}
		if ended {
			err = s.importMeeting(m)
			done = err == nil
			if errors.Is(err, attendee.ErrNotFound) {
				m.Phase = models.MeetingFailed
				m.Error = "No recording. " + bot.Reason()
				err = nil
			}
		}
	} else if errors.Is(err, attendee.ErrNotFound) {
		m.Phase = models.MeetingFailed
		m.Error = "The bot no longer exists."
		err = nil
	}
	if err != nil {
		// Possibly temporary, so it is shown and tried again.
		log.Error().Err(err).Msgf("Error updating meeting %v", m.ID.Hex())
		m.Error = err.Error()
	}
	if done {
		err = s.Db.DeleteMeeting(m.ID)
	} else if m.Phase != before.Phase || m.Error != before.Error || m.Notice != before.Notice {
		err = s.Db.UpdateMeetingPhase(m)
	} else {
		return
	}
	if err != nil {
		log.Error().Err(err).Msgf("Error saving meeting %v", m.ID.Hex())
	}
}

// importMeeting turns the recording of a finished meeting into a transcription.
func (s *Server) importMeeting(m *models.Meeting) error {
	if s.Db.GetTranscription(m.ID.Hex()) == nil {
		filename := m.ID.Timestamp().Format("2006_01_02-150405000") + models.FileNameSeparator + m.Title + ".mp3"
		path := filepath.Join(os.Getenv("UPLOAD_DIR"), filename)
		start, err := attendee.Download(m.BotID, path)
		if err != nil {
			return err
		}
		speech, err := attendee.SpeechIntervals(m.BotID, start)
		if err != nil {
			os.Remove(path)
			return err
		}

		recordedAt := m.ID.Timestamp()
		if start > 0 {
			recordedAt = time.UnixMilli(start)
		} else if m.JoinAt != nil {
			recordedAt = *m.JoinAt
		}

		// The same settings the form for new transcriptions starts with.
		vadThreshold := 0.2
		t, err := s.Db.NewTranscription(&models.Transcription{
			ID: m.ID, Status: models.TranscriptionStatusPending, Task: "transcribe", FileName: filename,
			Language: m.Language, ModelSize: m.ModelSize, Device: m.Device, BeamSize: 5,
			VadFilter: true, VadThreshold: &vadThreshold, Diarize: true, SpeechIntervals: speech,
			RecordedAt: &recordedAt,
		})
		if err != nil && !mongo.IsDuplicateKeyError(err) {
			os.Remove(path)
			return fmt.Errorf("saving the transcription: %w", err)
		}
		if err == nil {
			s.BroadcastTranscription(t)
			s.NewTranscriptionCh <- true
		}
	}
	// The recording is here now; don't keep a second copy of the conversation.
	if err := attendee.DeleteData(m.BotID); err != nil {
		log.Warn().Err(err).Msgf("Recording of bot %v was imported but not deleted from Attendee", m.BotID)
	}
	return nil
}
