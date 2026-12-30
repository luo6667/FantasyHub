package scraper

import (
	"errors"
	"net/http"
	"net/url"
	"strings"
	"time"
)

// NewWeeklyReportHTTPClient confines an optional proxy to the fixed report
// sources. Bookmark fetching keeps its separate public-address transport.
func NewWeeklyReportHTTPClient(proxyAddress string) (*http.Client, error) {
	proxyAddress = strings.TrimSpace(proxyAddress)
	if proxyAddress == "" {
		return publicHTTPClient(12 * time.Second), nil
	}
	proxy, err := url.Parse(proxyAddress)
	if err != nil || proxy.Hostname() == "" || (proxy.Scheme != "http" && proxy.Scheme != "https") ||
		proxy.User != nil || proxy.RawQuery != "" || proxy.Fragment != "" || (proxy.Path != "" && proxy.Path != "/") {
		return nil, errors.New("REPORT_HTTP_PROXY must be an HTTP(S) proxy URL without credentials, query, or path")
	}
	transport := http.DefaultTransport.(*http.Transport).Clone()
	transport.Proxy = func(req *http.Request) (*url.URL, error) {
		if req.URL.Scheme == "https" && req.URL.User == nil && (req.URL.Port() == "" || req.URL.Port() == "443") {
			switch req.URL.Hostname() {
			case "github.com":
				return proxy, nil
			}
		}
		return nil, errors.New("unexpected weekly report source")
	}
	return &http.Client{Transport: transport, Timeout: 12 * time.Second}, nil
}
