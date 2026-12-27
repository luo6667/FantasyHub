package scraper

import (
	"bytes"
	"context"
	"errors"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"time"

	"golang.org/x/net/html"
)

type TrendingProject struct {
	Name, URL, Language, Description string
	Stars, WeeklyStars, Forks        int
}

type TrendingClient struct{ client *http.Client }

func NewTrendingClient(client *http.Client) TrendingClient {
	if client == nil {
		client = publicHTTPClient(12 * time.Second)
	}
	return TrendingClient{client}
}

var weeklyStars = regexp.MustCompile(`(?i)([0-9][0-9,]*)\s+stars?\s+this week`)

func (c TrendingClient) WeeklyTrending(ctx context.Context) ([]TrendingProject, error) {
	data, _, _, err := fetchPage(ctx, c.client, "https://github.com/trending?since=weekly", "", "text/html", 12*time.Second)
	if err != nil {
		return nil, err
	}
	root, err := html.Parse(bytes.NewReader(data))
	if err != nil {
		return nil, err
	}
	out := make([]TrendingProject, 0)
	for _, article := range elements(root, "article") {
		var project TrendingProject
		for _, heading := range elements(article, "h2") {
			for _, link := range elements(heading, "a") {
				href := attribute(link, "href")
				name := strings.Trim(href, "/")
				if strings.HasPrefix(href, "/") && !strings.HasPrefix(href, "//") && strings.Count(name, "/") == 1 {
					project.Name, project.URL = name, "https://github.com/"+name
					break
				}
			}
		}
		stats := weeklyStars.FindStringSubmatch(nodeText(article))
		if project.Name == "" || stats == nil {
			continue
		}
		project.WeeklyStars = countNumber(stats[1])
		if paragraphs := elements(article, "p"); len(paragraphs) > 0 {
			project.Description = nodeText(paragraphs[0])
		}
		for _, span := range elements(article, "span") {
			if attribute(span, "itemprop") == "programmingLanguage" {
				project.Language = nodeText(span)
				break
			}
		}
		for _, link := range elements(article, "a") {
			switch attribute(link, "href") {
			case "/" + project.Name + "/stargazers":
				project.Stars = countNumber(nodeText(link))
			case "/" + project.Name + "/forks":
				project.Forks = countNumber(nodeText(link))
			}
		}
		out = append(out, project)
	}
	if len(out) == 0 {
		return nil, errors.New("no weekly GitHub Trending repositories found")
	}
	return out, nil
}

func elements(root *html.Node, tag string) []*html.Node {
	var matches []*html.Node
	var visit func(*html.Node)
	visit = func(node *html.Node) {
		if node.Type == html.ElementNode && node.Data == tag {
			matches = append(matches, node)
		}
		for child := node.FirstChild; child != nil; child = child.NextSibling {
			visit(child)
		}
	}
	visit(root)
	return matches
}

func attribute(node *html.Node, key string) string {
	for _, attr := range node.Attr {
		if attr.Key == key {
			return attr.Val
		}
	}
	return ""
}

func countNumber(value string) int {
	n, _ := strconv.Atoi(strings.ReplaceAll(strings.TrimSpace(value), ",", ""))
	return n
}
