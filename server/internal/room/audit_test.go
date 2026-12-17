package room

import (
	"encoding/json"
	"testing"
)

type sent struct {
	to  string
	msg Envelope
}

type recOut struct{ sent []sent }

func (o *recOut) Broadcast([]byte) {}
func (o *recOut) Close(string)     {}
func (o *recOut) Send(id string, b []byte) {
	var e Envelope
	_ = json.Unmarshal(b, &e)
	o.sent = append(o.sent, sent{id, e})
}

func (o *recOut) count(to, typ string) int {
	n := 0
	for _, s := range o.sent {
		if s.to == to && s.msg.Type == typ {
			n++
		}
	}
	return n
}

func auditRoom() (*Room, *recOut) {
	r := testRoom()
	out := &recOut{}
	r.out = out
	r.st.Members = []Member{
		{ID: "h", Name: "Host", IsHost: true},
		{ID: "g", Name: "Tamu", IsHost: false},
	}
	r.st.Queue = []Item{{ID: "a", Title: "Lagu A"}, {ID: "b", Title: "Lagu B"}}
	r.clients["h"] = ClientInfo{IP: "127.0.0.1", Device: "Firefox · Linux"}
	r.clients["g"] = ClientInfo{IP: "192.168.1.23", Device: "Chrome · Android"}
	return r, out
}

func cmd(typ string, payload any) Envelope {
	raw, _ := json.Marshal(payload)
	return Envelope{Type: typ, Payload: raw}
}

func TestAuditRecordsActions(t *testing.T) {
	r, out := auditRoom()
	if err := r.handle("g", cmd("queue.remove", map[string]string{"id": "a"})); err != nil {
		t.Fatal(err)
	}
	if err := r.handle("h", cmd("lock.set", map[string]any{"key": "queue", "value": true})); err != nil {
		t.Fatal(err)
	}
	if err := r.handle("h", cmd("queue.clear", nil)); err != nil {
		t.Fatal(err)
	}
	if len(r.auditLog) != 3 {
		t.Fatalf("got %d entries, want 3: %+v", len(r.auditLog), r.auditLog)
	}
	if e := r.auditLog[0]; e.Action != "queue.remove" || e.Detail != "Lagu A" || e.ActorName != "Tamu" {
		t.Errorf("remove entry = %+v", e)
	}
	if e := r.auditLog[0]; e.IP != "192.168.1.23" || e.Device != "Chrome · Android" {
		t.Errorf("guest entry lacks ip/device: %+v", e)
	}
	if e := r.auditLog[1]; e.Action != "lock.set" || e.Detail != "queue=on" {
		t.Errorf("lock entry = %+v", e)
	}
	if e := r.auditLog[2]; e.Action != "queue.clear" || e.Detail != "1 song" {
		t.Errorf("clear entry = %+v", e)
	}
	if n := out.count("h", "auditEntry"); n != 3 {
		t.Errorf("host got %d live entries, want 3", n)
	}
	if n := out.count("g", "auditEntry"); n != 0 {
		t.Errorf("guest got %d live entries, want 0", n)
	}
}

func TestAuditNoOpsNotLogged(t *testing.T) {
	r, _ := auditRoom()
	_ = r.handle("g", cmd("queue.remove", map[string]string{"id": "nope"}))
	_ = r.handle("g", cmd("queue.move", map[string]string{"id": "a", "afterId": "a"}))
	_ = r.handle("h", cmd("kick", map[string]string{"memberId": "h"})) // host can't be kicked
	if len(r.auditLog) != 0 {
		t.Fatalf("no-ops logged: %+v", r.auditLog)
	}
}

func TestAuditDeniedByLock(t *testing.T) {
	r, _ := auditRoom()
	r.st.Locks.Queue = true
	if err := r.handle("g", cmd("queue.clear", nil)); err == nil {
		t.Fatal("expected lock error")
	}
	if len(r.auditLog) != 1 || !r.auditLog[0].Denied || r.auditLog[0].Action != "queue.clear" {
		t.Fatalf("denied not logged: %+v", r.auditLog)
	}
	if len(r.st.Queue) != 2 {
		t.Error("queue changed despite lock")
	}
}

func TestAuditHostOnly(t *testing.T) {
	r, out := auditRoom()
	_ = r.handle("h", cmd("queue.clear", nil))
	out.sent = nil

	if err := r.handle("g", cmd("audit.get", nil)); err == nil {
		t.Fatal("guest audit.get must fail")
	}
	if n := out.count("g", "auditLog"); n != 0 {
		t.Fatalf("guest received the log (%d)", n)
	}
	if err := r.handle("g", cmd("audit.clear", nil)); err == nil {
		t.Fatal("guest audit.clear must fail")
	}
	if err := r.handle("h", cmd("audit.get", nil)); err != nil {
		t.Fatal(err)
	}
	if n := out.count("h", "auditLog"); n != 1 {
		t.Fatalf("host got %d logs, want 1", n)
	}
}

func TestAuditCapAndClear(t *testing.T) {
	r, _ := auditRoom()
	host := r.st.Members[0]
	for i := 0; i < auditMax+25; i++ {
		r.audit(host, "play", "x", false)
	}
	if len(r.auditLog) != auditMax {
		t.Fatalf("len=%d want %d", len(r.auditLog), auditMax)
	}
	if err := r.handle("h", cmd("audit.clear", nil)); err != nil {
		t.Fatal(err)
	}
	// clearing logs itself afterwards
	if len(r.auditLog) != 1 || r.auditLog[0].Action != "audit.clear" {
		t.Fatalf("after clear: %+v", r.auditLog)
	}
}
