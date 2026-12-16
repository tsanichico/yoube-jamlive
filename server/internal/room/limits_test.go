package room

import (
	"fmt"
	"strings"
	"testing"
)

func TestQueueCap(t *testing.T) {
	r := testRoom()
	r.st.Members = []Member{{ID: "g", Name: "Ani"}}
	r.st.Current = &Item{ID: "cur", VideoID: "curaaaaaaaa"}
	add := func(n, from int) string {
		var items []string
		for i := range n {
			items = append(items, fmt.Sprintf(`{"videoId":"v%010d","title":"t"}`, from+i))
		}
		return `{"items":[` + strings.Join(items, ",") + `]}`
	}
	// batches of 200 (maxBatch): the second is cut to what still fits
	for _, from := range []int{0, 200} {
		if err := send(r, "g", "queue.addMany", add(200, from)); err != nil {
			t.Fatal(err)
		}
	}
	if got := len(r.st.Queue); got != maxQueue {
		t.Fatalf("queue = %d, want %d", got, maxQueue)
	}
	if err := send(r, "g", "queue.addMany", add(1, 900)); err == nil || !strings.Contains(err.Error(), "penuh") {
		t.Errorf("addMany on a full queue: %v", err)
	}
	if err := send(r, "g", "queue.add", `{"videoId":"abcdefghijk","title":"t"}`); err == nil || !strings.Contains(err.Error(), "penuh") {
		t.Errorf("add on a full queue: %v", err)
	}
	if got := len(r.st.Queue); got != maxQueue {
		t.Errorf("queue grew to %d", got)
	}
}
