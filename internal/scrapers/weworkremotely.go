package scrapers

import (
	"encoding/xml"
	"fmt"
	"net/http"
	"strings"
	"time"

	"lokerscraper-surabaya/internal/config"
	"lokerscraper-surabaya/internal/model"
	"lokerscraper-surabaya/internal/utils"
)

type WeWorkRemotelyScraper struct {
	*BaseClient
	cfg *config.Config
}

func NewWeWorkRemotelyScraper(cfg *config.Config) *WeWorkRemotelyScraper {
	return &WeWorkRemotelyScraper{
		BaseClient: NewBaseClient(20*time.Second, 0),
		cfg:        cfg,
	}
}

func (s *WeWorkRemotelyScraper) SourceName() string {
	return "WeWorkRemotely"
}

func (s *WeWorkRemotelyScraper) SetSeenIDs(seen map[string]bool) {
	s.SeenIDs = seen
}

type wwrRSS struct {
	Channel struct {
		Items []struct {
			Title       string `xml:"title"`
			Link        string `xml:"link"`
			GUID        string `xml:"guid"`
			PubDate     string `xml:"pubDate"`
			Region      string `xml:"region"`
			Category    string `xml:"category"`
			Type        string `xml:"type"`
			Skills      string `xml:"skills"`
			Description string `xml:"description"`
			Media       struct {
				URL string `xml:"url,attr"`
			} `xml:"content"`
		} `xml:"item"`
	} `xml:"channel"`
}

func (s *WeWorkRemotelyScraper) FetchJobs() ([]model.Job, error) {
	req, err := http.NewRequest("GET", "https://weworkremotely.com/remote-jobs.rss", nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", DefaultUserAgent)
	req.Header.Set("Accept", "application/rss+xml, application/xml, text/xml")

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

	var feed wwrRSS
	if err := xml.Unmarshal(body, &feed); err != nil {
		return nil, err
	}

	var jobs []model.Job
	for _, item := range feed.Channel.Items {
		rawID := strings.TrimSpace(item.GUID)
		if rawID == "" {
			rawID = strings.TrimSpace(item.Link)
		}
		if rawID == "" {
			continue
		}

		// WWR titles are formatted as "Company: Job Title"
		company := "Unknown"
		title := strings.TrimSpace(item.Title)
		if parts := strings.SplitN(title, ":", 2); len(parts) == 2 {
			company = strings.TrimSpace(parts[0])
			title = strings.TrimSpace(parts[1])
		}
		if title == "" {
			continue
		}

		loc := strings.TrimSpace(item.Region)
		if loc == "" {
			loc = "Remote"
		} else if !strings.Contains(strings.ToLower(loc), "remote") {
			loc = "Remote (" + loc + ")"
		}

		var logo *string
		if l := strings.TrimSpace(item.Media.URL); l != "" {
			logo = &l
		}

		var industry *string
		if c := strings.TrimSpace(item.Category); c != "" {
			industry = &c
		}

		workType := utils.FormatJobType(item.Type)
		postedAt := time.Now().UTC().Format("2006-01-02")
		if item.PubDate != "" {
			if t, err := time.Parse(time.RFC1123Z, item.PubDate); err == nil {
				postedAt = t.UTC().Format("2006-01-02")
			} else if t, err := time.Parse(time.RFC1123, item.PubDate); err == nil {
				postedAt = t.UTC().Format("2006-01-02")
			}
		}

		var skills []string
		for _, sk := range strings.Split(item.Skills, ",") {
			if st := strings.TrimSpace(sk); st != "" {
				skills = append(skills, st)
			}
		}

		var jobDesc *string
		if cl := utils.CleanDescription(item.Description); cl != "" {
			jobDesc = &cl
		}

		jobs = append(jobs, model.Job{
			RawID:           rawID,
			Source:          s.SourceName(),
			Title:           utils.SanitizeText(title),
			Company:         utils.SanitizeText(company),
			LogoURL:         logo,
			CompanyIndustry: industry,
			Location:        utils.SanitizeText(loc),
			WorkType:        &workType,
			WorkMode:        "Remote",
			PostedAt:        postedAt,
			Skills:          skills,
			JobDescription:  jobDesc,
			URL:             strings.TrimSpace(item.Link),
			ScrapedAt:       time.Now().UTC().Format(time.RFC3339),
		})
	}

	return jobs, nil
}
