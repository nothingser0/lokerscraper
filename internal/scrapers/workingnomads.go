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

type WorkingNomadsScraper struct {
	*BaseClient
	cfg *config.Config
}

func NewWorkingNomadsScraper(cfg *config.Config) *WorkingNomadsScraper {
	return &WorkingNomadsScraper{
		BaseClient: NewBaseClient(15*time.Second, 0),
		cfg:        cfg,
	}
}

func (s *WorkingNomadsScraper) SourceName() string {
	return "WorkingNomads"
}

func (s *WorkingNomadsScraper) SetSeenIDs(seen map[string]bool) {
	s.SeenIDs = seen
}

type workingNomadsItem struct {
	URL          string `json:"url"`
	Title        string `json:"title"`
	Description  string `json:"description"`
	CompanyName  string `json:"company_name"`
	CategoryName string `json:"category_name"`
	Tags         string `json:"tags"`
	Location     string `json:"location"`
	PubDate      string `json:"pub_date"`
}

func (s *WorkingNomadsScraper) FetchJobs() ([]model.Job, error) {
	req, err := http.NewRequest("GET", "https://www.workingnomads.com/api/exposed_jobs/", nil)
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

	var items []workingNomadsItem
	if err := json.Unmarshal(body, &items); err != nil {
		return nil, err
	}

	limit := len(items)
	if limit > 100 {
		limit = 100
	}

	var jobs []model.Job
	for _, item := range items[:limit] {
		rawID := strings.TrimSpace(item.URL)
		if rawID == "" || strings.TrimSpace(item.Title) == "" {
			continue
		}

		company := strings.TrimSpace(item.CompanyName)
		if company == "" {
			company = "Unknown"
		}

		loc := strings.TrimSpace(item.Location)
		if loc == "" {
			loc = "Remote"
		} else if !strings.Contains(strings.ToLower(loc), "remote") {
			loc = "Remote (" + loc + ")"
		}

		var industry *string
		if c := strings.TrimSpace(item.CategoryName); c != "" {
			industry = &c
		}

		var skills []string
		for _, sk := range strings.Split(item.Tags, ",") {
			if st := strings.TrimSpace(sk); st != "" {
				skills = append(skills, st)
			}
		}

		postedAt := time.Now().UTC().Format("2006-01-02")
		if len(item.PubDate) >= 10 {
			postedAt = item.PubDate[:10]
		}

		var jobDesc *string
		if cl := utils.CleanDescription(item.Description); cl != "" {
			jobDesc = &cl
		}

		workType := "Full-time"
		jobs = append(jobs, model.Job{
			RawID:           rawID,
			Source:          s.SourceName(),
			Title:           utils.SanitizeText(item.Title),
			Company:         utils.SanitizeText(company),
			CompanyIndustry: industry,
			Location:        utils.SanitizeText(loc),
			WorkType:        &workType,
			WorkMode:        "Remote",
			PostedAt:        postedAt,
			Skills:          skills,
			JobDescription:  jobDesc,
			URL:             item.URL,
			ScrapedAt:       time.Now().UTC().Format(time.RFC3339),
		})
	}

	return jobs, nil
}
