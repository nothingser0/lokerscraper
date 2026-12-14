package scrapers

import (
	"bytes"
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"strings"
	"time"

	"lokerscraper-surabaya/internal/config"
	"lokerscraper-surabaya/internal/model"
	"lokerscraper-surabaya/internal/utils"
)

const jobStreetGraphQLURL = "https://id.jobstreet.com/graphql"

const jobStreetSearchQuery = `
query JobSearchV6($params: JobSearchV6QueryInput!) {
  jobSearchV6(params: $params) {
    totalCount
    data {
      id
      title
      teaser
      bulletPoints
      salaryLabel
      workTypes
      listingDate {
        dateTimeUtc
      }
      advertiser {
        description
      }
      branding {
        serpLogoUrl
      }
      classifications {
        classification {
          description
        }
      }
      locations {
        label
      }
      workArrangements {
        data {
          id
          label {
            text
          }
        }
      }
    }
  }
}`

const jobStreetDetailQuery = `
query JobDetails($id: ID!) {
  jobDetails(id: $id) {
    job {
      id
      content
      expiresAt {
        dateTimeUtc
      }
    }
  }
}`

type jobStreetSearchResp struct {
	Data struct {
		JobSearchV6 struct {
			TotalCount int `json:"totalCount"`
			Data       []struct {
				ID           string   `json:"id"`
				Title        string   `json:"title"`
				Teaser       string   `json:"teaser"`
				BulletPoints []string `json:"bulletPoints"`
				SalaryLabel  string   `json:"salaryLabel"`
				WorkTypes    []string `json:"workTypes"`
				ListingDate  *struct {
					DateTimeUtc string `json:"dateTimeUtc"`
				} `json:"listingDate"`
				Advertiser *struct {
					Description string `json:"description"`
				} `json:"advertiser"`
				Branding *struct {
					SerpLogoUrl string `json:"serpLogoUrl"`
				} `json:"branding"`
				Classifications []struct {
					Classification *struct {
						Description string `json:"description"`
					} `json:"classification"`
				} `json:"classifications"`
				Locations []struct {
					Label string `json:"label"`
				} `json:"locations"`
				WorkArrangements *struct {
					Data []struct {
						ID    string `json:"id"`
						Label *struct {
							Text string `json:"text"`
						} `json:"label"`
					} `json:"data"`
				} `json:"workArrangements"`
			} `json:"data"`
		} `json:"jobSearchV6"`
	} `json:"data"`
	Errors []struct {
		Message string `json:"message"`
	} `json:"errors"`
}

type jobStreetDetailResp struct {
	Data struct {
		JobDetails struct {
			Job *struct {
				ID        string `json:"id"`
				Content   string `json:"content"`
				ExpiresAt *struct {
					DateTimeUtc string `json:"dateTimeUtc"`
				} `json:"expiresAt"`
			} `json:"job"`
		} `json:"jobDetails"`
	} `json:"data"`
}

type JobStreetScraper struct {
	*BaseClient
	cfg *config.Config
}

func NewJobStreetScraper(cfg *config.Config) *JobStreetScraper {
	return &JobStreetScraper{
		BaseClient: NewBaseClient(12*time.Second, 400*time.Millisecond),
		cfg:        cfg,
	}
}

func (s *JobStreetScraper) SourceName() string {
	return "JobStreet"
}

func (s *JobStreetScraper) SetSeenIDs(seen map[string]bool) {
	s.SeenIDs = seen
}

func (s *JobStreetScraper) matchesKeywords(title string) bool {
	if len(s.cfg.Keywords) == 0 {
		return true
	}
	titleLower := strings.ToLower(title)
	for _, kw := range s.cfg.Keywords {
		if strings.Contains(titleLower, strings.ToLower(kw)) {
			return true
		}
	}
	return false
}

func (s *JobStreetScraper) doGraphQL(query string, variables map[string]interface{}, out interface{}) error {
	payload, err := json.Marshal(map[string]interface{}{
		"query":     query,
		"variables": variables,
	})
	if err != nil {
		return err
	}

	req, err := http.NewRequest("POST", jobStreetGraphQLURL, bytes.NewReader(payload))
	if err != nil {
		return err
	}
	req.Header.Set("User-Agent", DefaultUserAgent)
	req.Header.Set("Accept", "application/json")
	req.Header.Set("Content-Type", "application/json")

	resp, err := s.DoRequest(req)
	if err != nil {
		return err
	}
	body, readErr := ReadBody(resp)
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("HTTP %d", resp.StatusCode)
	}
	if readErr != nil {
		return readErr
	}

	return json.Unmarshal(body, out)
}

func (s *JobStreetScraper) fetchJobDetail(rawID string) (string, *string) {
	var parsed jobStreetDetailResp
	err := s.doGraphQL(jobStreetDetailQuery, map[string]interface{}{
		"id": rawID,
	}, &parsed)
	if err != nil || parsed.Data.JobDetails.Job == nil {
		return "", nil
	}

	job := parsed.Data.JobDetails.Job
	var deadline *string
	if job.ExpiresAt != nil && len(job.ExpiresAt.DateTimeUtc) >= 10 {
		val := job.ExpiresAt.DateTimeUtc[:10]
		deadline = &val
	}

	jobDesc := utils.CleanDescription(job.Content)
	return jobDesc, deadline
}

func (s *JobStreetScraper) FetchJobs() ([]model.Job, error) {
	var scrapedJobs []model.Job
	seenJobIDs := make(map[string]bool)
	locs := s.cfg.Locations
	if len(locs) == 0 {
		locs = []string{"Surabaya"}
	}

	successCount := 0
	var lastErr error

	for _, loc := range locs {
		for _, kw := range s.cfg.Keywords {
			var parsed jobStreetSearchResp
			err := s.doGraphQL(jobStreetSearchQuery, map[string]interface{}{
				"params": map[string]interface{}{
					"siteKey":  "ID",
					"locale":   "en-ID",
					"where":    loc,
					"keywords": kw,
					"pageSize": 20,
				},
			}, &parsed)
			if err != nil {
				log.Printf("[JobStreet] Request error for loc %q keyword %q: %v", loc, kw, err)
				lastErr = err
				continue
			}
			if len(parsed.Errors) > 0 {
				log.Printf("[JobStreet] GraphQL error for loc %q keyword %q: %s", loc, kw, parsed.Errors[0].Message)
				lastErr = fmt.Errorf("graphql error: %s", parsed.Errors[0].Message)
				continue
			}
			successCount++

			for _, job := range parsed.Data.JobSearchV6.Data {
				rawID := strings.TrimSpace(job.ID)
				if rawID == "" || seenJobIDs[rawID] {
					continue
				}

				title := strings.TrimSpace(job.Title)
				if title == "" {
					title = "Untitled"
				}

				company := "Unknown"
				if job.Advertiser != nil && strings.TrimSpace(job.Advertiser.Description) != "" {
					company = job.Advertiser.Description
				}

				var logoURL *string
				if job.Branding != nil && strings.TrimSpace(job.Branding.SerpLogoUrl) != "" {
					u := job.Branding.SerpLogoUrl
					logoURL = &u
				}

				var companyIndustry *string
				if len(job.Classifications) > 0 && job.Classifications[0].Classification != nil {
					if d := strings.TrimSpace(job.Classifications[0].Classification.Description); d != "" {
						companyIndustry = &d
					}
				}

				locationStr := loc
				if len(job.Locations) > 0 && strings.TrimSpace(job.Locations[0].Label) != "" {
					locationStr = job.Locations[0].Label
				}

				salMin, salMax := utils.ParseSalaryLabel(job.SalaryLabel)
				var salCurr *string
				if salMin != nil || salMax != nil {
					curr := "IDR"
					salCurr = &curr
				}

				rawType := "Full-time"
				if len(job.WorkTypes) > 0 && strings.TrimSpace(job.WorkTypes[0]) != "" {
					rawType = job.WorkTypes[0]
				}
				workType := utils.FormatJobType(rawType)

				workMode := "On-site"
				if job.WorkArrangements != nil {
					for _, wa := range job.WorkArrangements.Data {
						if wa.Label == nil {
							continue
						}
						lbl := strings.ToLower(wa.Label.Text)
						if strings.Contains(lbl, "remote") || strings.Contains(lbl, "jarak jauh") {
							workMode = "Remote"
						} else if strings.Contains(lbl, "hybrid") || strings.Contains(lbl, "hibrida") {
							workMode = "Hybrid"
						}
					}
				}

				postedAt := time.Now().UTC().Format("2006-01-02")
				if job.ListingDate != nil && len(job.ListingDate.DateTimeUtc) >= 10 {
					postedAt = job.ListingDate.DateTimeUtc[:10]
				}

				var jobDesc *string
				var appDeadline *string
				if s.matchesKeywords(title) && !s.IsSeen(s.SourceName(), rawID) {
					dDesc, dLine := s.fetchJobDetail(rawID)
					if dDesc != "" {
						jobDesc = &dDesc
					}
					appDeadline = dLine
				}

				if jobDesc == nil {
					var parts []string
					if t := strings.TrimSpace(job.Teaser); t != "" {
						parts = append(parts, t)
					}
					for _, b := range job.BulletPoints {
						if bt := strings.TrimSpace(b); bt != "" {
							parts = append(parts, "• "+bt)
						}
					}
					if len(parts) > 0 {
						jStr := strings.Join(parts, "\n\n")
						jobDesc = &jStr
					}
				}

				jobURL := fmt.Sprintf("https://id.jobstreet.com/job/%s", rawID)
				scrapedJobs = append(scrapedJobs, model.Job{
					RawID:               rawID,
					Source:              s.SourceName(),
					Title:               utils.SanitizeText(title),
					Company:             utils.SanitizeText(company),
					LogoURL:             logoURL,
					CompanyIndustry:     companyIndustry,
					Location:            utils.SanitizeText(locationStr),
					SalaryMin:           salMin,
					SalaryMax:           salMax,
					SalaryCurrency:      salCurr,
					WorkType:            &workType,
					WorkMode:            workMode,
					PostedAt:            postedAt,
					ApplicationDeadline: appDeadline,
					JobDescription:      jobDesc,
					URL:                 jobURL,
					ScrapedAt:           time.Now().UTC().Format(time.RFC3339),
				})

				seenJobIDs[rawID] = true
			}
		}
	}

	if successCount == 0 && lastErr != nil {
		return nil, lastErr
	}

	return scrapedJobs, nil
}
