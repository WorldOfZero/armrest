package jellyfin

import (
	"bytes"
	"context"
	"fmt"
	"net/url"
	"strings"
	"time"

	"github.com/runewake2/armrest/internal/search"
)

// The Watcher is also the search source of Jellyfin: films and shows.
var _ search.Source = (*Watcher)(nil)

type item struct {
	ID             string            `json:"Id"`
	Name           string            `json:"Name"`
	Type           string            `json:"Type"`
	ProductionYear int               `json:"ProductionYear"`
	ImageTags      map[string]string `json:"ImageTags"`
	UserData       *struct {
		PlaybackPositionTicks int64 `json:"PlaybackPositionTicks"`
	} `json:"UserData"`
}

type items struct {
	Items []item `json:"Items"`
}

// Search finds films and shows whose names match q.
func (w *Watcher) Search(ctx context.Context, q string) ([]search.Result, error) {
	v := url.Values{"searchTerm": {q}, "IncludeItemTypes": {"Movie,Series"}, "Recursive": {"true"},
		"Limit": {"8"}, "Fields": {"ProductionYear"}, "EnableImageTypes": {"Primary"}}
	var is items
	if err := w.get(ctx, "/Items?"+v.Encode(), &is); err != nil {
		return nil, err
	}
	var out []search.Result
	for _, it := range is.Items {
		r := search.Result{ID: it.Type + "/" + it.ID, Title: it.Name, Kind: "film"}
		if it.Type == "Series" {
			r.Kind = "show"
		}
		r.Subtitle = r.Kind
		if it.ProductionYear > 0 {
			r.Subtitle += fmt.Sprintf(" · %d", it.ProductionYear)
		}
		if tag := it.ImageTags["Primary"]; tag != "" {
			r.Art = ArtPath(it.ID, tag)
		}
		out = append(out, r)
	}
	return out, nil
}

// openWait is the longest wait for the client to appear after open.
var openWait = 30 * time.Second

// Play plays a film from where it stopped, or the next episode of a show
// that is not watched, on the session of the client. When the client is
// not open, open opens it, and Play waits for its session.
func (w *Watcher) Play(ctx context.Context, id string, open search.Opener) error {
	typ, itemID, ok := strings.Cut(id, "/")
	if !ok || itemID == "" {
		return fmt.Errorf("jellyfin: bad result %q", id)
	}
	s, err := w.client(ctx)
	if err != nil {
		return err
	}
	if s == nil {
		if err := open(ctx, ""); err != nil {
			return err
		}
		deadline := time.Now().Add(openWait)
		for s == nil && time.Now().Before(deadline) {
			select {
			case <-ctx.Done():
				return ctx.Err()
			case <-time.After(time.Second):
			}
			if s, err = w.client(ctx); err != nil {
				return err
			}
		}
		if s == nil {
			return fmt.Errorf("jellyfin: the client did not open")
		}
	}
	if typ == "Series" {
		if itemID, err = w.nextEpisode(ctx, itemID, s.UserID); err != nil {
			return err
		}
	}
	v := url.Values{"playCommand": {"PlayNow"}, "itemIds": {itemID}}
	if s.UserID != "" {
		var it item
		if w.get(ctx, "/Users/"+url.PathEscape(s.UserID)+"/Items/"+url.PathEscape(itemID), &it) == nil && it.UserData != nil && it.UserData.PlaybackPositionTicks > 0 {
			v.Set("startPositionTicks", fmt.Sprint(it.UserData.PlaybackPositionTicks))
		}
	}
	return w.post(ctx, "/Sessions/"+url.PathEscape(s.ID)+"/Playing?"+v.Encode())
}

// client returns the session of the client that can take a play command,
// or nil when it is not open.
func (w *Watcher) client(ctx context.Context) (*session, error) {
	var ss []session
	if err := w.get(ctx, "/Sessions?ActiveWithinSeconds=900", &ss); err != nil {
		return nil, err
	}
	for _, s := range ss {
		if s.SupportsRemoteControl && w.matches(s) {
			return &s, nil
		}
	}
	return nil, nil
}

// nextEpisode is the next episode of the series that is not watched, or
// else its first episode.
func (w *Watcher) nextEpisode(ctx context.Context, series, user string) (string, error) {
	var is items
	v := url.Values{"seriesId": {series}, "userId": {user}, "Limit": {"1"}}
	if err := w.get(ctx, "/Shows/NextUp?"+v.Encode(), &is); err == nil && len(is.Items) > 0 {
		return is.Items[0].ID, nil
	}
	v = url.Values{"userId": {user}, "Limit": {"1"}}
	if err := w.get(ctx, "/Shows/"+url.PathEscape(series)+"/Episodes?"+v.Encode(), &is); err != nil {
		return "", err
	}
	if len(is.Items) == 0 {
		return "", fmt.Errorf("jellyfin: the show has no episodes")
	}
	return is.Items[0].ID, nil
}

func (w *Watcher) post(ctx context.Context, path string) error {
	req, err := w.req(ctx, "POST", path, bytes.NewReader(nil))
	if err != nil {
		return err
	}
	resp, err := w.http.Do(req)
	if err != nil {
		return err
	}
	resp.Body.Close()
	if resp.StatusCode/100 != 2 {
		return fmt.Errorf("jellyfin: %s: %s", strings.SplitN(path, "?", 2)[0], resp.Status)
	}
	return nil
}
