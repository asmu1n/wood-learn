package quiz

import (
	"errors"
	"net/netip"
	"net/url"
	"strings"
)

const MaxSourceURLs = 3

var (
	errSourceURL = errors.New("sourceUrls 只支持公开 HTTP 或 HTTPS 链接")
	sharedIPv4   = netip.MustParsePrefix("100.64.0.0/10")
)

type Source struct {
	URL   string `json:"url"`
	Title string `json:"title,omitempty"`
	Kind  string `json:"kind"`
}

type Notice struct {
	Code    string `json:"code"`
	Message string `json:"message"`
}

// NormalizeSourceURL keeps only links suitable for public web references.
func NormalizeSourceURL(raw string) (string, error) {
	raw = strings.TrimSpace(raw)
	parsed, err := url.Parse(raw)
	if err != nil || len(raw) > 2048 || parsed.Hostname() == "" || parsed.User != nil ||
		(parsed.Scheme != "https" && parsed.Scheme != "http") {
		return "", errSourceURL
	}
	host := strings.TrimSuffix(strings.ToLower(parsed.Hostname()), ".")
	ip, ipErr := netip.ParseAddr(host)
	if ipErr == nil {
		ip = ip.Unmap()
		if !ip.IsGlobalUnicast() || ip.IsPrivate() || sharedIPv4.Contains(ip) {
			return "", errSourceURL
		}
	} else if !strings.Contains(host, ".") || strings.HasSuffix(host, ".localhost") ||
		strings.HasSuffix(host, ".local") || strings.HasSuffix(host, ".internal") {
		return "", errSourceURL
	}
	parsed.Host = strings.ToLower(parsed.Host)
	parsed.Fragment = ""
	parsed.RawFragment = ""
	return parsed.String(), nil
}
