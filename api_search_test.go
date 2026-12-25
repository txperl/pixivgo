package pixivgo

import (
	"context"
	"net/http"
	"net/url"
	"reflect"
	"testing"
)

func TestSearchPopularPreviewIllust(t *testing.T) {
	duration := WithinLastWeek
	aiType := 1
	tests := []struct {
		name   string
		params SearchPopularPreviewIllustParams
		want   url.Values
	}{
		{
			name:   "defaults",
			params: SearchPopularPreviewIllustParams{Word: "初音ミク"},
			want: url.Values{
				"word":                           {"初音ミク"},
				"search_target":                  {"partial_match_for_tags"},
				"include_translated_tag_results": {"true"},
				"merge_plain_keyword_results":    {"true"},
				"filter":                         {"for_ios"},
			},
		},
		{
			name: "all options",
			params: SearchPopularPreviewIllustParams{
				Word:         "cat",
				SearchTarget: ExactMatchForTags,
				Duration:     &duration,
				StartDate:    String("2026-01-01"),
				EndDate:      String("2026-02-01"),
				Filter:       FilterNone,
				SearchAIType: &aiType,
			},
			want: url.Values{
				"word":                           {"cat"},
				"search_target":                  {"exact_match_for_tags"},
				"include_translated_tag_results": {"true"},
				"merge_plain_keyword_results":    {"true"},
				"filter":                         {""},
				"duration":                       {"within_last_week"},
				"start_date":                     {"2026-01-01"},
				"end_date":                       {"2026-02-01"},
				"search_ai_type":                 {"1"},
			},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			client, _ := newTestServer(t, func(w http.ResponseWriter, r *http.Request) {
				if r.URL.Path != "/v1/search/popular-preview/illust" {
					t.Errorf("path = %s", r.URL.Path)
				}
				if got := r.URL.Query(); !reflect.DeepEqual(got, tt.want) {
					t.Errorf("query = %v, want %v", got, tt.want)
				}
				w.Header().Set("Content-Type", "application/json")
				w.Write([]byte(`{"illusts":[{"id":7,"total_bookmarks":1200}],"next_url":null}`))
			})
			result, err := client.SearchPopularPreviewIllust(context.Background(), tt.params)
			if err != nil {
				t.Fatalf("SearchPopularPreviewIllust error: %v", err)
			}
			if len(result.Illusts) != 1 || result.Illusts[0].ID.Int() != 7 || result.Illusts[0].TotalBookmarks != 1200 {
				t.Fatalf("illusts = %+v", result.Illusts)
			}
			if result.NextURL != nil {
				t.Fatalf("next_url = %q, want nil", *result.NextURL)
			}
		})
	}
}
