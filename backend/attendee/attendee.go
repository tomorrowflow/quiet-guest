// Package attendee talks to an Attendee server (https://github.com/attendee-labs/attendee),
// whose bots join online meetings and record them.
package attendee

import (
	"bytes"
	"context"
	_ "embed"
	"encoding/base64"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"sort"
	"strings"
	"time"

	"github.com/goccy/go-json"

	"codeberg.org/pluja/whishper/models"
)

const (
	requestTimeout  = 30 * time.Second
	downloadTimeout = 30 * time.Minute
)

// Attendee draws the picture of the bot on this many pixels; other formats get black bars.
const (
	PictureWidth  = 1280
	PictureHeight = 640
)

// StandardPicture is what the bot shows instead of a camera picture, unless the user chose
// another one.
//
//go:embed avatar.png
var StandardPicture []byte

func botImage(picture []byte) map[string]any {
	return map[string]any{"type": http.DetectContentType(picture), "data": base64.StdEncoding.EncodeToString(picture)}
}

// ErrNotFound is returned when the bot, or its recording, does not exist.
var ErrNotFound = errors.New("not found")

// Enabled reports whether an Attendee server is configured.
func Enabled() bool {
	return os.Getenv("ATTENDEE_URL") != "" && os.Getenv("ATTENDEE_API_KEY") != ""
}

type Bot struct {
	ID     string `json:"id"`
	State  string `json:"state"`
	Events []struct {
		Type    string    `json:"type"`
		SubType string    `json:"sub_type"`
		Time    time.Time `json:"created_at"`
	} `json:"events"`
}

// Phase translates the bot's state. Ended reports whether the bot is done, in which
// case there may be a recording even if it failed at some point.
func (b *Bot) Phase() (phase string, ended bool) {
	switch b.State {
	case "scheduled", "staged":
		return models.MeetingScheduled, false
	case "ready", "joining":
		return models.MeetingJoining, false
	case "waiting_room":
		return models.MeetingWaiting, false
	case "leaving", "post_processing":
		return models.MeetingFinishing, false
	case "ended", "fatal_error", "data_deleted":
		return models.MeetingFinishing, true
	}
	return models.MeetingRecording, false // the joined_* states and breakout rooms
}

// IsRecording reports whether the recording has started and the bot can speak.
func (b *Bot) IsRecording() bool { return b.State == "joined_recording" }

// IsPaused reports whether the bot is in the meeting without recording.
func (b *Bot) IsPaused() bool { return b.State == "joined_recording_paused" }

// FirstPause is when the recording was first paused and when it went on. Both are nil
// if it never was, and the second one if the meeting ended before.
func (b *Bot) FirstPause() (paused, resumed *time.Time) {
	for i := range b.Events {
		switch e := &b.Events[i]; {
		case e.Type == "recording_paused" && paused == nil:
			paused = &e.Time
		case e.Type == "recording_resumed" && paused != nil:
			return paused, &e.Time
		}
	}
	return paused, nil
}

// Reason is why the bot stopped, as reported by Attendee.
func (b *Bot) Reason() string {
	for i := len(b.Events) - 1; i >= 0; i-- {
		if b.Events[i].SubType != "" {
			return strings.ReplaceAll(b.Events[i].SubType, "_", " ")
		}
	}
	return ""
}

func call(method, path string, body, out any) error {
	var payload io.Reader
	if body != nil {
		data, err := json.Marshal(body)
		if err != nil {
			return err
		}
		payload = bytes.NewReader(data)
	}
	ctx, cancel := context.WithTimeout(context.Background(), requestTimeout)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, method, strings.TrimRight(os.Getenv("ATTENDEE_URL"), "/")+"/api/v1/bots"+path, payload)
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Token "+os.Getenv("ATTENDEE_API_KEY"))
	req.Header.Set("Content-Type", "application/json")
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		return fmt.Errorf("Attendee not reachable: %w", err)
	}
	defer res.Body.Close()
	data, err := io.ReadAll(res.Body)
	if err != nil {
		return err
	}
	if res.StatusCode == http.StatusNotFound {
		return ErrNotFound
	}
	if res.StatusCode >= 300 {
		if len(data) > 300 {
			data = data[:300]
		}
		return fmt.Errorf("Attendee answered %d: %s", res.StatusCode, data)
	}
	if out == nil {
		return nil
	}
	return json.Unmarshal(data, out)
}

// CreateBot sends a bot to a meeting, right away or at joinAt. It only records: the
// transcription is made here, so nothing is sent to a transcription provider.
//
// With a key there is never more than one active bot of that key: if there is one
// already, for example because an earlier answer got lost, that one is returned.
func CreateBot(meetingURL, name string, picture []byte, joinAt *time.Time, key string) (*Bot, error) {
	body := map[string]any{
		"meeting_url":            meetingURL,
		"bot_name":               name,
		"bot_image":              botImage(picture),
		"transcription_settings": map[string]any{"enabled": false},
		"recording_settings": map[string]any{
			"format": "mp3",
			"record_participant_speech_start_stop_events": true,
		},
	}
	if joinAt != nil {
		body["join_at"] = joinAt.UTC().Format(time.RFC3339)
	}
	if key != "" {
		body["deduplication_key"] = key
	}
	var bot Bot
	err := call(http.MethodPost, "", body, &bot)
	if err != nil && key != "" {
		if existing := activeBot(key); existing != nil {
			return existing, nil
		}
	}
	return &bot, err
}

func activeBot(key string) *Bot {
	var page struct {
		Results []Bot `json:"results"`
	}
	if call(http.MethodGet, "?deduplication_key="+url.QueryEscape(key), nil, &page) != nil {
		return nil
	}
	for i := range page.Results {
		if _, ended := page.Results[i].Phase(); !ended {
			return &page.Results[i]
		}
	}
	return nil
}

// UpdateBot changes a bot that is still scheduled. Attendee refuses it afterwards.
func UpdateBot(id, meetingURL, name string, joinAt time.Time) error {
	return call(http.MethodPatch, "/"+id, map[string]any{
		"meeting_url": meetingURL, "bot_name": name, "join_at": joinAt.UTC().Format(time.RFC3339),
	}, nil)
}

func GetBot(id string) (*Bot, error) {
	var bot Bot
	return &bot, call(http.MethodGet, "/"+id, nil, &bot)
}

// SetPicture changes the picture of a bot that is still scheduled.
func SetPicture(id string, picture []byte) error {
	return call(http.MethodPatch, "/"+id, map[string]any{"bot_image": botImage(picture)}, nil)
}

// Say plays an MP3 in the meeting.
func Say(id string, mp3 []byte) error {
	return call(http.MethodPost, "/"+id+"/output_audio", map[string]any{
		"type": "audio/mp3", "data": base64.StdEncoding.EncodeToString(mp3),
	}, nil)
}

// Write sends a message to everyone in the chat of the meeting.
func Write(id, text string) error {
	return call(http.MethodPost, "/"+id+"/send_chat_message", map[string]any{"to": "everyone", "message": text}, nil)
}

// Pause makes the bot record silence until Resume. It still hears and speaks.
func Pause(id string) error {
	return call(http.MethodPost, "/"+id+"/pause_recording", map[string]any{}, nil)
}

func Resume(id string) error {
	return call(http.MethodPost, "/"+id+"/resume_recording", map[string]any{}, nil)
}

// Leave makes the bot leave the meeting. What it recorded so far is kept.
func Leave(id string) error { return call(http.MethodPost, "/"+id+"/leave", map[string]any{}, nil) }

// Cancel removes a bot that has not joined yet.
func Cancel(id string) error { return call(http.MethodDelete, "/"+id, nil, nil) }

// DeleteData irreversibly removes the recording and participants from Attendee.
func DeleteData(id string) error {
	return call(http.MethodPost, "/"+id+"/delete_data", map[string]any{}, nil)
}

// Download writes the recording to path and returns when it started, in Unix
// milliseconds. It returns ErrNotFound when nothing was recorded.
func Download(id, path string) (int64, error) {
	var recording struct {
		URL   string `json:"url"`
		Start int64  `json:"start_timestamp_ms"`
	}
	if err := call(http.MethodGet, "/"+id+"/recording", nil, &recording); err != nil {
		return 0, err
	}
	ctx, cancel := context.WithTimeout(context.Background(), downloadTimeout)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, recording.URL, nil)
	if err != nil {
		return 0, err
	}
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		return 0, fmt.Errorf("downloading the recording: %w", err)
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return 0, fmt.Errorf("downloading the recording: status %d", res.StatusCode)
	}
	// Under another name until it is complete.
	partial := path + ".part"
	f, err := os.Create(partial)
	if err != nil {
		return 0, err
	}
	_, err = io.Copy(f, res.Body)
	if closeErr := f.Close(); err == nil {
		err = closeErr
	}
	if err == nil {
		err = os.Rename(partial, path)
	}
	if err != nil {
		os.Remove(partial)
		return 0, fmt.Errorf("downloading the recording: %w", err)
	}
	return recording.Start, nil
}

type event struct {
	Name string `json:"participant_name"`
	UUID string `json:"participant_uuid"`
	Type string `json:"event_type"`
	Time int64  `json:"timestamp_ms"`
}

// SpeechIntervals returns who spoke when, relative to the start of the recording.
func SpeechIntervals(id string, recordingStart int64) ([]models.SpeechInterval, error) {
	var events []event
	query := ""
	for {
		var page struct {
			Next    string  `json:"next"`
			Results []event `json:"results"`
		}
		if err := call(http.MethodGet, "/"+id+"/participant_events"+query, nil, &page); err != nil {
			return nil, err
		}
		events = append(events, page.Results...)
		if page.Next == "" {
			return intervals(events, recordingStart), nil
		}
		// Only the cursor is taken over, so the API key stays with the configured host.
		next, err := url.Parse(page.Next)
		if err != nil {
			return nil, err
		}
		if "?"+next.RawQuery == query {
			return nil, errors.New("Attendee returned the same page twice")
		}
		query = "?" + next.RawQuery
	}
}

func intervals(events []event, recordingStart int64) []models.SpeechInterval {
	sort.SliceStable(events, func(i, j int) bool { return events[i].Time < events[j].Time })
	seconds := func(ms int64) float64 { return float64(ms-recordingStart) / 1000 }
	var out []models.SpeechInterval
	add := func(e event, end int64) {
		if name := strings.TrimSpace(e.Name); name != "" && end > recordingStart && end > e.Time {
			out = append(out, models.SpeechInterval{Name: name, Start: seconds(e.Time), End: seconds(end)})
		}
	}
	speaking := map[string]event{}
	for _, e := range events {
		start, open := speaking[e.UUID]
		switch {
		case e.Type == "speech_start" && !open:
			speaking[e.UUID] = e
		case (e.Type == "speech_stop" || e.Type == "leave") && open:
			add(start, e.Time)
			delete(speaking, e.UUID)
		}
	}
	// Still speaking when the recording ended.
	for _, start := range speaking {
		add(start, events[len(events)-1].Time)
	}
	return out
}
