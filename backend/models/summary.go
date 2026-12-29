package models

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"regexp"
	"strconv"
	"strings"
)

// Summary is what the language model extracted from a transcription. Start values
// are the time in seconds where the point was said, or nil when it is unknown.
type Summary struct {
	// ID changes with every generation, so an edit made on an older summary can be
	// told apart from one made on the current summary.
	ID            string         `bson:"id" json:"id"`
	Overview      string         `bson:"overview" json:"overview"`
	Topics        []SummaryPoint `bson:"topics" json:"topics"`
	Decisions     []SummaryPoint `bson:"decisions" json:"decisions"`
	ActionItems   []ActionItem   `bson:"action_items" json:"actionItems"`
	OpenQuestions []SummaryPoint `bson:"open_questions" json:"openQuestions"`
	Model         string         `bson:"model" json:"model"`
	SourceHash    string         `bson:"source_hash" json:"-"`
	// Stale is computed on load: the text or the speakers changed since.
	Stale bool `bson:"-" json:"stale"`
}

type SummaryPoint struct {
	Title string   `bson:"title,omitempty" json:"title,omitempty"`
	Text  string   `bson:"text" json:"text"`
	Start *float64 `bson:"start,omitempty" json:"start,omitempty"`
}

type ActionItem struct {
	Task  string   `bson:"task" json:"task"`
	Owner string   `bson:"owner" json:"owner"`
	Due   string   `bson:"due" json:"due"`
	Done  bool     `bson:"done" json:"done"`
	Start *float64 `bson:"start,omitempty" json:"start,omitempty"`
	// Quote is the passage the task comes from; empty when the model's quote could
	// not be found in the transcript, i.e. the task should be checked.
	Quote string `bson:"quote" json:"quote"`
}

// Paragraph is a stretch of speech by one speaker.
type Paragraph struct {
	Speaker  string
	Text     string
	Segments []int // positions in Result.Segments
}

// maxParagraphBytes splits long monologues, so that they can be divided over
// several requests and a paragraph number still points somewhere useful.
const maxParagraphBytes = 1200

var speakerNumberPattern = regexp.MustCompile(`^SPEAKER_(\d+)$`)

// SpeakerName resolves a diarization label the way the frontend shows it.
func (t *Transcription) SpeakerName(label string) string {
	if name := strings.TrimSpace(t.SpeakerNames[label]); name != "" {
		return name
	}
	if match := speakerNumberPattern.FindStringSubmatch(label); match != nil {
		if n, err := strconv.Atoi(match[1]); err == nil {
			return fmt.Sprintf("Speaker %d", n+1)
		}
	}
	return label
}

// Paragraphs groups consecutive segments of the same speaker.
func (t *Transcription) Paragraphs() []Paragraph {
	var out []Paragraph
	for i, segment := range t.Result.Segments {
		text := strings.TrimSpace(segment.Text)
		if text == "" {
			continue
		}
		speaker := t.SpeakerName(segment.Speaker)
		if n := len(out); n > 0 && out[n-1].Speaker == speaker && len(out[n-1].Text)+len(text) < maxParagraphBytes {
			out[n-1].Text += " " + text
			out[n-1].Segments = append(out[n-1].Segments, i)
			continue
		}
		out = append(out, Paragraph{Speaker: speaker, Text: text, Segments: []int{i}})
	}
	return out
}

// SpeakersReady reports whether the transcription was diarized and every speaker
// was given a name. Only then can tasks be attributed to people.
func (t *Transcription) SpeakersReady() bool {
	diarized := false
	for _, segment := range t.Result.Segments {
		if segment.Speaker == "" {
			continue
		}
		diarized = true
		if strings.TrimSpace(t.SpeakerNames[segment.Speaker]) == "" {
			return false
		}
	}
	return diarized
}

// OpenTasks counts the action items that are not done yet.
func (s *Summary) OpenTasks() int {
	open := 0
	if s != nil {
		for _, item := range s.ActionItems {
			if !item.Done {
				open++
			}
		}
	}
	return open
}

// SummarySourceHash identifies the text and speaker names a summary is based on.
func (t *Transcription) SummarySourceHash() string {
	h := sha256.New()
	for _, p := range t.Paragraphs() {
		fmt.Fprintf(h, "%s\x00%s\x00", p.Speaker, p.Text)
	}
	return hex.EncodeToString(h.Sum(nil))
}
