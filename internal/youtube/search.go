package youtube

import (
	"context"
	"fmt"
	"html"
	"net/url"
	"regexp"

	"github.com/runewake2/armrest/internal/search"
)

// The Finder is also the search source of YouTube. Each search costs 100
// of the 10,000 units of a day, so the engine asks it only for longer
// words, and keeps each answer for a minute.
var _ search.Source = (*Finder)(nil)

// Search finds videos for q.
func (f *Finder) Search(ctx context.Context, q string) ([]search.Result, error) {
	items, err := f.find(ctx, q, 6)
	if err != nil {
		return nil, err
	}
	var out []search.Result
	for _, it := range items {
		if !videoID.MatchString(it.ID.VideoID) {
			continue
		}
		out = append(out, search.Result{ID: it.ID.VideoID, Title: html.UnescapeString(it.Snippet.Title),
			Subtitle: html.UnescapeString(it.Snippet.ChannelTitle), Art: it.Snippet.thumb(), Kind: "video"})
	}
	return out, nil
}

var videoID = regexp.MustCompile(`^[A-Za-z0-9_-]{6,20}$`)

// Play opens the video in the YouTube app of the device: Android TV opens
// a link of youtube.com in the app.
func (f *Finder) Play(ctx context.Context, id string, open search.Opener) error {
	if !videoID.MatchString(id) {
		return fmt.Errorf("youtube: bad video %q", id)
	}
	return open(ctx, "https://www.youtube.com/watch?v="+url.QueryEscape(id))
}
