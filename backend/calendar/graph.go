// Package calendar reads the Outlook calendar of the user through Microsoft Graph and
// decides which of its meetings a bot has to record. It never changes the calendar.
package calendar

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"strings"
	"time"

	"github.com/goccy/go-json"
)

const (
	requestTimeout = 30 * time.Second
	maxAnswer      = 50 * 1024 * 1024 // bytes
	scope          = "offline_access Calendars.Read"
	eventFields    = "id,seriesMasterId,subject,start,end,isAllDay,isCancelled,categories,onlineMeeting,onlineMeetingUrl,location,body"
)

// Variables, so that tests can replace them.
var (
	LoginURL = "https://login.microsoftonline.com"
	GraphURL = "https://graph.microsoft.com/v1.0"
)

// ErrLoginExpired is returned when the user has to connect the calendar again.
var ErrLoginExpired = errors.New("the calendar login is no longer valid, connect it again")

// Enabled reports whether the connection to Outlook is configured.
func Enabled() bool {
	return os.Getenv("OUTLOOK_CLIENT_ID") != "" && os.Getenv("OUTLOOK_TENANT_ID") != "" && os.Getenv("CALENDAR_KEY") != ""
}

// CheckKey reports whether logins can be encrypted.
func CheckKey() error {
	_, err := newCipher()
	return err
}

// Login is a sign-in the user has to finish in a browser, by entering Code at URL.
type Login struct {
	Code       string `json:"user_code"`
	URL        string `json:"verification_uri"`
	DeviceCode string `json:"device_code"`
	Interval   int    `json:"interval"`
	ExpiresIn  int    `json:"expires_in"`
}

type Token struct {
	Access    string `json:"access_token"`
	Refresh   string `json:"refresh_token"`
	ExpiresIn int    `json:"expires_in"`
}

type Event struct {
	ID         string
	Series     string // empty for single meetings
	Title      string
	URL        string // empty if there is nothing a bot can join
	Start, End time.Time
	AllDay     bool
	Cancelled  bool
	Categories []string
}

type loginError struct{ code, text string }

func (e *loginError) Error() string { return e.text }

func do(ctx context.Context, req *http.Request) (int, []byte, error) {
	ctx, cancel := context.WithTimeout(ctx, requestTimeout)
	defer cancel()
	res, err := http.DefaultClient.Do(req.WithContext(ctx))
	if err != nil {
		return 0, nil, fmt.Errorf("Microsoft not reachable: %w", err)
	}
	defer res.Body.Close()
	data, err := io.ReadAll(io.LimitReader(res.Body, maxAnswer))
	return res.StatusCode, data, err
}

func identity(ctx context.Context, endpoint string, form url.Values, out any) error {
	form.Set("client_id", os.Getenv("OUTLOOK_CLIENT_ID"))
	address := LoginURL + "/" + url.PathEscape(os.Getenv("OUTLOOK_TENANT_ID")) + "/oauth2/v2.0/" + endpoint
	req, err := http.NewRequest(http.MethodPost, address, strings.NewReader(form.Encode()))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	status, data, err := do(ctx, req)
	if err != nil {
		return err
	}
	if status != http.StatusOK {
		var problem struct {
			Error       string `json:"error"`
			Description string `json:"error_description"`
		}
		json.Unmarshal(data, &problem)
		text, _, _ := strings.Cut(problem.Description, "\n")
		text, _, _ = strings.Cut(text, " Trace ID:")
		if text == "" {
			text = fmt.Sprintf("Microsoft answered %d", status)
		}
		return &loginError{problem.Error, strings.TrimSpace(text)}
	}
	return json.Unmarshal(data, out)
}

// StartLogin asks for a code with which the user signs in.
func StartLogin(ctx context.Context) (*Login, error) {
	var login Login
	if err := identity(ctx, "devicecode", url.Values{"scope": {scope}}, &login); err != nil {
		return nil, err
	}
	if login.Interval < 1 {
		login.Interval = 5
	}
	return &login, nil
}

// Wait returns once the user has signed in, refused, or taken too long.
func (l *Login) Wait(ctx context.Context) (*Token, error) {
	ctx, cancel := context.WithTimeout(ctx, time.Duration(l.ExpiresIn)*time.Second)
	defer cancel()
	interval := time.Duration(l.Interval) * time.Second
	for {
		select {
		case <-ctx.Done():
			return nil, errors.New("the code has expired")
		case <-time.After(interval):
		}
		var token Token
		err := identity(ctx, "token", url.Values{
			"grant_type":  {"urn:ietf:params:oauth:grant-type:device_code"},
			"device_code": {l.DeviceCode},
		}, &token)
		var problem *loginError
		switch {
		case err == nil && token.Refresh == "":
			return nil, errors.New("Microsoft did not allow a lasting login (offline_access)")
		case err == nil:
			return &token, nil
		case errors.As(err, &problem) && problem.code == "authorization_pending":
		case errors.As(err, &problem) && problem.code == "slow_down":
			interval += 5 * time.Second
		case errors.As(err, &problem) && problem.code != "":
			return nil, err
		}
		// Anything else is a bad connection, which may recover.
	}
}

// Refresh returns a new access token. Microsoft usually sends a new refresh token too;
// otherwise the old one is returned.
func Refresh(ctx context.Context, refresh string) (*Token, error) {
	var token Token
	err := identity(ctx, "token", url.Values{
		"grant_type": {"refresh_token"}, "refresh_token": {refresh}, "scope": {scope},
	}, &token)
	var problem *loginError
	if errors.As(err, &problem) && (problem.code == "invalid_grant" || problem.code == "interaction_required") {
		return nil, ErrLoginExpired
	}
	if err != nil {
		return nil, err
	}
	if token.Refresh == "" {
		token.Refresh = refresh
	}
	return &token, nil
}

// Events returns everything in the calendar between two times, with the single dates of
// recurring meetings.
func Events(ctx context.Context, access string, from, to time.Time) ([]Event, error) {
	next := GraphURL + "/me/calendarView?" + url.Values{
		"startDateTime": {from.UTC().Format(time.RFC3339)}, "endDateTime": {to.UTC().Format(time.RFC3339)},
		"$select": {eventFields}, "$top": {"100"},
	}.Encode()
	events := []Event{}
	for next != "" {
		if !strings.HasPrefix(next, GraphURL+"/") {
			return nil, errors.New("Microsoft sent an unexpected address") // it would get the token
		}
		req, err := http.NewRequest(http.MethodGet, next, nil)
		if err != nil {
			return nil, err
		}
		req.Header.Set("Authorization", "Bearer "+access)
		req.Header.Set("Prefer", `IdType="ImmutableId"`)
		status, data, err := do(ctx, req)
		if err != nil {
			return nil, err
		}
		if status != http.StatusOK {
			var problem struct {
				Error struct {
					Code string `json:"code"`
				} `json:"error"`
			}
			json.Unmarshal(data, &problem)
			return nil, fmt.Errorf("the calendar could not be read: %d %s", status, problem.Error.Code)
		}
		var page struct {
			Next  string       `json:"@odata.nextLink"`
			Value []graphEvent `json:"value"`
		}
		if err := json.Unmarshal(data, &page); err != nil {
			return nil, err
		}
		for _, raw := range page.Value {
			event, err := raw.event()
			if err != nil {
				return nil, err
			}
			events = append(events, event)
		}
		next = page.Next
	}
	return events, nil
}

type graphTime struct {
	DateTime string `json:"dateTime"`
}

// Without a wish for a time zone, Graph answers in UTC, to a tenth of a microsecond.
func (t graphTime) time() (time.Time, error) {
	text, _, _ := strings.Cut(t.DateTime, ".")
	return time.Parse("2006-01-02T15:04:05", strings.TrimSuffix(text, "Z"))
}

type graphEvent struct {
	ID            string    `json:"id"`
	Series        string    `json:"seriesMasterId"`
	Subject       string    `json:"subject"`
	Start         graphTime `json:"start"`
	End           graphTime `json:"end"`
	AllDay        bool      `json:"isAllDay"`
	Cancelled     bool      `json:"isCancelled"`
	Categories    []string  `json:"categories"`
	OnlineMeeting *struct {
		JoinURL string `json:"joinUrl"`
	} `json:"onlineMeeting"`
	OnlineMeetingURL string `json:"onlineMeetingUrl"`
	Location         *struct {
		Name string `json:"displayName"`
	} `json:"location"`
	Body *struct {
		Content string `json:"content"`
	} `json:"body"`
}

func (e graphEvent) event() (Event, error) {
	start, err := e.Start.time()
	if err != nil {
		return Event{}, err
	}
	end, err := e.End.time()
	if err != nil {
		return Event{}, err
	}
	texts := []string{e.OnlineMeetingURL}
	if e.OnlineMeeting != nil {
		texts = append([]string{e.OnlineMeeting.JoinURL}, texts...)
	}
	if e.Location != nil {
		texts = append(texts, e.Location.Name)
	}
	if e.Body != nil {
		texts = append(texts, e.Body.Content)
	}
	return Event{
		ID: e.ID, Series: e.Series, Title: strings.TrimSpace(e.Subject), URL: MeetingLink(texts...), Start: start, End: end,
		AllDay: e.AllDay, Cancelled: e.Cancelled, Categories: e.Categories,
	}, nil
}
