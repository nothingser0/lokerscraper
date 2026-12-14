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

type LokerIDScraper struct {
	*BaseClient
	cfg *config.Config
}

func NewLokerIDScraper(cfg *config.Config) *LokerIDScraper {
	return &LokerIDScraper{
		BaseClient: NewBaseClient(15*time.Second, 400*time.Millisecond),
		cfg:        cfg,
	}
}

func (s *LokerIDScraper) SourceName() string {
	return "LokerID"
}

func (s *LokerIDScraper) SetSeenIDs(seen map[string]bool) {
	s.SeenIDs = seen
}

func (s *LokerIDScraper) FetchJobs() ([]model.Job, error) {
	var scrapedJobs []model.Job
	seenJobIDs := make(map[string]bool)

	locs := s.cfg.Locations
	if len(locs) == 0 {
		locs = []string{"surabaya"}
	}

	for _, loc := range locs {
		for _, kw := range s.cfg.Keywords {
			pageURL := fmt.Sprintf("https://www.loker.id/cari-lowongan-kerja?q=%s&lokasi=%s",
				url.QueryEscape(kw), url.QueryEscape(loc))
			if strings.EqualFold(strings.TrimSpace(loc), "remote") {
				pageURL = fmt.Sprintf("https://www.loker.id/cari-lowongan-kerja?q=%s", url.QueryEscape(kw+" remote"))
			}

			req, err := http.NewRequest("GET", pageURL, nil)
			if err != nil {
				continue
			}
			req.Header.Set("User-Agent", DefaultUserAgent)
			req.Header.Set("Accept", "text/html,application/xhtml+xml")

			resp, err := s.DoRequest(req)
			if err != nil {
				log.Printf("[LokerID] Request error for loc %q kw %q: %v", loc, kw, err)
				continue
			}
			body, readErr := ReadBody(resp)
			if resp.StatusCode != http.StatusOK || readErr != nil {
				continue
			}

			htmlStr := string(body)
			const marker = "window.__remixContext = "
			idx := strings.Index(htmlStr, marker)
			if idx == -1 {
				continue
			}

			var remixCtx map[string]interface{}
			dec := json.NewDecoder(strings.NewReader(htmlStr[idx+len(marker):]))
			if err := dec.Decode(&remixCtx); err != nil {
				continue
			}

			state, _ := remixCtx["state"].(map[string]interface{})
			loaderData, _ := state["loaderData"].(map[string]interface{})
			for _, routeVal := range loaderData {
				routeMap, ok := routeVal.(map[string]interface{})
				if !ok {
					continue
				}
				jobsRaw, ok := routeMap["jobs"].([]interface{})
				if !ok {
					continue
				}
				for _, item := range jobsRaw {
					job, ok := item.(map[string]interface{})
					if !ok {
						continue
					}

					rawID := fmt.Sprintf("%v", job["id"])
					if rawID == "" || rawID == "<nil>" || seenJobIDs[rawID] {
						continue
					}

					title, _ := job["title"].(string)
					if strings.TrimSpace(title) == "" {
						continue
					}

					company, _ := job["company_name"].(string)
					if strings.TrimSpace(company) == "" {
						company = "Unknown"
					}

					var logoURL *string
					if l, ok := job["company_logo"].(string); ok && l != "" {
						logoURL = &l
					}

					var industry *string
					if cat, ok := job["category"].(string); ok && cat != "" {
						industry = &cat
					}

					locStr, _ := job["location"].(string)
					if strings.TrimSpace(locStr) == "" {
						locStr = loc
					}

					isRemote, _ := job["is_remote"].(bool)
					workMode := "On-site"
					if isRemote {
						workMode = "Remote"
					} else if locType, ok := job["job_location_type"].(map[string]interface{}); ok {
						if n, ok := locType["name"].(string); ok {
							nl := strings.ToLower(n)
							if strings.Contains(nl, "remote") {
								workMode = "Remote"
							} else if strings.Contains(nl, "hybrid") {
								workMode = "Hybrid"
							}
						}
					}

					var salMin, salMax *int
					if sMin, ok := job["salary_min"].(float64); ok && sMin > 0 {
						v := int(sMin)
						salMin = &v
					}
					if sMax, ok := job["salary_max"].(float64); ok && sMax > 0 {
						v := int(sMax)
						salMax = &v
					}
					var salCurr *string
					if salMin != nil || salMax != nil {
						c := "IDR"
						salCurr = &c
					}
					var salStr *string
					if js, ok := job["job_salary"].(string); ok && strings.TrimSpace(js) != "" {
						salStr = &js
					}

					rawType, _ := job["job_type"].(string)
					workType := utils.FormatJobType(rawType)

					postedAt := time.Now().UTC().Format("2006-01-02")
					if pa, ok := job["published_at"].(string); ok && len(pa) >= 10 {
						postedAt = pa[:10]
					}

					var skills []string
					if jSkills, ok := job["job_skills"].([]interface{}); ok {
						for _, sk := range jSkills {
							if skMap, ok := sk.(map[string]interface{}); ok {
								if n, ok := skMap["name"].(string); ok && n != "" {
									skills = append(skills, n)
								}
							}
						}
					}

					slug, _ := job["slug"].(string)
					jobURL := fmt.Sprintf("https://www.loker.id/lowongan-kerja/%s.html", slug)
					if slug == "" {
						jobURL = pageURL
					}

					scrapedJobs = append(scrapedJobs, model.Job{
						RawID:           rawID,
						Source:          s.SourceName(),
						Title:           utils.SanitizeText(title),
						Company:         utils.SanitizeText(company),
						LogoURL:         logoURL,
						CompanyIndustry: industry,
						Location:        utils.SanitizeText(locStr),
						SalaryMin:       salMin,
						SalaryMax:       salMax,
						SalaryCurrency:  salCurr,
						Salary:          salStr,
						WorkType:        &workType,
						WorkMode:        workMode,
						PostedAt:        postedAt,
						Skills:          skills,
						URL:             jobURL,
						ScrapedAt:       time.Now().UTC().Format(time.RFC3339),
					})

					seenJobIDs[rawID] = true
				}
			}
		}
	}

	return scrapedJobs, nil
}
