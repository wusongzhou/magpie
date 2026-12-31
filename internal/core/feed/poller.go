package feed

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"net/url"
	"strings"
	"time"

	"github.com/PuerkitoBio/goquery"
	"github.com/mmcdole/gofeed"
	"gorm.io/gorm"

	"magpie/internal/core/parsing"
	"magpie/internal/core/scraper"
	"magpie/internal/model"
)

type FetchResult struct {
	TotalItems   int `json:"totalItems"`
	NewItems     int `json:"newItems"`
	QueuedScrape int `json:"queuedScrape"`
}

type ScrapeEnqueuer func(number string, sites []string, forceRefetch bool) (*model.Task, error)

type Poller struct {
	db            *gorm.DB
	enqueueScrape ScrapeEnqueuer
}

func NewPoller(db *gorm.DB, enqueueScrape ScrapeEnqueuer) *Poller {
	return &Poller{
		db:            db,
		enqueueScrape: enqueueScrape,
	}
}

type feedEntry struct {
	Key    string
	Title  string
	Link   string
	Number string
}

// MatchSiteCookies selects saved scraping cookies for native JavDB/JavBus page subscriptions.
func MatchSiteCookies(feedURL string, siteCookies map[string]string, siteMirrors map[string]string) map[string]string {
	u, err := url.Parse(strings.TrimSpace(feedURL))
	if err != nil {
		return nil
	}
	host := strings.ToLower(u.Hostname())
	if host == "" {
		return nil
	}

	matchesSite := func(siteName, keyword string) bool {
		if strings.Contains(host, keyword) {
			return true
		}
		if mirror := strings.TrimSpace(siteMirrors[siteName]); mirror != "" {
			if mu, mErr := url.Parse(mirror); mErr == nil && strings.EqualFold(mu.Hostname(), host) {
				return true
			}
		}
		return false
	}

	if matchesSite(scraper.SiteJavDB, "javdb") {
		cookies := scraper.ParseCookieString(siteCookies[scraper.SiteJavDB])
		if cookies["over18"] == "" {
			cookies["over18"] = "1"
		}
		return cookies
	}
	if matchesSite(scraper.SiteJavBus, "javbus") {
		cookies := scraper.ParseCookieString(siteCookies[scraper.SiteJavBus])
		if cookies["existmag"] == "" {
			cookies["existmag"] = "all"
		}
		return cookies
	}
	return nil
}

func (p *Poller) FetchFeed(ctx context.Context, f *model.Feed, client scraper.HTTPClient) (*FetchResult, error) {
	return p.FetchFeedWithCookies(ctx, f, client, nil)
}

func (p *Poller) FetchFeedWithCookies(ctx context.Context, f *model.Feed, client scraper.HTTPClient, cookies map[string]string) (*FetchResult, error) {
	if f == nil || strings.TrimSpace(f.URL) == "" {
		return nil, fmt.Errorf("订阅地址不能为空")
	}

	resp, err := client.Get(ctx, f.URL, nil, cookies)
	if err != nil {
		p.recordError(f.ID, err.Error())
		return nil, err
	}
	if resp.StatusCode >= 400 {
		errMsg := fmt.Sprintf("HTTP %d", resp.StatusCode)
		if scraper.IsCloudflareChallenge(resp) {
			errMsg = fmt.Sprintf("HTTP %d · 需 Cloudflare 验证", resp.StatusCode)
		}
		p.recordError(f.ID, errMsg)
		return nil, fmt.Errorf("获取订阅失败: %s", errMsg)
	}

	baseURL := strings.TrimSpace(resp.FinalURL)
	if baseURL == "" {
		baseURL = f.URL
	}

	var entries []feedEntry
	if parsed, rssErr := gofeed.NewParser().Parse(bytes.NewReader(resp.Body)); rssErr == nil {
		entries = make([]feedEntry, 0, len(parsed.Items))
		for _, item := range parsed.Items {
			key := strings.TrimSpace(item.GUID)
			if key == "" {
				key = strings.TrimSpace(item.Link)
			}
			if key == "" {
				key = strings.TrimSpace(item.Title)
			}
			if key == "" {
				continue
			}
			num := parsing.ExtractNumberFromText(item.Title)
			if num == "" && item.Link != "" {
				num = parsing.ExtractNumberFromText(item.Link)
			}
			if num != "" && !looksLikeCode(num) {
				num = ""
			}
			entries = append(entries, feedEntry{
				Key:    key,
				Title:  strings.TrimSpace(item.Title),
				Link:   strings.TrimSpace(item.Link),
				Number: num,
			})
		}
	} else {
		htmlEntries, htmlErr := parseHTMLFeedEntries(baseURL, resp.Body)
		if htmlErr != nil {
			p.recordError(f.ID, htmlErr.Error())
			return nil, htmlErr
		}
		if len(htmlEntries) == 0 {
			errMsg := fmt.Sprintf("解析 RSS/Atom 或网页列表失败: %v", rssErr)
			p.recordError(f.ID, errMsg)
			return nil, errors.New(errMsg)
		}
		entries = htmlEntries
	}

	res := &FetchResult{TotalItems: len(entries)}
	queuedNumbers := make(map[string]struct{})

	for _, entry := range entries {
		var existing model.FeedItem
		findErr := p.db.Where("feed_id = ? AND item_key = ?", f.ID, entry.Key).First(&existing).Error
		if findErr == nil {
			continue
		}
		if !errors.Is(findErr, gorm.ErrRecordNotFound) {
			continue
		}

		fi := model.FeedItem{
			FeedID:  f.ID,
			ItemKey: entry.Key,
			Title:   entry.Title,
			Link:    entry.Link,
			Number:  entry.Number,
		}
		if err := p.db.Create(&fi).Error; err != nil {
			continue
		}
		res.NewItems++

		if f.AutoScrape && entry.Number != "" && p.enqueueScrape != nil {
			fold := parsing.FoldNumber(entry.Number)
			if _, dup := queuedNumbers[fold]; dup {
				continue
			}
			// Skip scraping if metadata already exists.
			var existingMeta model.Metadata
			if err := p.db.Where("number = ? COLLATE NOCASE", entry.Number).First(&existingMeta).Error; errors.Is(err, gorm.ErrRecordNotFound) {
				if _, qErr := p.enqueueScrape(entry.Number, nil, false); qErr == nil {
					queuedNumbers[fold] = struct{}{}
					res.QueuedScrape++
				}
			}
		}
	}

	now := time.Now()
	_ = p.db.Model(&model.Feed{}).Where("id = ?", f.ID).Updates(map[string]any{
		"last_fetch_at": &now,
		"last_error":    "",
	}).Error

	return res, nil
}

func parseHTMLFeedEntries(baseURL string, body []byte) ([]feedEntry, error) {
	doc, err := goquery.NewDocumentFromReader(bytes.NewReader(body))
	if err != nil {
		return nil, err
	}

	var entries []feedEntry

	// JavBus listing / star / label / studio pages.
	doc.Find("a.movie-box").Each(func(_ int, a *goquery.Selection) {
		href, ok := a.Attr("href")
		if !ok || strings.TrimSpace(href) == "" {
			return
		}
		link := scraper.ResolveURL(baseURL, href)
		numRaw := scraper.CleanText(a.Find("div.photo-info date").First().Text())
		num := parsing.ExtractNumberFromText(numRaw)
		if num == "" || !looksLikeCode(num) {
			num = parsing.ExtractNumberFromText(link)
			if !looksLikeCode(num) {
				num = ""
			}
		}
		title, _ := a.Find("img").First().Attr("title")
		title = scraper.CleanText(title)
		if title == "" {
			title = scraper.CleanText(a.Find("div.photo-info span").First().Text())
		}
		if num != "" && title != "" && !strings.Contains(strings.ToUpper(title), strings.ToUpper(num)) {
			title = num + " " + title
		} else if title == "" {
			title = num
		}
		key := link
		if num != "" {
			key = "javbus:" + parsing.FoldNumber(num)
		}
		entries = append(entries, feedEntry{
			Key:    key,
			Title:  title,
			Link:   link,
			Number: num,
		})
	})
	if len(entries) > 0 {
		return entries, nil
	}

	// JavDB listing / actor / maker / series pages.
	dbBoxes := doc.Find("div.movie-list a.box")
	if dbBoxes.Length() == 0 {
		dbBoxes = doc.Find("a.box").FilterFunction(func(_ int, s *goquery.Selection) bool {
			return s.Find("div.video-title").Length() > 0
		})
	}
	dbBoxes.Each(func(_ int, a *goquery.Selection) {
		href, ok := a.Attr("href")
		if !ok || strings.TrimSpace(href) == "" {
			return
		}
		link := scraper.ResolveURL(baseURL, href)
		titleSel := a.Find("div.video-title").First()
		numRaw := scraper.CleanText(titleSel.Find("strong").First().Text())
		title := scraper.CleanText(titleSel.Text())
		if title == "" {
			title, _ = a.Attr("title")
			title = scraper.CleanText(title)
		}
		num := parsing.ExtractNumberFromText(numRaw)
		if num == "" || !looksLikeCode(num) {
			num = parsing.ExtractNumberFromText(title)
			if !looksLikeCode(num) {
				num = ""
			}
		}
		if title == "" {
			title = num
		}
		key := link
		if num != "" {
			key = "javdb:" + parsing.FoldNumber(num)
		}
		entries = append(entries, feedEntry{
			Key:    key,
			Title:  title,
			Link:   link,
			Number: num,
		})
	})
	if len(entries) > 0 {
		return entries, nil
	}

	lowerFinal := strings.ToLower(baseURL)
	bodyLower := strings.ToLower(string(body))
	if strings.Contains(lowerFinal, "/login") || strings.Contains(bodyLower, "users/sign_in") {
		return nil, errors.New("JavDB 页面需要登录 Cookie，请在「设置 → 站点凭证」中配置 JavDB Cookie")
	}

	return nil, nil
}

func (p *Poller) recordError(feedID uint, errMsg string) {
	now := time.Now()
	_ = p.db.Model(&model.Feed{}).Where("id = ?", feedID).Updates(map[string]any{
		"last_fetch_at": &now,
		"last_error":    errMsg,
	}).Error
}

func looksLikeCode(s string) bool {
	hasDigit := false
	hasSep := false
	for _, r := range s {
		if r >= '0' && r <= '9' {
			hasDigit = true
		}
		if r == '-' || r == '_' {
			hasSep = true
		}
	}
	return hasDigit && hasSep && len(s) <= 24
}
