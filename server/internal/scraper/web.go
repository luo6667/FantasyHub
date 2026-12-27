package scraper

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"strings"
	"time"

	"codeberg.org/readeck/go-readability/v2"
	"github.com/luo6667/fantasy-hub/server/internal/config"
	"github.com/luo6667/fantasy-hub/server/internal/model"
	"golang.org/x/net/html/charset"
)

const maxPageBytes = 2 << 20

var (
	errNonPublic = errors.New("web scraping requires a public address")
	carrierNAT   = netip.MustParsePrefix("100.64.0.0/10")
)

type Page struct {
	URL     string
	Title   string
	Content string
	Status  model.ScrapeStatus
}

type WebScraper struct {
	client   *http.Client
	fallback *http.Client
	jina     *url.URL
	jinaKey  string
}

func NewWebScraper(jina config.Endpoint, client *http.Client) (*WebScraper, error) {
	if client == nil {
		client = publicHTTPClient(0)
	}
	scraper := &WebScraper{client: client, jinaKey: jina.APIKey}
	if strings.TrimSpace(jina.BaseURL) != "" {
		base, err := parseWebURL(jina.BaseURL)
		if err != nil || base.RawQuery != "" || base.Fragment != "" {
			return nil, errors.New("invalid Jina Reader endpoint")
		}
		scraper.jina = base
		fallback := *client
		fallback.CheckRedirect = func(req *http.Request, via []*http.Request) error {
			if len(via) >= 5 || req.URL.Scheme != base.Scheme || !strings.EqualFold(req.URL.Host, base.Host) {
				return http.ErrUseLastResponse
			}
			if client.CheckRedirect != nil {
				return client.CheckRedirect(req, via)
			}
			return nil
		}
		scraper.fallback = &fallback
	}
	return scraper, nil
}

func publicHTTPClient(timeout time.Duration) *http.Client {
	transport := http.DefaultTransport.(*http.Transport).Clone()
	transport.Proxy = nil
	transport.DialContext = dialPublic
	return &http.Client{Transport: transport, Timeout: timeout}
}

func (s *WebScraper) Fetch(ctx context.Context, rawURL, title string) (Page, error) {
	page := Page{URL: rawURL, Title: title, Status: model.ScrapeStatusDegraded}
	target, err := parseWebURL(rawURL)
	if err != nil {
		return page, err
	}
	if localHostname(target.Hostname()) {
		return page, nil
	}
	target.Fragment = ""
	data, finalURL, contentType, directErr := fetchPage(ctx, s.client, target.String(), "", "text/html", 6*time.Second)
	if directErr == nil && (contentType == "" || strings.Contains(strings.ToLower(contentType), "html")) {
		reader, err := charset.NewReader(bytes.NewReader(data), contentType)
		if err == nil {
			article, err := readability.FromReader(reader, finalURL)
			if err == nil && !isChallenge(article.Title()) {
				var text strings.Builder
				if err := article.RenderText(&text); err == nil && strings.TrimSpace(text.String()) != "" {
					page.Content = strings.TrimSpace(text.String())
					if page.Title == "" {
						page.Title = strings.TrimSpace(article.Title())
					}
					page.Status = model.ScrapeStatusSuccess
					return page, nil
				}
			}
		}
	}
	if err := ctx.Err(); err != nil {
		return page, err
	}
	if s.jina != nil && !errors.Is(directErr, errNonPublic) {
		fallbackURL := strings.TrimRight(s.jina.String(), "/") + "/" + target.String()
		fallback, _, _, err := fetchPage(ctx, s.fallback, fallbackURL, s.jinaKey, "text/plain", 4*time.Second)
		if err == nil {
			page.Content = strings.TrimSpace(string(fallback))
		}
	}
	return page, ctx.Err()
}

func fetchPage(ctx context.Context, client *http.Client, address, apiKey, accept string, timeout time.Duration) ([]byte, *url.URL, string, error) {
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, address, nil)
	if err != nil {
		return nil, nil, "", err
	}
	req.Header.Set("User-Agent", "FantasyHub/1.0")
	req.Header.Set("Accept", accept)
	if apiKey != "" {
		req.Header.Set("Authorization", "Bearer "+apiKey)
	}
	response, err := client.Do(req)
	if err != nil {
		return nil, nil, "", err
	}
	defer response.Body.Close()
	if response.StatusCode < 200 || response.StatusCode >= 300 {
		return nil, nil, "", fmt.Errorf("fetch returned HTTP %d", response.StatusCode)
	}
	body, err := io.ReadAll(io.LimitReader(response.Body, maxPageBytes+1))
	if err != nil || len(body) > maxPageBytes {
		return nil, nil, "", errors.New("could not read page within the size limit")
	}
	finalURL := req.URL
	if response.Request != nil {
		finalURL = response.Request.URL
	}
	return body, finalURL, response.Header.Get("Content-Type"), nil
}

func parseWebURL(raw string) (*url.URL, error) {
	address, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || address.Hostname() == "" || address.User != nil ||
		(address.Scheme != "http" && address.Scheme != "https") {
		return nil, errors.New("expected an HTTP(S) URL without credentials")
	}
	return address, nil
}

func isChallenge(title string) bool {
	switch strings.TrimSpace(strings.ToLower(title)) {
	case "just a moment...", "access denied", "attention required!", "verify you are human":
		return true
	default:
		return false
	}
}

func localHostname(host string) bool {
	host = strings.ToLower(strings.TrimSuffix(host, "."))
	if host == "localhost" || strings.HasSuffix(host, ".localhost") {
		return true
	}
	address, err := netip.ParseAddr(host)
	return err == nil && !publicIP(address)
}

func publicIP(address netip.Addr) bool {
	address = address.Unmap()
	return address.IsGlobalUnicast() && !address.IsPrivate() && !carrierNAT.Contains(address)
}

func dialPublic(ctx context.Context, network, address string) (net.Conn, error) {
	host, port, err := net.SplitHostPort(address)
	if err != nil {
		return nil, err
	}
	if localHostname(host) {
		return nil, errNonPublic
	}
	ips, err := net.DefaultResolver.LookupNetIP(ctx, "ip", host)
	if err != nil {
		return nil, err
	}
	dialer := net.Dialer{}
	var lastError error = errNonPublic
	for _, ip := range ips {
		if !publicIP(ip) {
			continue
		}
		conn, err := dialer.DialContext(ctx, network, net.JoinHostPort(ip.String(), port))
		if err == nil {
			return conn, nil
		}
		lastError = err
	}
	return nil, lastError
}
