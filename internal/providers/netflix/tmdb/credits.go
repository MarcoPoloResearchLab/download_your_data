package tmdb

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"time"
)

// Credit is one credited job held by a person on a title.
type Credit struct {
	PersonID int64
	Name     string
	Job      string
}

// WorkCredit identifies a movie or series credited to a person.
type WorkCredit struct {
	TMDBID    int64
	MediaType string
	Title     string
	Job       string
	Date      string
}

type creditRow struct {
	ID   int64  `json:"id"`
	Name string `json:"name"`
	Job  string `json:"job"`
	Jobs []struct {
		Job string `json:"job"`
	} `json:"jobs"`
	Title        string `json:"title"`
	MediaType    string `json:"media_type"`
	ReleaseDate  string `json:"release_date"`
	FirstAirDate string `json:"first_air_date"`
	Adult        bool   `json:"adult"`
}

func invalidCredits() error {
	return newClientError(ErrorInvalidResponse, "credits", 0, errors.New("invalid production credits"))
}

func (client *Client) creditRows(ctx context.Context, path string, expectedID int64, locale Locale) ([]creditRow, error) {
	if err := validateRequestContext(ctx, "credits"); err != nil {
		return nil, err
	}
	if !locale.valid() {
		return nil, newClientError(ErrorInvalidRequest, "credits", 0, ErrInvalidLocale)
	}
	var response struct {
		ID   int64       `json:"id"`
		Crew []creditRow `json:"crew"`
	}
	if err := client.getJSON(ctx, "credits", client.baseURL+path+"?language="+url.QueryEscape(locale.String()), &response); err != nil {
		return nil, err
	}
	if response.ID <= 0 || (expectedID != 0 && response.ID != expectedID) || response.Crew == nil {
		return nil, invalidCredits()
	}
	return response.Crew, nil
}

// Crew reads movie credits or the aggregate jobs for a series or specific season.
func (client *Client) Crew(ctx context.Context, kind string, id int64, season int, locale Locale) ([]Credit, error) {
	if id <= 0 || season < 0 || season > 999 || (kind != "series" && (kind != "movie" || season != 0)) {
		return nil, newClientError(ErrorInvalidRequest, "credits", 0, errors.New("invalid work"))
	}
	expectedID := id
	path := fmt.Sprintf("/movie/%d/credits", id)
	if kind == "series" {
		path = fmt.Sprintf("/tv/%d/aggregate_credits", id)
		if season != 0 {
			path = fmt.Sprintf("/tv/%d/season/%d/aggregate_credits", id, season)
			expectedID = 0 // The response ID identifies the season, not its parent series.
		}
	}
	rows, err := client.creditRows(ctx, path, expectedID, locale)
	if err != nil {
		return nil, err
	}
	credits := []Credit{}
	for _, row := range rows {
		if row.ID <= 0 || validateRemoteText(row.Name, true, false, maxRemoteTextBytes) != nil {
			return nil, invalidCredits()
		}
		if kind == "movie" {
			if validateRemoteText(row.Job, true, false, maxRemoteTextBytes) != nil {
				return nil, invalidCredits()
			}
			credits = append(credits, Credit{row.ID, row.Name, row.Job})
			continue
		}
		if row.Jobs == nil {
			return nil, invalidCredits()
		}
		for _, job := range row.Jobs {
			if validateRemoteText(job.Job, true, false, maxRemoteTextBytes) != nil {
				return nil, invalidCredits()
			}
			credits = append(credits, Credit{row.ID, row.Name, job.Job})
		}
	}
	return credits, nil
}

// Filmography returns non-adult movie and television crew credits for one person.
func (client *Client) Filmography(ctx context.Context, personID int64, locale Locale) ([]WorkCredit, error) {
	if personID <= 0 {
		return nil, newClientError(ErrorInvalidRequest, "credits", 0, errors.New("invalid person"))
	}
	rows, err := client.creditRows(ctx, fmt.Sprintf("/person/%d/combined_credits", personID), personID, locale)
	if err != nil {
		return nil, err
	}
	works := []WorkCredit{}
	for _, row := range rows {
		if row.Adult {
			continue
		}
		work := WorkCredit{TMDBID: row.ID, Job: row.Job}
		switch row.MediaType {
		case "movie":
			work.MediaType, work.Title, work.Date = "movie", row.Title, row.ReleaseDate
		case "tv":
			work.MediaType, work.Title, work.Date = "series", row.Name, row.FirstAirDate
		default:
			return nil, invalidCredits()
		}
		if work.TMDBID <= 0 || validateRemoteText(work.Title, true, false, maxRemoteTextBytes) != nil || validateRemoteText(work.Job, true, false, maxRemoteTextBytes) != nil {
			return nil, invalidCredits()
		}
		if work.Date != "" {
			if _, err := time.Parse(time.DateOnly, work.Date); err != nil {
				return nil, invalidCredits()
			}
		}
		works = append(works, work)
	}
	return works, nil
}
