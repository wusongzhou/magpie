package organize

import (
	"bytes"
	"encoding/xml"
	"fmt"
	"sort"
	"strings"

	"magpie/internal/model"
)

type nfoActor struct {
	Name string `xml:"name"`
}

type nfoFanart struct {
	Thumb string `xml:"thumb,omitempty"`
}

type nfoMovie struct {
	XMLName       xml.Name   `xml:"movie"`
	Title         string     `xml:"title"`
	OriginalTitle string     `xml:"originaltitle,omitempty"`
	SortTitle     string     `xml:"sorttitle,omitempty"`
	Num           string     `xml:"num"`
	Plot          string     `xml:"plot,omitempty"`
	Outline       string     `xml:"outline,omitempty"`
	Premiered     string     `xml:"premiered,omitempty"`
	ReleaseDate   string     `xml:"releasedate,omitempty"`
	Year          string     `xml:"year,omitempty"`
	Runtime       int        `xml:"runtime,omitempty"`
	MPAA          string     `xml:"mpaa,omitempty"`
	Rating        string     `xml:"rating,omitempty"`
	Studio        string     `xml:"studio,omitempty"`
	Maker         string     `xml:"maker,omitempty"`
	Publisher     string     `xml:"publisher,omitempty"`
	Label         string     `xml:"label,omitempty"`
	Series        string     `xml:"series,omitempty"`
	Set           string     `xml:"set,omitempty"`
	Director      string     `xml:"director,omitempty"`
	Actors        []nfoActor `xml:"actor"`
	Tags          []string   `xml:"tag"`
	Genres        []string   `xml:"genre"`
	Poster        string     `xml:"poster,omitempty"`
	Thumb         string     `xml:"thumb,omitempty"`
	Fanart        *nfoFanart `xml:"fanart,omitempty"`
}

func formatDisplayTitle(number, title string) string {
	num := strings.TrimSpace(number)
	t := strings.TrimSpace(title)
	if t == "" {
		return num
	}
	if num == "" {
		return t
	}
	if strings.HasPrefix(strings.ToUpper(t), strings.ToUpper(num)) {
		return t
	}
	return num + " " + t
}

// GenerateNFO produces Kodi / Emby / Jellyfin compatible <movie> NFO XML bytes.
func GenerateNFO(meta *model.Metadata) ([]byte, error) {
	displayTitle := formatDisplayTitle(meta.Number, meta.Title)
	origTitle := meta.OriginalTitle
	if origTitle == "" {
		origTitle = displayTitle
	}

	year := ""
	if len(meta.ReleaseDate) >= 4 {
		year = meta.ReleaseDate[:4]
	}

	rating := ""
	if len(meta.Scores) > 0 {
		keys := make([]string, 0, len(meta.Scores))
		for k := range meta.Scores {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		rating = fmt.Sprintf("%.2f", meta.Scores[keys[0]])
	}

	actors := make([]nfoActor, 0, len(meta.Actors))
	for _, a := range meta.Actors {
		if name := strings.TrimSpace(a); name != "" {
			actors = append(actors, nfoActor{Name: name})
		}
	}

	movie := nfoMovie{
		Title:         displayTitle,
		OriginalTitle: origTitle,
		SortTitle:     displayTitle,
		Num:           meta.Number,
		Plot:          meta.Plot,
		Outline:       meta.Plot,
		Premiered:     meta.ReleaseDate,
		ReleaseDate:   meta.ReleaseDate,
		Year:          year,
		Runtime:       meta.Runtime,
		MPAA:          "JP-18+",
		Rating:        rating,
		Studio:        meta.Studio,
		Maker:         meta.Studio,
		Publisher:     meta.Publisher,
		Label:         meta.Publisher,
		Series:        meta.Series,
		Set:           meta.Series,
		Director:      meta.Director,
		Actors:        actors,
		Tags:          meta.Tags,
		Genres:        meta.Tags,
		Poster:        "poster.jpg",
		Thumb:         "thumb.jpg",
		Fanart:        &nfoFanart{Thumb: "fanart.jpg"},
	}

	var buf bytes.Buffer
	buf.WriteString(`<?xml version="1.0" encoding="UTF-8" standalone="yes"?>` + "\n")
	enc := xml.NewEncoder(&buf)
	enc.Indent("", "  ")
	if err := enc.Encode(movie); err != nil {
		return nil, fmt.Errorf("encode nfo xml: %w", err)
	}
	buf.WriteByte('\n')
	return buf.Bytes(), nil
}
