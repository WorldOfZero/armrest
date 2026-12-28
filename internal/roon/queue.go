package roon

import (
	"context"
	"encoding/json"
	"fmt"
	"strconv"

	"github.com/runewake2/armrest/internal/device"
)

// maxQueue is the number of queue items that the Zone asks for.
const maxQueue = 50

// queueItem is an item of com.roonlabs.transport:2/subscribe_queue. The
// node library does not describe it; the fields are those that the Roon
// API sends (and that roon-kit types): queue_item_id, length, image_key,
// and the lines.
type queueItem struct {
	QueueItemID int64   `json:"queue_item_id"`
	Length      float64 `json:"length"`
	ImageKey    string  `json:"image_key"`
	OneLine     lines   `json:"one_line"`
	TwoLine     lines   `json:"two_line"`
	ThreeLine   lines   `json:"three_line"`
}

// queueChanged is the body of an answer of subscribe_queue: the whole
// queue in items (Subscribed), or changes (Changed). A change inserts
// items at index, or removes count items at index.
type queueChanged struct {
	Items   []queueItem `json:"items"`
	Changes []struct {
		Operation string      `json:"operation"`
		Index     int         `json:"index"`
		Count     int         `json:"count"`
		Items     []queueItem `json:"items"`
	} `json:"changes"`
}

// applyQueue applies one answer of subscribe_queue, and tells whether
// the queue changed.
func applyQueue(q []queueItem, ans *message) ([]queueItem, bool, error) {
	if ans.name != "Subscribed" && ans.name != "Changed" {
		if err := result(ans, nil); err != nil {
			return q, false, err
		}
		return q, false, nil
	}
	var b queueChanged
	if len(ans.body) > 0 {
		if err := json.Unmarshal(ans.body, &b); err != nil {
			return q, false, err
		}
	}
	if ans.name == "Subscribed" || (b.Items != nil && b.Changes == nil) {
		return b.Items, true, nil
	}
	for _, c := range b.Changes {
		i := max(0, min(c.Index, len(q)))
		switch c.Operation {
		case "insert":
			q = append(q[:i], append(append([]queueItem{}, c.Items...), q[i:]...)...)
		case "remove":
			j := min(len(q), i+c.Count)
			q = append(q[:i], q[j:]...)
		default:
			return q, false, fmt.Errorf("queue: unknown operation %q", c.Operation)
		}
	}
	return q, len(b.Changes) > 0, nil
}

// Queue returns the queue of the zone; the first item plays now.
func (z *Zone) Queue() []device.QueueItem {
	z.mu.Lock()
	defer z.mu.Unlock()
	out := make([]device.QueueItem, 0, len(z.queue))
	for _, it := range z.queue {
		title, sub := it.ThreeLine.Line1, it.ThreeLine.Line2
		if title == "" {
			title, sub = it.TwoLine.Line1, it.TwoLine.Line2
		}
		if title == "" {
			title = it.OneLine.Line1
		}
		q := device.QueueItem{ID: strconv.FormatInt(it.QueueItemID, 10), Title: title, Subtitle: sub, Length: it.Length}
		if it.ImageKey != "" {
			q.Art = ArtPath(it.ImageKey)
		}
		out = append(out, q)
	}
	return out
}

// PlayFrom plays the queue of the zone from the item
// (com.roonlabs.transport:2/play_from_here).
func (z *Zone) PlayFrom(ctx context.Context, id string) error {
	n, err := strconv.ParseInt(id, 10, 64)
	if err != nil {
		return fmt.Errorf("roon: bad queue item %q", id)
	}
	_, t, err := z.current()
	if err != nil {
		return err
	}
	return z.do(ctx, svcTransport+"/play_from_here", map[string]any{"zone_or_output_id": t.ZoneID, "queue_item_id": n}, nil)
}
