package calendar

import (
	"html"
	"net/url"
	"regexp"
	"strings"
)

var (
	links     = regexp.MustCompile(`https://[^\s"'<>]+`)
	zoomPath  = regexp.MustCompile(`^/(j|w|s|wc)/(join/)?\d+`)
	webexRoom = regexp.MustCompile(`^/meet/[\w.-]+/?$`)
)

// MeetingLink returns the first link in the texts that a bot can join, or nothing.
func MeetingLink(texts ...string) string {
	for _, text := range texts {
		for _, candidate := range links.FindAllString(html.UnescapeString(text), -1) {
			candidate = strings.TrimRight(candidate, ".,;)]")
			link, err := url.Parse(candidate)
			if err != nil {
				continue
			}
			// Outlook replaces links in mails by a detour that checks them.
			if strings.HasSuffix(link.Hostname(), ".safelinks.protection.outlook.com") {
				candidate = link.Query().Get("url")
				if link, err = url.Parse(candidate); err != nil {
					continue
				}
			}
			if link.Scheme == "https" && joinable(link) {
				return candidate
			}
		}
	}
	return ""
}

func joinable(link *url.URL) bool {
	host := strings.ToLower(link.Host)
	switch {
	case host == "teams.microsoft.com", host == "teams.live.com",
		host == "gov.teams.microsoft.us", host == "dod.teams.microsoft.us":
		return strings.Contains(link.Path, "/l/meetup-join/") || strings.HasPrefix(link.Path, "/meet/")
	case host == "meet.google.com":
		return len(link.Path) > 1
	case host == "zoom.us", strings.HasSuffix(host, ".zoom.us"), host == "zoom.com", strings.HasSuffix(host, ".zoom.com"):
		return zoomPath.MatchString(link.Path)
	case strings.HasSuffix(host, ".webex.com"):
		return webexRoom.MatchString(link.Path) || strings.HasSuffix(link.Path, "/j.php") && link.Query().Get("MTID") != ""
	}
	return false
}
