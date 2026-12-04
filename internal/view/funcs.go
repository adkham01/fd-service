package view

import (
	"errors"
	"fmt"
	"html/template"
	"net/url"
	"strings"
	"time"

	"github.com/adkham01/goals-hub/internal/model"
)

// funcs returns the helper functions that the templates can call. assets maps a static file
// to a hash of its contents, and now is the clock used for relative times.
func funcs(assets map[string]string, now func() time.Time) template.FuncMap {
	return template.FuncMap{
		// static "css/style.css" gives /static/css/style.css?v=<hash>. The URL changes whenever
		// the file does, so browsers can cache the file for a year.
		"static": func(name string) string {
			if v, ok := assets[name]; ok {
				return "/static/" + name + "?v=" + v
			}
			return "/static/" + name
		},
		"timeago":  func(t time.Time) string { return timeAgo(now(), t) },
		"isotime":  func(t time.Time) string { return t.UTC().Format(time.RFC3339) },
		"fulltime": func(t time.Time) string { return t.UTC().Format("Jan 2, 2006 at 15:04 UTC") },
		"avatar":   avatar,
		"plural":   plural,
		"dict":     dict,
		"host":     linkText,
	}
}

// timeAgo describes t relative to now, such as "5 minutes ago". Older dates are written out.
func timeAgo(now, t time.Time) string {
	d := now.Sub(t)
	switch {
	case d < time.Minute: // also covers times slightly in the future from clock differences
		return "just now"
	case d < time.Hour:
		return plural(int(d/time.Minute), "minute") + " ago"
	case d < 24*time.Hour:
		return plural(int(d/time.Hour), "hour") + " ago"
	case d < 7*24*time.Hour:
		return plural(int(d/(24*time.Hour)), "day") + " ago"
	case t.Year() == now.Year():
		return t.UTC().Format("Jan 2")
	default:
		return t.UTC().Format("Jan 2, 2006")
	}
}

// plural writes a count with its noun: "1 cheer", "2 cheers".
func plural(n int, noun string) string {
	if n == 1 {
		return fmt.Sprintf("%d %s", n, noun)
	}
	return fmt.Sprintf("%d %ss", n, noun)
}

var avatarSizes = map[string]int{"sm": 32, "md": 44, "lg": 96}

// avatar draws a profile picture, or the first letter of the name when there is no picture.
// size is "sm", "md" or "lg". The picture is decorative (the name is always next to it), so its
// alt text is empty.
func avatar(imageURL, name, size string) template.HTML {
	px, ok := avatarSizes[size]
	if !ok {
		size, px = "md", avatarSizes["md"]
	}
	if strings.HasPrefix(imageURL, "https://") || strings.HasPrefix(imageURL, "http://") {
		// Every inserted value is HTML-escaped or comes from the fixed list above.
		return template.HTML(fmt.Sprintf( //nolint:gosec
			`<img class="avatar avatar-%s" src="%s" alt="" width="%d" height="%d" loading="lazy" referrerpolicy="no-referrer">`,
			size, template.HTMLEscapeString(imageURL), px, px))
	}
	return template.HTML(fmt.Sprintf( //nolint:gosec
		`<span class="avatar avatar-%s avatar-initial" aria-hidden="true">%s</span>`,
		size, template.HTMLEscapeString(model.Initial(name))))
}

// dict builds a map from alternating keys and values, so that a template can pass several
// values to a partial: {{template "update" (dict "Update" . "Viewer" $.Viewer)}}.
func dict(pairs ...any) (map[string]any, error) {
	if len(pairs)%2 != 0 {
		return nil, errors.New("dict needs an even number of arguments")
	}
	m := make(map[string]any, len(pairs)/2)
	for i := 0; i+1 < len(pairs); i += 2 {
		key, ok := pairs[i].(string)
		if !ok {
			return nil, fmt.Errorf("dict key %v is not a string", pairs[i])
		}
		m[key] = pairs[i+1]
	}
	return m, nil
}

// linkText shortens a web address for display: "https://example.com/ada/" becomes "example.com/ada".
func linkText(raw string) string {
	u, err := url.Parse(raw)
	if err != nil || u.Host == "" {
		return raw
	}
	return u.Host + strings.TrimRight(u.EscapedPath(), "/")
}
