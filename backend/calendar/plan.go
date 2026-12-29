package calendar

import (
	"sort"
	"strings"
	"time"

	"codeberg.org/pluja/whishper/models"
)

const (
	// Horizon is how far ahead bots are scheduled.
	Horizon = 7 * 24 * time.Hour
	// Attendee no longer starts a bot five minutes after its time, for example because
	// the computer was asleep. After this long it has to be told again.
	overdue = 6 * time.Minute
)

// BotState is what became of the bot of a booking.
type BotState int

const (
	BotGone      BotState = iota // imported, cancelled, removed or failed
	BotScheduled                 // can still be changed
	BotStarted                   // joining or recording
)

type Action int

const (
	Create Action = iota // send a bot, then save the booking
	Update               // change the scheduled bot, then save the booking
	Cancel               // remove the scheduled bot, then the booking
	Save                 // only save the booking
	Forget               // only remove the booking
)

type Step struct {
	Action  Action
	Booking models.CalendarBooking
}

func marked(event Event, category string) bool {
	category = strings.TrimSpace(category)
	for _, c := range event.Categories {
		if category != "" && strings.EqualFold(strings.TrimSpace(c), category) {
			return true
		}
	}
	return false
}

// WithoutLink returns the marked meetings that a bot cannot join, because there is no
// link in them. Of a recurring meeting it returns only the first one.
func WithoutLink(events []Event, category string, now time.Time) []Event {
	missing := []Event{}
	for _, event := range events {
		if event.URL == "" && !event.Cancelled && !event.AllDay && event.End.After(now) && marked(event, category) {
			missing = append(missing, event)
		}
	}
	sort.SliceStable(missing, func(i, j int) bool { return missing[i].Start.Before(missing[j].Start) })
	seen := map[string]bool{}
	first := missing[:0]
	for _, event := range missing {
		if event.Series == "" || !seen[event.Series] {
			seen[event.Series] = true
			first = append(first, event)
		}
	}
	return first
}

// Plan compares the calendar with the bookings. The events must be all those between now
// and the Horizon: what is missing was deleted, moved out of reach, or is over.
//
// A bot that has started is never touched.
func Plan(events []Event, bookings []models.CalendarBooking, bots map[string]BotState, settings models.CalendarSettings, now time.Time) []Step {
	steps := []Step{}
	add := func(action Action, booking models.CalendarBooking) { steps = append(steps, Step{action, booking}) }
	slot := func(url string, start time.Time) string { return url + " " + start.UTC().Format(time.RFC3339) }

	// The other bookings are kept, so that nothing that was skipped or recorded starts again
	// afterwards.
	if settings.Paused {
		for _, b := range bookings {
			if bots[b.EventID] == BotScheduled {
				add(Cancel, b)
			}
		}
		return steps
	}

	byID := map[string]Event{}
	for _, event := range events {
		if !event.Cancelled && !event.AllDay && event.URL != "" && event.End.After(now) {
			byID[event.ID] = event
		}
	}
	booked := map[string]bool{} // by event
	taken := map[string]bool{}  // by link and time: the same meeting can be in the calendar twice

	for _, b := range bookings {
		booked[b.EventID] = true
		bot := bots[b.EventID]
		event, found := byID[b.EventID]
		if !found {
			if bot == BotScheduled {
				add(Cancel, b)
			} else if !b.End.After(now) {
				add(Forget, b)
			} else {
				taken[slot(b.URL, b.Start)] = true
			}
			continue
		}

		next := b
		next.Title, next.URL, next.Start, next.End, next.Settings = event.Title, event.URL, event.Start, event.End, settings
		moved := !next.Start.Equal(b.Start)
		changed := moved || !next.End.Equal(b.End) || next.Title != b.Title || next.URL != b.URL
		isMarked := marked(event, settings.Category)
		if isMarked || !strings.EqualFold(settings.Category, b.Settings.Category) {
			next.Kept = false
		} else if changed {
			next.Kept = true
		}
		if !isMarked && !next.Kept {
			switch bot {
			case BotScheduled:
				add(Cancel, b)
			case BotGone:
				add(Forget, b) // marking it again starts over
			default:
				taken[slot(b.URL, b.Start)] = true
			}
			continue
		}

		taken[slot(next.URL, next.Start)] = true
		changed = changed || next.Kept != b.Kept || next.Settings != b.Settings
		switch {
		case next.Skipped:
			if changed {
				add(Save, next)
			}
		case bot == BotScheduled:
			if changed || now.Sub(next.Start) > overdue {
				add(Update, next)
			}
		case moved && (bot == BotGone || next.Start.After(now)):
			add(Create, next) // the bot was there at the old time
		case changed:
			add(Save, next)
		}
	}

	fresh := []Event{}
	for _, event := range byID {
		if !booked[event.ID] && marked(event, settings.Category) {
			fresh = append(fresh, event)
		}
	}
	sort.Slice(fresh, func(i, j int) bool {
		if !fresh[i].Start.Equal(fresh[j].Start) {
			return fresh[i].Start.Before(fresh[j].Start)
		}
		return fresh[i].ID < fresh[j].ID
	})
	for _, event := range fresh {
		if at := slot(event.URL, event.Start); !taken[at] {
			taken[at] = true
			add(Create, models.CalendarBooking{
				EventID: event.ID, Title: event.Title, URL: event.URL, Start: event.Start, End: event.End, Settings: settings,
			})
		}
	}
	return steps
}
