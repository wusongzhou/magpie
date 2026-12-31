package sites

import "magpie/internal/core/scraper"

// All returns all 26 built-in scraping sites in default registration order.
func All() []scraper.Site {
	return []scraper.Site{
		// Core Censored / Multi-type
		NewDMMSite(),
		NewJavDBSite(),
		NewJavBusSite(),
		NewJav321Site(),
		NewJavLibrarySite(),
		NewXCitySite(),
		// Amateur
		NewMGStageSite(),
		// Uncensored Index & Studio Sites
		NewAVSOXSite(),
		NewOnePondoSite(),
		NewCaribbeanComSite(),
		NewTenMusumeSite(),
		NewPacoPacoMamaSite(),
		NewMuramuraSite(),
		NewHeyzoSite(),
		NewH4610Site(),
		NewC0930Site(),
		NewH0930Site(),
		NewKin8Site(),
		// FC2
		NewFC2Site(),
		NewFC2PPVDBSite(),
		NewFC2ClubSite(),
		// Chinese / Multi-language Aggregators
		NewAiravSite(),
		NewIqqtvSite(),
		NewFreeJavBTSite(),
		// Western & Hentai
		NewThePornDBSite(),
		NewGetchuSite(),
	}
}
