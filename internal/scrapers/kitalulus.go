package scrapers

import (
	"fmt"
	"log"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/PuerkitoBio/goquery"

	"lokerscraper-surabaya/internal/config"
	"lokerscraper-surabaya/internal/model"
	"lokerscraper-surabaya/internal/utils"
)

type KitaLulusScraper struct {
	*BaseClient
	cfg *config.Config
}

func NewKitaLulusScraper(cfg *config.Config) *KitaLulusScraper {
	return &KitaLulusScraper{
		BaseClient: NewBaseClient(15*time.Second, 400*time.Millisecond),
		cfg:        cfg,
	}
}

func (s *KitaLulusScraper) SourceName() string {
	return "KitaLulus"
}

func (s *KitaLulusScraper) SetSeenIDs(seen map[string]bool) {
	s.SeenIDs = seen
}

func (s *KitaLulusScraper) FetchJobs() ([]model.Job, error) {
	var scrapedJobs []model.Job
	seenJobIDs := make(map[string]bool)

	for _, kw := range s.cfg.Keywords {
		pageURL := fmt.Sprintf("https://www.kitalulus.com/lowongan?keyword=%s", url.QueryEscape(kw))
		req, err := http.NewRequest("GET", pageURL, nil)
		if err != nil {
			continue
		}
		req.Header.Set("User-Agent", DefaultUserAgent)
		req.Header.Set("Accept", "text/html,application/xhtml+xml")

		resp, err := s.DoRequest(req)
		if err != nil {
			log.Printf("[KitaLulus] Request error for keyword %q: %v", kw, err)
			continue
		}
		if resp.StatusCode != http.StatusOK {
			resp.Body.Close()
			continue
		}

		doc, err := goquery.NewDocumentFromReader(resp.Body)
		resp.Body.Close()
		if err != nil {
			continue
		}

		doc.Find("a[href^='/lowongan/detail/']").Each(func(i int, card *goquery.Selection) {
			href, _ := card.Attr("href")
			slug := strings.TrimPrefix(href, "/lowongan/detail/")
			slug = strings.Split(slug, "?")[0]
			if slug == "" || seenJobIDs[slug] {
				return
			}

			// Extract visible text lines from the job card
			var lines []string
			card.Find("h2, h3, p, span").Each(func(_ int, el *goquery.Selection) {
				if el.Children().Length() == 0 {
					t := strings.TrimSpace(el.Text())
					if t != "" {
						lines = append(lines, t)
					}
				}
			})

			title := strings.TrimSpace(card.Find("h2, h3").First().Text())
			if title == "" && len(lines) > 0 {
				title = lines[0]
			}
			if title == "" {
				return
			}

			company := "Unknown"
			locStr := "Indonesia"
			for _, l := range lines {
				if strings.EqualFold(l, title) {
					continue
				}
				ll := strings.ToLower(l)
				if strings.Contains(ll, "rp") || strings.Contains(ll, "hari") || strings.Contains(ll, "jam") || strings.Contains(ll, "lulus") {
					continue
				}
				if company == "Unknown" {
					company = l
					continue
				}
				for _, cfgLoc := range s.cfg.Locations {
					if strings.Contains(ll, strings.ToLower(cfgLoc)) {
						locStr = l
						break
					}
				}
			}

			workMode := "On-site"
			cardTextLower := strings.ToLower(card.Text())
			if strings.Contains(cardTextLower, "remote") || strings.Contains(cardTextLower, "wfh") {
				workMode = "Remote"
			} else if strings.Contains(cardTextLower, "hybrid") {
				workMode = "Hybrid"
			}

			workType := "Full-time"
			scrapedJobs = append(scrapedJobs, model.Job{
				RawID:     slug,
				Source:    s.SourceName(),
				Title:     utils.SanitizeText(title),
				Company:   utils.SanitizeText(company),
				Location:  utils.SanitizeText(locStr),
				WorkType:  &workType,
				WorkMode:  workMode,
				PostedAt:  time.Now().UTC().Format("2006-01-02"),
				URL:       "https://www.kitalulus.com" + href,
				ScrapedAt: time.Now().UTC().Format(time.RFC3339),
			})

			seenJobIDs[slug] = true
		})
	}

	return scrapedJobs, nil
}
