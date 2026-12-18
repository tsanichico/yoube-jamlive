// Package ytproxy handles the proxy that yt-dlp downloads audio through.
//
// YouTube refuses media downloads from datacenter addresses (HTTP 403), which
// is where an always-on server lives. A residential proxy gives yt-dlp an
// address YouTube accepts. Only audio downloads use it: searching and song
// info stay direct, so the paid traffic is a few MB per song.
package ytproxy

import (
	"errors"
	"net/url"
	"strings"
)

// Parse checks a proxy URL (http, https or socks5, usually with credentials).
// "" is valid and means no proxy.
func Parse(raw string) (string, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return "", nil
	}
	u, err := url.Parse(raw)
	if err != nil || u.Host == "" {
		return "", errors.New("proxy is not a URL like http://user:pass@host:port")
	}
	switch u.Scheme {
	case "http", "https", "socks4", "socks4a", "socks5", "socks5h":
		return raw, nil
	}
	return "", errors.New("proxy scheme must be http, https or socks5")
}

// Args is the yt-dlp option for proxy; nothing when there is none.
func Args(proxy string) []string {
	if proxy == "" {
		return nil
	}
	return []string{"--proxy", proxy}
}

// Redact removes the proxy's address and credentials from text that may reach
// a log or a client: yt-dlp prints them in some errors.
func Redact(msg, proxy string) string {
	if proxy == "" || msg == "" {
		return msg
	}
	parts := []string{proxy}
	if u, err := url.Parse(proxy); err == nil {
		if u.User != nil {
			if pw, ok := u.User.Password(); ok && pw != "" {
				parts = append(parts, pw)
			}
			if name := u.User.Username(); name != "" {
				parts = append(parts, name)
			}
		}
		if h := u.Host; h != "" {
			parts = append(parts, h)
		}
	}
	for _, p := range parts {
		msg = strings.ReplaceAll(msg, p, "<proxy>")
	}
	return msg
}
