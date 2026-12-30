package models

import (
	"fmt"
	"os"
	"time"

	"github.com/rs/zerolog/log"
	ltr "github.com/snakesel/libretranslate"
	"go.mongodb.org/mongo-driver/bson/primitive"
)

type Transcription struct {
	ID                      primitive.ObjectID `bson:"_id,omitempty" json:"id"`
	Status                  int                `bson:"status" json:"status"`
	Language                string             `bson:"language" json:"language"`
	ModelSize               string             `bson:"modelSize" json:"modelSize"`
	Task                    string             `bson:"task" json:"task"`
	Device                  string             `bson:"device" json:"device"`
	FileName                string             `bson:"fileName" json:"fileName"`
	SourceUrl               string             `bson:"sourceUrl" json:"sourceUrl"`
	BeamSize                int                `bson:"beam_size" json:"beam_size"`
	InitialPrompt           string             `bson:"initial_prompt" json:"initial_prompt"`
	Hotwords                []string           `bson:"hotwords" json:"hotwords"`
	VadFilter               bool               `bson:"vad_filter" json:"vad_filter"`
	VadThreshold            *float64           `bson:"vad_threshold,omitempty" json:"vad_threshold,omitempty"`
	VadMinSpeechDurationMS  *int               `bson:"vad_min_speech_duration_ms,omitempty" json:"vad_min_speech_duration_ms,omitempty"`
	VadMinSilenceDurationMS *int               `bson:"vad_min_silence_duration_ms,omitempty" json:"vad_min_silence_duration_ms,omitempty"`
	Diarize                 bool               `bson:"diarize" json:"diarize"`
	MinSpeakers             *int               `bson:"min_speakers,omitempty" json:"min_speakers,omitempty"`
	MaxSpeakers             *int               `bson:"max_speakers,omitempty" json:"max_speakers,omitempty"`
	Result                  WhisperResult      `bson:"result" json:"result"`
	Translations            []Translation      `bson:"translations" json:"translations"`
	// Display names chosen by the user for diarization labels ("SPEAKER_00" -> "Alice").
	// Segments keep their raw labels; the names are applied when rendering and exporting.
	SpeakerNames            map[string]string  `bson:"speaker_names,omitempty" json:"speakerNames,omitempty"`
	Summary                 *Summary           `bson:"summary,omitempty" json:"summary,omitempty"`
	// What the language model said about unusual words, see TermSuggestion.
	TermAdvice              []TermAdvice       `bson:"term_advice,omitempty" json:"-"`
	// Set for recorded meetings: who the meeting platform saw speaking, and the names
	// this suggests for the diarized speakers. The latter is computed on load.
	SpeechIntervals         []SpeechInterval   `bson:"speech_intervals,omitempty" json:"-"`
	SuggestedNames          map[string]string  `bson:"-" json:"suggestedNames,omitempty"`
	// The fingerprints of the diarized speakers, if voices are to be recognized. They have
	// their own update. VoiceNames is computed on load: the known person each speaker
	// sounds like, also if the name is not suggested because it fits another one better.
	Voices                  map[string]Voice   `bson:"voices,omitempty" json:"-"`
	VoiceNames              map[string]string  `bson:"-" json:"voiceNames,omitempty"`
	// When the recording of a meeting started; nil for uploads.
	RecordedAt              *time.Time         `bson:"recorded_at,omitempty" json:"recordedAt,omitempty"`
	WordsCount              int                `bson:"words_count,omitempty" json:"words_count,omitempty"`
	Progress                float64            `bson:"progress,omitempty" json:"progress,omitempty"`
	DownloadingModel        bool               `bson:"downloading_model,omitempty" json:"downloadingModel,omitempty"`
	Diarizing               bool               `bson:"-" json:"diarizing,omitempty"`
}

type TranscriptionListItem struct {
	ID                      string                `json:"id"`
	Status                  int                   `json:"status"`
	Language                string                `json:"language"`
	ModelSize               string                `json:"modelSize"`
	Task                    string                `json:"task"`
	Device                  string                `json:"device"`
	FileName                string                `json:"fileName"`
	SourceUrl               string                `json:"sourceUrl"`
	BeamSize                int                   `json:"beam_size"`
	InitialPrompt           string                `json:"initial_prompt"`
	Hotwords                []string              `json:"hotwords"`
	VadFilter               bool                  `json:"vad_filter"`
	VadThreshold            *float64              `json:"vad_threshold,omitempty"`
	VadMinSpeechDurationMS  *int                  `json:"vad_min_speech_duration_ms,omitempty"`
	VadMinSilenceDurationMS *int                  `json:"vad_min_silence_duration_ms,omitempty"`
	Duration                float64               `json:"duration"`
	WordsCount              int                   `json:"words_count"`
	Diarize                 bool                  `json:"diarize,omitempty"`
	Progress                float64               `json:"progress,omitempty"`
	DownloadingModel        bool                  `json:"downloadingModel,omitempty"`
	Diarizing               bool                  `json:"diarizing,omitempty"`
	Translations            []TranslationListItem `json:"translations"`
	Meeting                 bool                  `json:"meeting"` // recorded in a meeting, not uploaded
	RecordedAt              *time.Time            `json:"recordedAt,omitempty"`
	NeedsNames              bool                  `json:"needsNames"` // voices were told apart, but not all have a name
	Overview                string                `json:"overview"`   // of the summary, empty without one
	OpenTasks               int                   `json:"openTasks"`
}

type TranslationListItem struct {
	SourceLanguage string `json:"sourceLanguage"`
	TargetLanguage string `json:"targetLanguage"`
	Status         int    `json:"translationStatus"`
}

func (t *Transcription) Translate(target string) error {
	for _, translation := range t.Translations {
		if translation.TargetLanguage == target {
			log.Debug().Msgf("Translation for %v already exists!", target)
			return fmt.Errorf("translation for %v already exists", target)
		}
	}

	translate := ltr.New(ltr.Config{
		Url: fmt.Sprintf("http://%v", os.Getenv("TRANSLATION_ENDPOINT")),
	})

	var translation Translation
	translation.SourceLanguage = t.Language
	translation.TargetLanguage = target

	trtext, err := translate.Translate(t.Result.Text, translation.SourceLanguage, translation.TargetLanguage)
	if err != nil {
		log.Debug().Err(err).Msgf("Error translating text...")
		return err
	}
	translatedText := trtext

	translatedSegments := make([]Segment, len(t.Result.Segments))
	copy(translatedSegments, t.Result.Segments)
	for i, seg := range t.Result.Segments {
		trtext, err := translate.Translate(seg.Text, translation.SourceLanguage, translation.TargetLanguage)
		if err != nil {
			log.Debug().Err(err).Msgf("Error translating segment text...")
			return err
		}
		translatedSegments[i].Text = trtext
		// Word-level data is lost, since we can't make sure that words will be in the same order and number as the final translation.
		// For example, if we translate "The big home" to Spanish, we could get "La casa grande", thus words changed order.
		translatedSegments[i].Words = []Word{}
		translatedSegments[i].Corrections = nil
	}

	translation.Result.Text = translatedText
	translation.Result.Segments = translatedSegments
	translation.Result.Language = translation.TargetLanguage
	t.Translations = append(t.Translations, translation)
	return nil
}
