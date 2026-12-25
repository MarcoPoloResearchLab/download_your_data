package tmdb

import (
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestProductionCredits(testContext *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		if request.Header.Get("Authorization") != "Bearer test-token" || request.URL.Query().Get("language") != "en-US" {
			testContext.Error("missing authentication or locale")
		}
		switch request.URL.Path {
		case "/3/tv/10/season/2/aggregate_credits":
			io.WriteString(writer, `{"id":568,"crew":[{"id":3,"name":"A Writer","jobs":[{"job":"Writer","episode_count":4},{"job":"Screenplay","episode_count":2}]}]}`)
		case "/3/tv/10/aggregate_credits":
			io.WriteString(writer, `{"id":10,"crew":[]}`)
		case "/3/movie/11/credits":
			io.WriteString(writer, `{"id":11,"crew":[{"id":3,"name":"A Writer","job":"Writer"}]}`)
		case "/3/person/3/combined_credits":
			io.WriteString(writer, `{"id":3,"crew":[{"id":12,"name":"New Show","job":"Writer","media_type":"tv","first_air_date":"2024-01-01"},{"id":13,"title":"Adult","job":"Writer","media_type":"movie","adult":true}]}`)
		default:
			io.WriteString(writer, `{"id":100,"crew":[]}`)
		}
	}))
	defer server.Close()
	client := newFakeServerClient(testContext, "test-token", server.URL+"/3", nil)
	locale := mustLocale(testContext, DefaultLocale)
	for _, example := range []struct {
		kind          string
		id            int64
		season, count int
	}{{"series", 10, 2, 2}, {"series", 10, 0, 0}, {"movie", 11, 0, 1}} {
		credits, err := client.Crew(testContext.Context(), example.kind, example.id, example.season, locale)
		if err != nil || len(credits) != example.count {
			testContext.Fatalf("credits: %v %v", credits, err)
		}
	}
	works, err := client.Filmography(testContext.Context(), 3, locale)
	if err != nil || len(works) != 1 || works[0].MediaType != "series" || works[0].Title != "New Show" {
		testContext.Fatalf("works: %v %v", works, err)
	}
	if _, err := client.Filmography(testContext.Context(), 4, locale); err == nil {
		testContext.Fatal("accepted wrong person")
	}
	if _, err := client.Crew(testContext.Context(), "movie", 11, 2, locale); err == nil {
		testContext.Fatal("accepted movie season")
	}
}
