package api

import (
	"cmp"
	"slices"
	"strings"
	"time"

	"github.com/goccy/go-json"
	"github.com/gofiber/fiber/v2"
	"github.com/rs/zerolog/log"
	"go.mongodb.org/mongo-driver/bson/primitive"

	"codeberg.org/pluja/whishper/models"
	"codeberg.org/pluja/whishper/voices"
)

func (s *Server) registerVoiceRoutes() {
	s.Router.Get("/api/voices", s.handleGetVoices)
	s.Router.Put("/api/voices/settings", s.handleSaveVoiceSettings)
	s.Router.Delete("/api/voices", s.handleDeleteAllVoices)
	s.Router.Delete("/api/voices/:id", s.handleDeleteVoice)
}

func voiceError(err error, doing string) error {
	log.Error().Err(err).Msgf("Error %v", doing)
	return fiber.NewError(fiber.StatusInternalServerError, "Internal server error")
}

// knownVoice is a models.KnownVoice without the fingerprints, which nobody needs to see.
type knownVoice struct {
	ID         string    `json:"id"`
	Name       string    `json:"name"`
	Recordings int       `json:"recordings"`
	UpdatedAt  time.Time `json:"updatedAt"`
}

func (s *Server) handleGetVoices(c *fiber.Ctx) error {
	settings, err := s.Db.GetVoiceSettings()
	if err != nil {
		return voiceError(err, "loading the voice settings")
	}
	known, err := s.Db.GetKnownVoices()
	if err != nil {
		return voiceError(err, "loading the known voices")
	}
	list := []knownVoice{}
	for _, voice := range known {
		recordings := map[primitive.ObjectID]bool{}
		for _, sample := range voice.Samples {
			recordings[sample.TranscriptionID] = true
		}
		list = append(list, knownVoice{voice.ID.Hex(), voice.Name, len(recordings), voice.UpdatedAt})
	}
	slices.SortFunc(list, func(a, b knownVoice) int {
		return cmp.Or(strings.Compare(strings.ToLower(a.Name), strings.ToLower(b.Name)), strings.Compare(a.ID, b.ID))
	})
	return c.JSON(fiber.Map{"enabled": settings.Enabled, "voices": list})
}

func (s *Server) handleSaveVoiceSettings(c *fiber.Ctx) error {
	var settings models.VoiceSettings
	if err := json.Unmarshal(c.Body(), &settings); err != nil {
		return fiber.NewError(fiber.StatusBadRequest, "Bad request")
	}
	if err := s.Db.SaveVoiceSettings(settings); err != nil {
		return voiceError(err, "saving the voice settings")
	}
	return s.handleGetVoices(c)
}

// handleDeleteVoice forgets a person, also in the recordings they were named in.
func (s *Server) handleDeleteVoice(c *fiber.Ctx) error {
	s.voices.Lock()
	defer s.voices.Unlock()
	known, err := s.Db.GetKnownVoices()
	if err != nil {
		return voiceError(err, "loading the known voices")
	}
	i := slices.IndexFunc(known, func(v models.KnownVoice) bool { return v.ID.Hex() == c.Params("id") })
	if i < 0 {
		return fiber.NewError(fiber.StatusNotFound, "Not found")
	}
	if err := s.Db.ForgetVoice(known[i].Name); err != nil {
		return voiceError(err, "removing a voice from the transcriptions")
	}
	if err := s.Db.DeleteKnownVoice(known[i].ID); err != nil {
		return voiceError(err, "deleting a known voice")
	}
	return s.handleGetVoices(c)
}

func (s *Server) handleDeleteAllVoices(c *fiber.Ctx) error {
	s.voices.Lock()
	defer s.voices.Unlock()
	if err := s.Db.ForgetAllVoices(); err != nil {
		return voiceError(err, "deleting all voices")
	}
	return s.handleGetVoices(c)
}

// learnVoices remembers the voices the user gave a name in this transcription, if they
// want that. The names are saved already, so a failure is only logged.
func (s *Server) learnVoices(t *models.Transcription) {
	if len(t.Voices) == 0 {
		return
	}
	s.voices.Lock()
	defer s.voices.Unlock()
	settings, err := s.Db.GetVoiceSettings()
	if err != nil {
		log.Error().Err(err).Msg("Error loading the voice settings")
		return
	}
	if !settings.Enabled {
		return
	}
	known, err := s.Db.GetKnownVoices()
	if err != nil {
		log.Error().Err(err).Msg("Error loading the known voices")
		return
	}
	save, remove := voices.Learn(t, known)
	for _, voice := range save {
		if err := s.Db.SaveKnownVoice(voice); err != nil {
			log.Error().Err(err).Msg("Error saving a known voice")
		}
	}
	for _, id := range remove {
		if err := s.Db.DeleteKnownVoice(id); err != nil {
			log.Error().Err(err).Msg("Error deleting a known voice")
		}
	}
}
