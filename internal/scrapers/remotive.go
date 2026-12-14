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

type RemotiveScraper struct {
	*BaseClient
	cfg *config.Config
}

func NewRemotiveScraper(cfg *config.Config) *RemotiveScraper {
	return &RemotiveScraper{
		BaseClient: NewBaseClient(15*time.Second, 0),
		cfg:        cfg,
	}
}

func (s *RemotiveScraper) SourceName() string {
	return "Remotive"
}

func (s *RemotiveScraper) SetSeenIDs(seen map[string]bool) {
	s.SeenIDs = seen
}

type remotiveResp struct {
	Jobs []struct {
		ID                        int      `json:"id"`
		URL                       string   `json:"url"`
		Title                     string   `json:"title"`
		CompanyName               string   `json:"company_name"`
		CompanyLogo               string   `json:"company_logo"`
		Category                  string   `json:"category"`
		Tags                      []string `json:"tags"`
		JobType                   string   `json:"job_type"`
		PublicationDate           string   `json:"publication_date"`
		CandidateRequiredLocation string   `json:"candidate_required_location"`
		Salary                    string   `json:"salary"`
		Description               string   `json:"description"`
	} `json:"jobs"`
}

func (s *RemotiveScraper) FetchJobs() ([]model.Job, error) {
	req, err := http.NewRequest("GET", "https://remotive.com/api/remote-jobs?limit=100", nil)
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

	var parsed remotiveResp
	if err := json.Unmarshal(body, &parsed); err != nil {
		return nil, err
	}

	var jobs []model.Job
	for _, item := range parsed.Jobs {
		rawID := fmt.Sprintf("%d", item.ID)
		if rawID == "0" || strings.TrimSpace(item.Title) == "" {
			continue
		}

		loc := strings.TrimSpace(item.CandidateRequiredLocation)
		if loc == "" {
			loc = "Remote"
		} else if !strings.Contains(strings.ToLower(loc), "remote") {
			loc = "Remote (" + loc + ")"
		}

		var logo *string
		if l := strings.TrimSpace(item.CompanyLogo); l != "" {
			logo = &l
		}

		var industry *string
		if c := strings.TrimSpace(item.Category); c != "" {
			industry = &c
		}

		var salary *string
		if sal := strings.TrimSpace(item.Salary); sal != "" {
			salary = &sal
		}

		workType := utils.FormatJobType(item.JobType)
		postedAt := time.Now().UTC().Format("2006-01-02")
		if len(item.PublicationDate) >= 10 {
			postedAt = item.PublicationDate[:10]
		}

		var jobDesc *string
		if cl := utils.CleanDescription(item.Description); cl != "" {
			jobDesc = &cl
		}

		jobs = append(jobs, model.Job{
			RawID:           rawID,
			Source:          s.SourceName(),
			Title:           utils.SanitizeText(item.Title),
			Company:         utils.SanitizeText(item.CompanyName),
			LogoURL:         logo,
			CompanyIndustry: industry,
			Location:        utils.SanitizeText(loc),
			Salary:          salary,
			WorkType:        &workType,
			WorkMode:        "Remote",
			PostedAt:        postedAt,
			Skills:          item.Tags,
			JobDescription:  jobDesc,
			URL:             item.URL,
			ScrapedAt:       time.Now().UTC().Format(time.RFC3339),
		})
	}

	return jobs, nil
}
