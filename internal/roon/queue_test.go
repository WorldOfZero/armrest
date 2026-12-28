package roon

import (
	"testing"
)

func qmsg(name, body string) *message {
	return &message{verb: "CONTINUE", name: name, contentType: "application/json", body: []byte(body)}
}

// TestApplyQueue: Subscribed gives the whole queue; Changed inserts and
// removes items at an index.
func TestApplyQueue(t *testing.T) {
	q, changed, err := applyQueue(nil, qmsg("Subscribed", `{"items":[
		{"queue_item_id":1,"length":200,"image_key":"a","three_line":{"line1":"One","line2":"Artist"}},
		{"queue_item_id":2,"length":180,"three_line":{"line1":"Two","line2":"Artist"}},
		{"queue_item_id":3,"length":220,"two_line":{"line1":"Three","line2":"Other"}}]}`))
	if err != nil || !changed || len(q) != 3 {
		t.Fatalf("subscribed: %v %v %d", err, changed, len(q))
	}
	q, changed, err = applyQueue(q, qmsg("Changed", `{"changes":[
		{"operation":"remove","index":0,"count":1},
		{"operation":"insert","index":1,"items":[{"queue_item_id":9,"three_line":{"line1":"Nine"}}]}]}`))
	if err != nil || !changed {
		t.Fatalf("changed: %v %v", err, changed)
	}
	var ids []int64
	for _, it := range q {
		ids = append(ids, it.QueueItemID)
	}
	if len(ids) != 3 || ids[0] != 2 || ids[1] != 9 || ids[2] != 3 {
		t.Fatalf("ids = %v, want [2 9 3]", ids)
	}

	z := &Zone{queue: q}
	items := z.Queue()
	if items[0].ID != "2" || items[0].Title != "Two" || items[2].Title != "Three" || items[2].Subtitle != "Other" {
		t.Errorf("items = %+v", items)
	}
	if _, _, err := applyQueue(q, qmsg("Changed", `{"changes":[{"operation":"move","index":0}]}`)); err == nil {
		t.Error("an unknown operation is not an error")
	}
}
