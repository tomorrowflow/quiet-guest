package api

import (
	"bytes"
	"fmt"
	"image"
	_ "image/jpeg"
	_ "image/png"
	"net/http"

	"github.com/gofiber/fiber/v2"
	"github.com/rs/zerolog/log"

	"codeberg.org/pluja/whishper/attendee"
	"codeberg.org/pluja/whishper/models"
)

const maxPicture = 5 << 20 // bytes

// The path is not below /api/meetings, where it would look like the ID of a meeting.
func (s *Server) registerPictureRoutes() {
	s.Router.Get("/api/meeting-picture", s.handleGetPicture)
	s.Router.Put("/api/meeting-picture", s.handleSavePicture)
	s.Router.Delete("/api/meeting-picture", s.handleDeletePicture)
}

// botPicture is what the bots show. The standard one is better than no recording.
func (s *Server) botPicture() []byte {
	picture, err := s.Db.GetBotPicture()
	if err != nil {
		log.Error().Err(err).Msg("Error loading the picture of the bot")
	}
	if len(picture) == 0 {
		return attendee.StandardPicture
	}
	return picture
}

func (s *Server) handleGetPicture(c *fiber.Ctx) error {
	picture := s.botPicture()
	c.Set(fiber.HeaderContentType, http.DetectContentType(picture))
	c.Set(fiber.HeaderCacheControl, "no-cache")
	return c.Send(picture)
}

// handleSavePicture takes a PNG or JPEG that already has the right size: the browser knows
// more formats, and how to turn photos the right way up.
func (s *Server) handleSavePicture(c *fiber.Ctx) error {
	if len(c.Body()) > maxPicture {
		return fiber.NewError(fiber.StatusRequestEntityTooLarge, "The picture is too large")
	}
	picture := bytes.Clone(c.Body()) // the original is reused for the next request
	size, _, err := image.DecodeConfig(bytes.NewReader(picture))
	if err != nil {
		return fiber.NewError(fiber.StatusBadRequest, "This is not a PNG or JPEG")
	}
	if size.Width != attendee.PictureWidth || size.Height != attendee.PictureHeight {
		return fiber.NewError(fiber.StatusBadRequest,
			fmt.Sprintf("The picture must have %dx%d pixels", attendee.PictureWidth, attendee.PictureHeight))
	}
	if _, _, err := image.Decode(bytes.NewReader(picture)); err != nil {
		return fiber.NewError(fiber.StatusBadRequest, "The picture is damaged")
	}
	return s.changePicture(c, picture)
}

func (s *Server) handleDeletePicture(c *fiber.Ctx) error { return s.changePicture(c, nil) }

// changePicture also gives the new picture to the bots that are waiting for their meeting.
func (s *Server) changePicture(c *fiber.Ctx, picture []byte) error {
	s.calendar.bots.Lock()
	defer s.calendar.bots.Unlock()
	if err := s.Db.SaveBotPicture(picture); err != nil {
		log.Error().Err(err).Msg("Error saving the picture of the bot")
		return fiber.NewError(fiber.StatusInternalServerError, "Internal server error")
	}
	if len(picture) == 0 {
		picture = attendee.StandardPicture
	}
	meetings, err := s.Db.GetMeetings()
	if err != nil {
		log.Error().Err(err).Msg("Error loading the meetings")
	}
	for _, m := range meetings {
		if m.Phase != models.MeetingScheduled {
			continue
		}
		// It may be joining right now. Then it keeps the picture it has.
		if err := attendee.SetPicture(m.BotID, picture); err != nil {
			log.Warn().Err(err).Msgf("Meeting %v keeps the previous picture", m.ID.Hex())
		}
	}
	return c.SendStatus(fiber.StatusNoContent)
}
