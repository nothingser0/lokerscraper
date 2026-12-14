package scrapers

import (
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"net/url"
	"strings"
	"time"

	"lokerscraper-surabaya/internal/config"
	"lokerscraper-surabaya/internal/model"
	"lokerscraper-surabaya/internal/utils"
)

type KarirhubScraper struct {
	*BaseClient
	cfg *config.Config
}

func NewKarirhubScraper(cfg *config.Config) *KarirhubScraper {
	return &KarirhubScraper{
		BaseClient: NewBaseClient(15*time.Second, 300*time.Millisecond),
		cfg:        cfg,
	}
}

func (s *KarirhubScraper) SourceName() string {
	return "Karirhub"
}

func (s *KarirhubScraper) SetSeenIDs(seen map[string]bool) {
	s.SeenIDs = seen
}

type karirhubResp struct {
	Data []struct {
		ID                string  `json:"id"`
		Title             string  `json:"title"`
		CityName          string  `json:"city_name"`
		CompanyName       string  `json:"company_name"`
		CompanyLogoURI    string  `json:"company_logo_uri"`
		PublishedAt       int64   `json:"published_at"`
		ExpiresAt         int64   `json:"expires_at"`
		MinSalaryAmount   float64 `json:"min_salary_amount"`
		MaxSalaryAmount   float64 `json:"max_salary_amount"`
		MinSalaryCurrency string  `json:"min_salary_currency"`
		JobTypeName       string  `json:"job_type_name"`
		IndustryName      string  `json:"industry_name"`
		PlatformLink      string   `json:"platform_link"`
		Skills            []string `json:"skills"`
	} `json:"data"`
}

func (s *KarirhubScraper) FetchJobs() ([]model.Job, error) {
	var scrapedJobs []model.Job
	seenJobIDs := make(map[string]bool)

	for _, kw := range s.cfg.Keywords {
		apiURL := fmt.Sprintf("https://api.kemnaker.go.id/karirhub/catalogue/v1/industrial-vacancies?limit=25&keyword=%s",
			url.QueryEscape(kw))

		req, err := http.NewRequest("GET", apiURL, nil)
		if err != nil {
			continue
		}
		req.Header.Set("User-Agent", DefaultUserAgent)
		req.Header.Set("Accept", "application/json")

		resp, err := s.DoRequest(req)
		if err != nil {
			log.Printf("[Karirhub] Request error for keyword %q: %v", kw, err)
			continue
		}
		body, readErr := ReadBody(resp)
		if resp.StatusCode != http.StatusOK || readErr != nil {
			continue
		}

		var parsed karirhubResp
		if err := json.Unmarshal(body, &parsed); err != nil {
			log.Printf("[Karirhub] JSON unmarshal error for keyword %q: %v", kw, err)
			continue
		}

		for _, item := range parsed.Data {
			if item.ID == "" || seenJobIDs[item.ID] || strings.TrimSpace(item.Title) == "" {
				continue
			}

			company := strings.TrimSpace(item.CompanyName)
			if company == "" {
				company = "Unknown"
			}

			var logo *string
			if l := strings.TrimSpace(item.CompanyLogoURI); l != "" {
				logo = &l
			}

			var industry *string
			if ind := strings.TrimSpace(item.IndustryName); ind != "" {
				industry = &ind
			}

			loc := strings.TrimSpace(item.CityName)
			if loc == "" {
				loc = "Indonesia"
			}

			var salMin, salMax *int
			if item.MinSalaryAmount > 0 {
				v := int(item.MinSalaryAmount)
				salMin = &v
			}
			if item.MaxSalaryAmount > 0 {
				v := int(item.MaxSalaryAmount)
				salMax = &v
			}
			var salCurr *string
			if salMin != nil || salMax != nil {
				c := item.MinSalaryCurrency
				if c == "" {
					c = "IDR"
				}
				salCurr = &c
			}

			workType := utils.FormatJobType(item.JobTypeName)
			workMode := "On-site"
			if strings.Contains(strings.ToLower(item.Title), "remote") {
				workMode = "Remote"
			}

			postedAt := time.Now().UTC().Format("2006-01-02")
			if item.PublishedAt > 0 {
				postedAt = time.Unix(item.PublishedAt, 0).UTC().Format("2006-01-02")
			}

			var appDeadline *string
			if item.ExpiresAt > 0 {
				d := time.Unix(item.ExpiresAt, 0).UTC().Format("2006-01-02")
				appDeadline = &d
			}

			var skills []string
			for _, sk := range item.Skills {
				if st := strings.TrimSpace(sk); st != "" {
					skills = append(skills, st)
				}
			}

			jobURL := strings.TrimSpace(item.PlatformLink)
			if jobURL == "" {
				jobURL = fmt.Sprintf("https://karirhub.kemnaker.go.id/vacancies/%s", item.ID)
			}

			scrapedJobs = append(scrapedJobs, model.Job{
				RawID:               item.ID,
				Source:              s.SourceName(),
				Title:               utils.SanitizeText(item.Title),
				Company:             utils.SanitizeText(company),
				LogoURL:             logo,
				CompanyIndustry:     industry,
				Location:            utils.SanitizeText(loc),
				SalaryMin:           salMin,
				SalaryMax:           salMax,
				SalaryCurrency:      salCurr,
				WorkType:            &workType,
				WorkMode:            workMode,
				PostedAt:            postedAt,
				ApplicationDeadline: appDeadline,
				Skills:              skills,
				URL:                 jobURL,
				ScrapedAt:           time.Now().UTC().Format(time.RFC3339),
			})

			seenJobIDs[item.ID] = true
		}
	}

	return scrapedJobs, nil
}
