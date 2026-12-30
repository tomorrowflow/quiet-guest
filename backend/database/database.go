package database

import (
	"go.mongodb.org/mongo-driver/bson/primitive"

	"codeberg.org/pluja/whishper/models"
)

type Db interface {
	NewTranscription(*models.Transcription) (*models.Transcription, error)
	UpdateTranscription(*models.Transcription) (*models.Transcription, error)
	UpdateSpeakerNames(string, map[string]string) (*models.Transcription, error)
	UpdateSegmentSpeakers(string, map[string]string) (*models.Transcription, error)
	UpdateSegmentTexts(string, []models.SegmentChange, string) (bool, error)
	UpdateSummary(string, *models.Summary) error
	UpdateActionItems(string, string, []models.ActionItem) (bool, error)
	NewMeeting(*models.Meeting) error
	GetMeeting(string) (*models.Meeting, error)
	GetMeetings() ([]*models.Meeting, error)
	UpdateMeetingPhase(*models.Meeting) error
	UpdateMeetingPlan(*models.Meeting) error
	DeleteMeeting(primitive.ObjectID) error
	GetMeetingSettings() (models.MeetingSettings, error)
	SaveMeetingSettings(models.MeetingSettings) error
	GetBotPicture() ([]byte, error)
	SaveBotPicture([]byte) error
	GetCalendarLogin() (string, error)
	SaveCalendarLogin(string) error
	ReplaceCalendarLogin(string, string) error
	DeleteCalendarLogin() error
	GetCalendarSettings() (models.CalendarSettings, error)
	SaveCalendarSettings(models.CalendarSettings) error
	GetCalendarBookings() ([]models.CalendarBooking, error)
	SaveCalendarBooking(models.CalendarBooking) error
	DeleteCalendarBooking(string) error
	SkipCalendarBooking(primitive.ObjectID) error
	GetGlossary() ([]models.GlossaryTerm, error)
	SaveGlossaryTerm(models.GlossaryTerm) error
	DeleteGlossaryTerm(primitive.ObjectID) error
	GetIgnoredWords() ([]string, error)
	IgnoreWord(string) error
	UnignoreWord(string) error
	GetVoiceSettings() (models.VoiceSettings, error)
	SaveVoiceSettings(models.VoiceSettings) error
	GetKnownVoices() ([]models.KnownVoice, error)
	SaveKnownVoice(models.KnownVoice) error
	DeleteKnownVoice(primitive.ObjectID) error
	UpdateVoices(string, map[string]models.Voice) error
	ForgetVoice(string) error
	ForgetAllVoices() error
	UpdateTermAdvice(string, []models.TermAdvice) error
	DeleteTranscription(string) error
	GetTranscription(string) *models.Transcription
	GetAllTranscriptions() []*models.Transcription
	EachTranscript(func(*models.Transcription)) error
	EachSummary(func(*models.Transcription)) error
	GetPendingTranscriptions() []*models.Transcription
	GetRunningTranscription() []*models.Transcription
}
