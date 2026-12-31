package sites

import "magpie/internal/core/scraper"

// All returns all built-in scraping sites in default order.
func All() []scraper.Site {
	return []scraper.Site{
		NewJavDBSite(),
		NewJavBusSite(),
		NewJav321Site(),
	}
}
