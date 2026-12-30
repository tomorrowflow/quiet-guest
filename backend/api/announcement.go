package api

import (
	"errors"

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

// announce makes the bot say and write that the meeting is recorded, if the user wants
// that. It is tried once: hearing it again and again would be worse than not at all.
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
	m.Announced = true
	if err := s.Db.UpdateMeetingPhase(m); err != nil {
		log.Error().Err(err).Msgf("Error saving meeting %v", m.ID.Hex())
		m.Announced = false
		return
	}
	if err := errors.Join(attendee.Say(m.BotID, mp3), attendee.Write(m.BotID, text)); err != nil {
		log.Error().Err(err).Msgf("Error announcing the recording of meeting %v", m.ID.Hex())
		m.Notice = models.NoticeNotAnnounced
	}
}
