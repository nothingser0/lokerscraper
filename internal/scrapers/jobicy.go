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

type JobicyScraper struct {
	*BaseClient
	cfg *config.Config
}

func NewJobicyScraper(cfg *config.Config) *JobicyScraper {
	return &JobicyScraper{
		BaseClient: NewBaseClient(15*time.Second, 0),
		cfg:        cfg,
	}
}

func (s *JobicyScraper) SourceName() string {
	return "Jobicy"
}

func (s *JobicyScraper) SetSeenIDs(seen map[string]bool) {
	s.SeenIDs = seen
}

type jobicyResp struct {
	Jobs []struct {
		ID             int      `json:"id"`
		URL            string   `json:"url"`
		JobTitle       string   `json:"jobTitle"`
		CompanyName    string   `json:"companyName"`
		CompanyLogo    string   `json:"companyLogo"`
		JobIndustry    []string `json:"jobIndustry"`
		JobType        []string `json:"jobType"`
		JobGeo         string   `json:"jobGeo"`
		JobLevel       string   `json:"jobLevel"`
		JobDescription string   `json:"jobDescription"`
		PubDate        string   `json:"pubDate"`
		SalaryMin      *int     `json:"salaryMin"`
		SalaryMax      *int     `json:"salaryMax"`
		SalaryCurrency string   `json:"salaryCurrency"`
	} `json:"jobs"`
}

func (s *JobicyScraper) FetchJobs() ([]model.Job, error) {
	req, err := http.NewRequest("GET", "https://jobicy.com/api/v2/remote-jobs?count=50", nil)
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

	var parsed jobicyResp
	if err := json.Unmarshal(body, &parsed); err != nil {
		return nil, err
	}

	var jobs []model.Job
	for _, item := range parsed.Jobs {
		rawID := fmt.Sprintf("%d", item.ID)
		if rawID == "0" || strings.TrimSpace(item.JobTitle) == "" {
			continue
		}

		loc := strings.TrimSpace(item.JobGeo)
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
		if len(item.JobIndustry) > 0 && item.JobIndustry[0] != "" {
			ind := strings.Join(item.JobIndustry, ", ")
			industry = &ind
		}

		rawType := "Full-time"
		if len(item.JobType) > 0 && item.JobType[0] != "" {
			rawType = item.JobType[0]
		}
		workType := utils.FormatJobType(rawType)

		var exp *string
		if lvl := strings.TrimSpace(item.JobLevel); lvl != "" && !strings.EqualFold(lvl, "Any") {
			exp = &lvl
		}

		var salCurr *string
		if (item.SalaryMin != nil || item.SalaryMax != nil) && item.SalaryCurrency != "" {
			c := item.SalaryCurrency
			salCurr = &c
		}

		postedAt := time.Now().UTC().Format("2006-01-02")
		if len(item.PubDate) >= 10 {
			postedAt = item.PubDate[:10]
		}

		var jobDesc *string
		if cl := utils.CleanDescription(item.JobDescription); cl != "" {
			jobDesc = &cl
		}

		jobs = append(jobs, model.Job{
			RawID:           rawID,
			Source:          s.SourceName(),
			Title:           utils.SanitizeText(item.JobTitle),
			Company:         utils.SanitizeText(item.CompanyName),
			LogoURL:         logo,
			CompanyIndustry: industry,
			Location:        utils.SanitizeText(loc),
			SalaryMin:       item.SalaryMin,
			SalaryMax:       item.SalaryMax,
			SalaryCurrency:  salCurr,
			WorkType:        &workType,
			WorkMode:        "Remote",
			PostedAt:        postedAt,
			Experience:      exp,
			JobDescription:  jobDesc,
			URL:             item.URL,
			ScrapedAt:       time.Now().UTC().Format(time.RFC3339),
		})
	}

	return jobs, nil
}
