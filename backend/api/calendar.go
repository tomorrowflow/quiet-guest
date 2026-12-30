package api

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/goccy/go-json"
	"github.com/gofiber/fiber/v2"
	"github.com/rs/zerolog/log"
	"go.mongodb.org/mongo-driver/bson/primitive"

	"codeberg.org/pluja/whishper/attendee"
	"codeberg.org/pluja/whishper/calendar"
	"codeberg.org/pluja/whishper/models"
)

const (
	calendarInterval  = time.Minute
	maxCalendarName   = 255 // characters of a category
	maxBotName        = 60
	joinSoon          = 30 * time.Second // Attendee refuses times in the past
	accessTokenMargin = 2 * time.Minute
)

// calendarJob is the state of the calendar check that is not kept in the database.
type calendarJob struct {
	// bots is held while bots are planned, cancelled or skipped.
	bots sync.Mutex
	wake chan struct{}

	sync.Mutex // guards everything below
	login      *calendar.Login
	stopLogin  context.CancelFunc
	err        string
	checkedAt  *time.Time
	categories []string
	unlinked   []calendarEntry // marked, but without a link to join
	access     calendar.Token  // of the refresh token in it
	expires    time.Time
}

// calendarEntry is a meeting in the calendar to which no bot is sent.
type calendarEntry struct {
	ID    string    `json:"id"`
	Title string    `json:"title"`
	Start time.Time `json:"start"`
}

func newCalendarJob() *calendarJob {
	return &calendarJob{wake: make(chan struct{}, 1), categories: []string{}, unlinked: []calendarEntry{}}
}

func (j *calendarJob) checkSoon() {
	select {
	case j.wake <- struct{}{}:
	default:
	}
}

func (j *calendarJob) withoutLink() []calendarEntry {
	j.Lock()
	defer j.Unlock()
	return j.unlinked
}

func (j *calendarJob) setError(err error) {
	j.Lock()
	defer j.Unlock()
	j.err = ""
	if err != nil {
		j.err = err.Error()
	}
}

func calendarAvailable() bool { return attendee.Enabled() && calendar.Enabled() }

func (s *Server) registerCalendarRoutes() {
	s.Router.Get("/api/calendar", s.handleGetCalendar)
	s.Router.Post("/api/calendar/login", s.handleCalendarLogin)
	s.Router.Delete("/api/calendar/login", s.handleCalendarLogout)
	s.Router.Put("/api/calendar/settings", s.handleCalendarSettings)
	s.Router.Post("/api/calendar/unskip", s.handleCalendarUnskip)
}

func calendarError(err error) error {
	log.Error().Err(err).Msg("Error handling the calendar")
	return fiber.NewError(fiber.StatusInternalServerError, "Internal server error")
}

func (s *Server) handleGetCalendar(c *fiber.Ctx) error {
	settings, err := s.Db.GetCalendarSettings()
	if err != nil {
		return calendarError(err)
	}
	if !calendarAvailable() {
		return c.JSON(fiber.Map{"available": false, "settings": settings})
	}
	sealed, err := s.Db.GetCalendarLogin()
	if err != nil {
		return calendarError(err)
	}
	j := s.calendar
	j.Lock()
	defer j.Unlock()
	state := fiber.Map{
		"available": true, "connected": sealed != "", "settings": settings, "error": j.err,
		"checkedAt": j.checkedAt, "categories": j.categories, "login": nil,
	}
	if j.login != nil {
		state["login"] = fiber.Map{"code": j.login.Code, "url": j.login.URL}
	}
	return c.JSON(state)
}

// handleCalendarLogin starts a sign-in. The user finishes it at Microsoft.
func (s *Server) handleCalendarLogin(c *fiber.Ctx) error {
	if !calendarAvailable() {
		return fiber.NewError(fiber.StatusServiceUnavailable, "The calendar is not configured")
	}
	if err := calendar.CheckKey(); err != nil {
		return fiber.NewError(fiber.StatusServiceUnavailable, err.Error())
	}
	login, err := calendar.StartLogin(context.Background())
	if err != nil {
		return fiber.NewError(fiber.StatusBadGateway, err.Error())
	}
	ctx, cancel := context.WithCancel(context.Background())
	j := s.calendar
	j.Lock()
	if j.stopLogin != nil {
		j.stopLogin()
	}
	j.login, j.stopLogin, j.err = login, cancel, ""
	j.Unlock()

	go func() {
		defer cancel()
		token, err := login.Wait(ctx)
		j.Lock()
		defer j.Unlock()
		if j.login != login { // replaced or cancelled
			return
		}
		j.login, j.stopLogin = nil, nil
		if err == nil {
			var sealed string
			if sealed, err = calendar.Seal(token.Refresh); err == nil {
				err = s.Db.SaveCalendarLogin(sealed)
			}
		}
		if err != nil {
			log.Error().Err(err).Msg("Error connecting the calendar")
			j.err = err.Error()
			return
		}
		j.checkSoon()
	}()
	return c.Status(fiber.StatusAccepted).JSON(fiber.Map{"code": login.Code, "url": login.URL})
}

// handleCalendarLogout removes the login and the bots that have not joined yet.
func (s *Server) handleCalendarLogout(c *fiber.Ctx) error {
	j := s.calendar
	j.Lock()
	if j.stopLogin != nil {
		j.stopLogin()
	}
	j.login, j.stopLogin = nil, nil
	j.Unlock()

	j.bots.Lock()
	defer j.bots.Unlock()
	bookings, meetings, err := s.calendarBookings()
	if err != nil {
		return calendarError(err)
	}
	for _, booking := range bookings {
		if m := meetings[booking.MeetingID]; m != nil && m.Phase == models.MeetingScheduled {
			if err := s.applyCalendarStep(calendar.Step{Action: calendar.Cancel, Booking: booking}, meetings); err != nil {
				return fiber.NewError(fiber.StatusBadGateway, err.Error())
			}
		}
	}
	if err := s.Db.DeleteCalendarLogin(); err != nil {
		return calendarError(err)
	}
	j.Lock()
	defer j.Unlock()
	j.err, j.checkedAt, j.categories, j.access = "", nil, []string{}, calendar.Token{}
	j.unlinked = []calendarEntry{}
	return c.SendStatus(fiber.StatusNoContent)
}

func (s *Server) handleCalendarSettings(c *fiber.Ctx) error {
	var settings models.CalendarSettings
	if err := json.Unmarshal(c.Body(), &settings); err != nil {
		return fiber.NewError(fiber.StatusBadRequest, "Bad request")
	}
	settings.Category = strings.TrimSpace(settings.Category)
	settings.BotName = strings.TrimSpace(settings.BotName)
	if settings.BotName == "" {
		settings.BotName = defaultBotName
	}
	if settings.ModelSize == "" || settings.Language == "" {
		return fiber.NewError(fiber.StatusBadRequest, "modelSize and language are required")
	}
	if len([]rune(settings.Category)) > maxCalendarName || len([]rune(settings.BotName)) > maxBotName {
		return fiber.NewError(fiber.StatusBadRequest, "The category or the name of the bot is too long")
	}
	if settings.Device != "cuda" {
		settings.Device = "cpu"
	}
	if err := s.Db.SaveCalendarSettings(settings); err != nil {
		return calendarError(err)
	}
	s.calendar.checkSoon()
	return c.JSON(settings)
}

// skippedMeetings returns the meetings that are not over yet and that the user cancelled
// in Whishper.
func (s *Server) skippedMeetings(meetings []*models.Meeting) ([]calendarEntry, error) {
	bookings, err := s.Db.GetCalendarBookings()
	if err != nil {
		return nil, err
	}
	listed := map[primitive.ObjectID]bool{} // for example while its bot is leaving
	for _, m := range meetings {
		listed[m.ID] = true
	}
	skipped := []calendarEntry{}
	for _, b := range bookings {
		if b.Skipped && b.End.After(time.Now()) && !listed[b.MeetingID] {
			skipped = append(skipped, calendarEntry{ID: b.EventID, Title: calendarTitle(b), Start: b.Start})
		}
	}
	sort.Slice(skipped, func(i, j int) bool { return skipped[i].Start.Before(skipped[j].Start) })
	return skipped, nil
}

// handleCalendarUnskip forgets that a meeting was skipped, so that the next check sends a
// bot to it again.
func (s *Server) handleCalendarUnskip(c *fiber.Ctx) error {
	var body struct {
		ID string `json:"id"`
	}
	if err := json.Unmarshal(c.Body(), &body); err != nil {
		return fiber.NewError(fiber.StatusBadRequest, "Bad request")
	}
	s.calendar.bots.Lock()
	defer s.calendar.bots.Unlock()
	bookings, err := s.Db.GetCalendarBookings()
	if err != nil {
		return calendarError(err)
	}
	for _, b := range bookings {
		if b.EventID == body.ID && b.Skipped {
			if err := s.Db.DeleteCalendarBooking(b.EventID); err != nil {
				return calendarError(err)
			}
			s.calendar.checkSoon()
			return c.SendStatus(fiber.StatusNoContent)
		}
	}
	return fiber.NewError(fiber.StatusNotFound, "Not found")
}

// WatchCalendar keeps the scheduled bots in line with the calendar.
func (s *Server) WatchCalendar() {
	if !calendarAvailable() {
		return
	}
	for {
		if err := s.checkCalendar(time.Now()); err != nil {
			log.Error().Err(err).Msg("Error checking the calendar")
		}
		select {
		case <-s.calendar.wake:
		case <-time.After(calendarInterval):
		}
	}
}

// checkCalendar shows its error to the user, and returns it.
func (s *Server) checkCalendar(now time.Time) error {
	sealed, err := s.Db.GetCalendarLogin()
	if err == nil && sealed == "" {
		return nil
	}
	if err == nil {
		err = s.syncCalendar(sealed, now)
	}
	s.calendar.setError(err)
	return err
}

func (s *Server) syncCalendar(sealed string, now time.Time) error {
	ctx := context.Background()
	access, sealed, err := s.calendarAccess(ctx, sealed, now)
	if err != nil {
		return err
	}
	events, err := calendar.Events(ctx, access, now, now.Add(calendar.Horizon))
	if err != nil {
		return err
	}

	j := s.calendar
	j.bots.Lock()
	defer j.bots.Unlock()
	// Disconnected, or connected to another account, while the calendar was being read?
	if current, err := s.Db.GetCalendarLogin(); err != nil || current != sealed {
		return err
	}
	settings, err := s.Db.GetCalendarSettings()
	if err != nil {
		return err
	}
	bookings, meetings, err := s.calendarBookings()
	if err != nil {
		return err
	}
	bots := map[string]calendar.BotState{}
	for _, booking := range bookings {
		if m := meetings[booking.MeetingID]; m != nil && m.Phase == models.MeetingScheduled {
			bots[booking.EventID] = calendar.BotScheduled
		} else if m != nil && m.Phase != models.MeetingFailed {
			bots[booking.EventID] = calendar.BotStarted
		}
	}
	// One meeting that fails must not keep the others from being recorded.
	var problems []error
	for _, step := range calendar.Plan(events, bookings, bots, settings, now) {
		if err := s.applyCalendarStep(step, meetings); err != nil {
			problems = append(problems, errors.New(calendarTitle(step.Booking)+": "+err.Error()))
		}
	}

	found := map[string]bool{}
	categories := []string{}
	for _, event := range events {
		for _, category := range event.Categories {
			if !found[category] {
				found[category] = true
				categories = append(categories, category)
			}
		}
	}
	sort.Strings(categories)
	unlinked := []calendarEntry{}
	if settings.Paused {
		events = nil
	}
	for _, event := range calendar.WithoutLink(events, settings.Category, now) {
		title := calendarTitle(models.CalendarBooking{Title: event.Title})
		unlinked = append(unlinked, calendarEntry{ID: event.ID, Title: title, Start: event.Start})
	}
	j.Lock()
	j.categories, j.unlinked, j.checkedAt = categories, unlinked, &now
	j.Unlock()
	return errors.Join(problems...)
}

// calendarAccess returns a valid access token, and the login as it is saved now.
func (s *Server) calendarAccess(ctx context.Context, sealed string, now time.Time) (string, string, error) {
	refresh, err := calendar.Open(sealed)
	if err != nil {
		return "", "", err
	}
	j := s.calendar
	j.Lock()
	access, valid := j.access.Access, j.access.Refresh == refresh && now.Before(j.expires)
	j.Unlock()
	if valid {
		return access, sealed, nil
	}
	token, err := calendar.Refresh(ctx, refresh)
	if err != nil {
		return "", "", err
	}
	if token.Refresh != refresh {
		renewed, err := calendar.Seal(token.Refresh)
		if err != nil {
			return "", "", err
		}
		if err := s.Db.ReplaceCalendarLogin(sealed, renewed); err != nil {
			return "", "", err
		}
		sealed = renewed
	}
	j.Lock()
	j.access, j.expires = *token, now.Add(time.Duration(token.ExpiresIn)*time.Second-accessTokenMargin)
	j.Unlock()
	return token.Access, sealed, nil
}

func (s *Server) calendarBookings() ([]models.CalendarBooking, map[primitive.ObjectID]*models.Meeting, error) {
	bookings, err := s.Db.GetCalendarBookings()
	if err != nil {
		return nil, nil, err
	}
	list, err := s.Db.GetMeetings()
	if err != nil {
		return nil, nil, err
	}
	meetings := map[primitive.ObjectID]*models.Meeting{}
	for _, m := range list {
		meetings[m.ID] = m
	}
	return bookings, meetings, nil
}

func calendarTitle(b models.CalendarBooking) string {
	if title := cleanTitle(b.Title); title != "" {
		return title
	}
	return "Meeting"
}

// calendarMeeting fills in what the booking says about the meeting.
func calendarMeeting(m *models.Meeting, b models.CalendarBooking) {
	start := b.Start
	m.Title, m.JoinAt = calendarTitle(b), &start
	m.Language, m.ModelSize, m.Device = b.Settings.Language, b.Settings.ModelSize, b.Settings.Device
	m.Calendar = models.CalendarMarked
	if b.Kept {
		m.Calendar = models.CalendarKept
	}
}

// applyCalendarStep needs calendar.bots to be held.
func (s *Server) applyCalendarStep(step calendar.Step, meetings map[primitive.ObjectID]*models.Meeting) error {
	b := step.Booking
	soon := time.Now().Add(joinSoon)
	switch step.Action {
	case calendar.Create:
		joinAt := &b.Start
		if b.Start.Before(soon) {
			joinAt = nil // right away
		}
		sum := sha256.Sum256([]byte(b.EventID + " " + b.Start.UTC().Format(time.RFC3339)))
		bot, err := attendee.CreateBot(b.URL, b.Settings.BotName, s.botPicture(), joinAt, "calendar-"+hex.EncodeToString(sum[:]))
		if err != nil {
			return err
		}
		for _, m := range meetings {
			if m.BotID == bot.ID {
				return errors.New("the previous bot has not left yet")
			}
		}
		phase, _ := bot.Phase()
		meeting := &models.Meeting{ID: primitive.NewObjectID(), BotID: bot.ID, Phase: phase}
		calendarMeeting(meeting, b)
		b.MeetingID = meeting.ID
		err = s.Db.NewMeeting(meeting)
		if err == nil {
			err = s.Db.SaveCalendarBooking(b)
		}
		if err != nil {
			// A bot nobody can see or stop must not stay in a meeting.
			if attendee.Cancel(bot.ID) != nil {
				attendee.Leave(bot.ID)
			}
			s.Db.DeleteMeeting(meeting.ID)
		}
		return err
	case calendar.Update:
		meeting := meetings[b.MeetingID]
		joinAt := b.Start
		if joinAt.Before(soon) {
			joinAt = soon
		}
		if err := attendee.UpdateBot(meeting.BotID, b.URL, b.Settings.BotName, joinAt); err != nil {
			return err
		}
		calendarMeeting(meeting, b)
		if err := s.Db.UpdateMeetingPlan(meeting); err != nil {
			return err
		}
		return s.Db.SaveCalendarBooking(b)
	case calendar.Cancel:
		if err := attendee.Cancel(meetings[b.MeetingID].BotID); err != nil && !errors.Is(err, attendee.ErrNotFound) {
			return err
		}
		if err := s.Db.DeleteMeeting(b.MeetingID); err != nil {
			return err
		}
		return s.Db.DeleteCalendarBooking(b.EventID)
	case calendar.Save:
		return s.Db.SaveCalendarBooking(b)
	case calendar.Forget:
		return s.Db.DeleteCalendarBooking(b.EventID)
	}
	return nil
}
