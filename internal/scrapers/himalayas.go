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

type HimalayasScraper struct {
	*BaseClient
	cfg *config.Config
}

func NewHimalayasScraper(cfg *config.Config) *HimalayasScraper {
	return &HimalayasScraper{
		BaseClient: NewBaseClient(15*time.Second, 0),
		cfg:        cfg,
	}
}

func (s *HimalayasScraper) SourceName() string {
	return "Himalayas"
}

func (s *HimalayasScraper) SetSeenIDs(seen map[string]bool) {
	s.SeenIDs = seen
}

type himalayasResp struct {
	Jobs []struct {
		Title                string   `json:"title"`
		CompanyName          string   `json:"companyName"`
		CompanyLogo          string   `json:"companyLogo"`
		EmploymentType       string   `json:"employmentType"`
		MinSalary            *float64 `json:"minSalary"`
		MaxSalary            *float64 `json:"maxSalary"`
		Currency             string   `json:"currency"`
		Seniority            []string `json:"seniority"`
		LocationRestrictions []string `json:"locationRestrictions"`
		ParentCategories     []string `json:"parentCategories"`
		Categories           []string `json:"categories"`
		Description          string   `json:"description"`
		PubDate              int64    `json:"pubDate"`
		ExpiryDate           int64    `json:"expiryDate"`
		ApplicationLink      string   `json:"applicationLink"`
		GUID                 string   `json:"guid"`
	} `json:"jobs"`
}

func (s *HimalayasScraper) FetchJobs() ([]model.Job, error) {
	req, err := http.NewRequest("GET", "https://himalayas.app/jobs/api?limit=50", nil)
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

	var parsed himalayasResp
	if err := json.Unmarshal(body, &parsed); err != nil {
		return nil, err
	}

	var jobs []model.Job
	for _, item := range parsed.Jobs {
		rawID := strings.TrimSpace(item.GUID)
		if rawID == "" {
			rawID = strings.TrimSpace(item.ApplicationLink)
		}
		if rawID == "" || strings.TrimSpace(item.Title) == "" {
			continue
		}

		loc := "Remote (Worldwide)"
		if len(item.LocationRestrictions) > 0 {
			loc = "Remote (" + strings.Join(item.LocationRestrictions, ", ") + ")"
		}

		var logo *string
		if l := strings.TrimSpace(item.CompanyLogo); l != "" {
			logo = &l
		}

		var industry *string
		if len(item.ParentCategories) > 0 && item.ParentCategories[0] != "" {
			ind := item.ParentCategories[0]
			industry = &ind
		}

		var salMin, salMax *int
		if item.MinSalary != nil && *item.MinSalary > 0 {
			v := int(*item.MinSalary)
			salMin = &v
		}
		if item.MaxSalary != nil && *item.MaxSalary > 0 {
			v := int(*item.MaxSalary)
			salMax = &v
		}
		var salCurr *string
		if (salMin != nil || salMax != nil) && item.Currency != "" {
			c := item.Currency
			salCurr = &c
		}

		var exp *string
		if len(item.Seniority) > 0 && item.Seniority[0] != "" {
			e := strings.Join(item.Seniority, ", ")
			exp = &e
		}

		workType := utils.FormatJobType(item.EmploymentType)
		postedAt := time.Now().UTC().Format("2006-01-02")
		if item.PubDate > 0 {
			postedAt = time.Unix(item.PubDate, 0).UTC().Format("2006-01-02")
		}

		var appDeadline *string
		if item.ExpiryDate > 0 {
			d := time.Unix(item.ExpiryDate, 0).UTC().Format("2006-01-02")
			appDeadline = &d
		}

		var jobDesc *string
		if cl := utils.CleanDescription(item.Description); cl != "" {
			jobDesc = &cl
		}

		jobURL := item.GUID
		if jobURL == "" {
			jobURL = item.ApplicationLink
		}

		jobs = append(jobs, model.Job{
			RawID:               rawID,
			Source:              s.SourceName(),
			Title:               utils.SanitizeText(item.Title),
			Company:             utils.SanitizeText(item.CompanyName),
			LogoURL:             logo,
			CompanyIndustry:     industry,
			Location:            utils.SanitizeText(loc),
			SalaryMin:           salMin,
			SalaryMax:           salMax,
			SalaryCurrency:      salCurr,
			WorkType:            &workType,
			WorkMode:            "Remote",
			PostedAt:            postedAt,
			ApplicationDeadline: appDeadline,
			Experience:          exp,
			Skills:              item.Categories,
			JobDescription:      jobDesc,
			URL:                 jobURL,
			ScrapedAt:           time.Now().UTC().Format(time.RFC3339),
		})
	}

	return jobs, nil
}
