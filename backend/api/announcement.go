package api

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"strconv"
	"time"

	"github.com/goccy/go-json"
	"github.com/gofiber/fiber/v2"
	"github.com/rs/zerolog/log"

	"codeberg.org/pluja/whishper/announcement"
	"codeberg.org/pluja/whishper/attendee"
	"codeberg.org/pluja/whishper/models"
)

func (s *Server) registerAnnouncementRoutes() {
	s.Router.Get("/api/meetings/settings", s.handleGetMeetingSettings)
	s.Router.Put("/api/meetings/settings", s.handleSaveMeetingSettings)
	s.Router.Get("/api/announcements/:language", s.handleGetAnnouncement)
}

func (s *Server) handleGetMeetingSettings(c *fiber.Ctx) error {
	settings, err := s.Db.GetMeetingSettings()
	if err != nil {
		log.Error().Err(err).Msg("Error loading the meeting settings")
		return fiber.NewError(fiber.StatusInternalServerError, "Internal server error")
	}
	picture, err := s.Db.GetBotPicture()
	if err != nil {
		log.Error().Err(err).Msg("Error loading the picture of the bot")
	}
	return c.JSON(fiber.Map{
		"enabled": attendee.Enabled(), "settings": settings, "announcements": announcement.All,
		"ownPicture": len(picture) > 0,
	})
}

func (s *Server) handleSaveMeetingSettings(c *fiber.Ctx) error {
	var settings models.MeetingSettings
	if err := json.Unmarshal(c.Body(), &settings); err != nil {
		return fiber.NewError(fiber.StatusBadRequest, "Bad request")
	}
	if _, _, found := announcement.Get(settings.Announcement); !found && settings.Announcement != "" {
		return fiber.NewError(fiber.StatusBadRequest, "There is no announcement in this language")
	}
	if err := s.Db.SaveMeetingSettings(settings); err != nil {
		log.Error().Err(err).Msg("Error saving the meeting settings")
		return fiber.NewError(fiber.StatusInternalServerError, "Internal server error")
	}
	return c.JSON(settings)
}

func (s *Server) handleGetAnnouncement(c *fiber.Ctx) error {
	_, mp3, found := announcement.Get(c.Params("language"))
	if !found {
		return fiber.NewError(fiber.StatusNotFound, "Not found")
	}
	c.Set(fiber.HeaderContentType, "audio/mpeg")
	return c.Send(mp3)
}

// Until the bot has unmuted itself and starts to speak.
const announcementDelay = 3 * time.Second

// announce makes the bot say and write that the meeting is recorded, if the user wants
// that. It is tried once: hearing it again and again would be worse than not at all.
//
// Attendee starts recording by itself, so that is paused until the announcement is over.
func (s *Server) announce(m *models.Meeting) {
	settings, err := s.Db.GetMeetingSettings()
	if err != nil {
		log.Error().Err(err).Msg("Error loading the meeting settings")
		return // the next check tries again
	}
	text, mp3, found := announcement.Get(settings.Announcement)
	if !found {
		return
	}
	// Saved before pausing, so that it always goes on, even after a restart.
	from := time.Now().Add(announcementDelay + announcement.Length(mp3))
	m.Announced, m.RecordFrom = true, &from
	if err := s.Db.UpdateMeetingPhase(m); err != nil {
		log.Error().Err(err).Msgf("Error saving meeting %v", m.ID.Hex())
		m.Announced, m.RecordFrom = false, nil
		return
	}
	if err := attendee.Pause(m.BotID); err != nil {
		log.Warn().Err(err).Msgf("Meeting %v is recorded during the announcement", m.ID.Hex())
	}
	from = time.Now().Add(announcementDelay + announcement.Length(mp3))
	said := attendee.Say(m.BotID, mp3)
	if said != nil {
		from = time.Now() // nothing to wait for
	}
	if err := errors.Join(said, attendee.Write(m.BotID, text)); err != nil {
		log.Error().Err(err).Msgf("Error announcing the recording of meeting %v", m.ID.Hex())
		m.Notice = models.NoticeNotAnnounced
	}
	if err := s.Db.UpdateMeetingPhase(m); err != nil {
		log.Error().Err(err).Msgf("Error saving meeting %v", m.ID.Hex())
	}
}

// startAfterAnnouncement is tried with every check until the bot records again.
func (s *Server) startAfterAnnouncement(m *models.Meeting) {
	if m.RecordFrom == nil || time.Now().Before(*m.RecordFrom) {
		return
	}
	if err := attendee.Resume(m.BotID); err != nil {
		log.Error().Err(err).Msgf("Error starting the recording of meeting %v", m.ID.Hex())
	}
}

// cutRecording removes the first seconds of an MP3.
func cutRecording(path string, seconds float64) error {
	cut := path + ".cut.mp3"
	out, err := exec.Command("ffmpeg", "-v", "error", "-y", "-ss", strconv.FormatFloat(seconds, 'f', 3, 64),
		"-i", "file:"+path, "-c", "copy", "file:"+cut).CombinedOutput()
	if err == nil {
		err = os.Rename(cut, path)
	}
	if err != nil {
		os.Remove(cut)
		return fmt.Errorf("cutting the recording: %w: %s", err, out)
	}
	return nil
}
