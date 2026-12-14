package scrapers

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"time"

	"lokerscraper-surabaya/internal/config"
	"lokerscraper-surabaya/internal/model"
	"lokerscraper-surabaya/internal/utils"
)

type ArbeitnowScraper struct {
	*BaseClient
	cfg *config.Config
}

func NewArbeitnowScraper(cfg *config.Config) *ArbeitnowScraper {
	return &ArbeitnowScraper{
		BaseClient: NewBaseClient(20*time.Second, 0),
		cfg:        cfg,
	}
}

func (s *ArbeitnowScraper) SourceName() string {
	return "Arbeitnow"
}

func (s *ArbeitnowScraper) SetSeenIDs(seen map[string]bool) {
	s.SeenIDs = seen
}

type arbeitnowResp struct {
	Data []struct {
		Slug        string   `json:"slug"`
		CompanyName string   `json:"company_name"`
		Title       string   `json:"title"`
		Description string   `json:"description"`
		Remote      bool     `json:"remote"`
		URL         string   `json:"url"`
		Tags        []string `json:"tags"`
		JobTypes    []string `json:"job_types"`
		Location    string   `json:"location"`
		CreatedAt   int64    `json:"created_at"`
	} `json:"data"`
}

func (s *ArbeitnowScraper) FetchJobs() ([]model.Job, error) {
	req, err := http.NewRequest("GET", "https://www.arbeitnow.com/api/job-board-api", nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", DefaultUserAgent)
	req.Header.Set("Accept", "application/json")

	resp, err := s.DoRequest(req)
	if err != nil {
		return nil, err
	}
	body, readErr := ReadBody(resp)
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("HTTP %d", resp.StatusCode)
	}
	if readErr != nil {
		return nil, readErr
	}

	var parsed arbeitnowResp
	if err := json.Unmarshal(body, &parsed); err != nil {
		return nil, err
	}

	var jobs []model.Job
	for _, item := range parsed.Data {
		if item.Slug == "" || strings.TrimSpace(item.Title) == "" {
			continue
		}

		workMode := "On-site"
		if item.Remote {
			workMode = "Remote"
		}

		loc := strings.TrimSpace(item.Location)
		if loc == "" {
			if item.Remote {
				loc = "Remote"
			} else {
				loc = "Global"
			}
		}

		rawType := "Full-time"
		if len(item.JobTypes) > 0 && item.JobTypes[0] != "" {
			rawType = item.JobTypes[0]
		}
		workType := utils.FormatJobType(rawType)

		postedAt := time.Now().UTC().Format("2006-01-02")
		if item.CreatedAt > 0 {
			postedAt = time.Unix(item.CreatedAt, 0).UTC().Format("2006-01-02")
		}

		var jobDesc *string
		if cl := utils.CleanDescription(item.Description); cl != "" {
			jobDesc = &cl
		}

		jobs = append(jobs, model.Job{
			RawID:          item.Slug,
			Source:         s.SourceName(),
			Title:          utils.SanitizeText(item.Title),
			Company:        utils.SanitizeText(item.CompanyName),
			Location:       utils.SanitizeText(loc),
			WorkType:       &workType,
			WorkMode:       workMode,
			PostedAt:       postedAt,
			Skills:         item.Tags,
			JobDescription: jobDesc,
			URL:            item.URL,
			ScrapedAt:      time.Now().UTC().Format(time.RFC3339),
		})
	}

	return jobs, nil
}
