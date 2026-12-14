package scrapers

import (
	"encoding/json"
	"fmt"
	"html"
	"log"
	"net/http"
	"net/url"
	"strings"
	"time"

	"lokerscraper-surabaya/internal/config"
	"lokerscraper-surabaya/internal/model"
	"lokerscraper-surabaya/internal/utils"
)

type DisnakerjaScraper struct {
	*BaseClient
	cfg *config.Config
}

func NewDisnakerjaScraper(cfg *config.Config) *DisnakerjaScraper {
	return &DisnakerjaScraper{
		BaseClient: NewBaseClient(15*time.Second, 300*time.Millisecond),
		cfg:        cfg,
	}
}

func (s *DisnakerjaScraper) SourceName() string {
	return "Disnakerja"
}

func (s *DisnakerjaScraper) SetSeenIDs(seen map[string]bool) {
	s.SeenIDs = seen
}

type disnakerjaPost struct {
	ID    int    `json:"id"`
	Date  string `json:"date"`
	Link  string `json:"link"`
	Title struct {
		Rendered string `json:"rendered"`
	} `json:"title"`
	Content struct {
		Rendered string `json:"rendered"`
	} `json:"content"`
	Excerpt struct {
		Rendered string `json:"rendered"`
	} `json:"excerpt"`
}

func (s *DisnakerjaScraper) FetchJobs() ([]model.Job, error) {
	var scrapedJobs []model.Job
	seenJobIDs := make(map[string]bool)

	locs := s.cfg.Locations
	if len(locs) == 0 {
		locs = []string{"surabaya"}
	}

	// Query latest posts + per-location search so Disnakerja returns relevant regional & general posts
	var urls []string
	urls = append(urls, "https://www.disnakerja.com/wp-json/wp/v2/posts?per_page=30")
	for _, loc := range locs {
		urls = append(urls, fmt.Sprintf("https://www.disnakerja.com/wp-json/wp/v2/posts?per_page=20&search=%s",
			url.QueryEscape(loc)))
	}

	for _, apiURL := range urls {
		req, err := http.NewRequest("GET", apiURL, nil)
		if err != nil {
			continue
		}
		req.Header.Set("User-Agent", DefaultUserAgent)
		req.Header.Set("Accept", "application/json")

		resp, err := s.DoRequest(req)
		if err != nil {
			log.Printf("[Disnakerja] Request error: %v", err)
			continue
		}
		body, readErr := ReadBody(resp)
		if resp.StatusCode != http.StatusOK || readErr != nil {
			continue
		}

		var posts []disnakerjaPost
		if err := json.Unmarshal(body, &posts); err != nil {
			continue
		}

		for _, p := range posts {
			rawID := fmt.Sprintf("%d", p.ID)
			if rawID == "0" || seenJobIDs[rawID] {
				continue
			}

			rawTitle := html.UnescapeString(strings.TrimSpace(p.Title.Rendered))
			if rawTitle == "" {
				continue
			}

			postedAt := time.Now().UTC().Format("2006-01-02")
			if len(p.Date) >= 10 {
				postedAt = p.Date[:10]
			}

			cleanDesc := utils.CleanDescription(p.Content.Rendered)
			if cleanDesc == "" {
				cleanDesc = utils.CleanDescription(p.Excerpt.Rendered)
			}
			var jobDesc *string
			if cleanDesc != "" {
				jobDesc = &cleanDesc
			}

			// Infer location from content/title against configured LOCATIONS
			locStr := "Indonesia"
			combinedLower := strings.ToLower(rawTitle + " " + cleanDesc)
			for _, l := range s.cfg.Locations {
				if strings.Contains(combinedLower, strings.ToLower(l)) {
					locStr = strings.Title(l)
					break
				}
			}

			workMode := "On-site"
			if strings.Contains(combinedLower, "remote") {
				workMode = "Remote"
			} else if strings.Contains(combinedLower, "hybrid") {
				workMode = "Hybrid"
			}

			workType := "Full-time"
			scrapedJobs = append(scrapedJobs, model.Job{
				RawID:          rawID,
				Source:         s.SourceName(),
				Title:          utils.SanitizeText(rawTitle),
				Company:        utils.SanitizeText(rawTitle),
				Location:       utils.SanitizeText(locStr),
				WorkType:       &workType,
				WorkMode:       workMode,
				PostedAt:       postedAt,
				JobDescription: jobDesc,
				URL:            p.Link,
				ScrapedAt:      time.Now().UTC().Format(time.RFC3339),
			})

			seenJobIDs[rawID] = true
		}
	}

	return scrapedJobs, nil
}
