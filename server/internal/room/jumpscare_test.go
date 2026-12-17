package room

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
)

func jumpscareRoom() (*Room, *recOut) {
	r := New(context.Background(), Config{JumpscareImage: func(n string) bool { return n == "a.png" },
		JumpscareSound: func(n string) bool { return n == "a.mp3" }})
	out := &recOut{}
	r.SetBroadcaster(out)
	r.st.Members = []Member{{ID: "h", Name: "Host", IsHost: true}, {ID: "g1", Name: "Ani"}, {ID: "g2", Name: "Budi"}}
	return r, out
}

func send(r *Room, from, typ, payload string) error {
	return r.handle(from, Envelope{Type: typ, Payload: json.RawMessage(payload)})
}

func TestJumpscareTargets(t *testing.T) {
	r, out := jumpscareRoom()
	if err := send(r, "h", "jumpscare.send", `{"target":"g1","image":"a.png"}`); err != nil {
		t.Fatal(err)
	}
	if out.count("g1", "jumpscare") != 1 || out.count("g2", "jumpscare") != 0 {
		t.Fatalf("single target wrong: %v", out.sent)
	}
	if err := send(r, "h", "jumpscare.send", `{"target":"","image":"a.png"}`); err != nil {
		t.Fatal(err)
	}
	if out.count("g1", "jumpscare") != 2 || out.count("g2", "jumpscare") != 1 || out.count("h", "jumpscare") != 0 {
		t.Fatalf("all targets wrong: %v", out.sent)
	}
	last := r.auditLog[len(r.auditLog)-1]
	if last.Action != "jumpscare.send" || !strings.HasPrefix(last.Detail, "everyone") {
		t.Fatalf("audit = %+v", last)
	}
	for _, p := range []string{`{"target":"h","image":"a.png"}`, `{"target":"zz","image":"a.png"}`, `{"target":"","image":"../x"}`} {
		if send(r, "h", "jumpscare.send", p) == nil {
			t.Errorf("accepted %s", p)
		}
	}
	if send(r, "g1", "jumpscare.send", `{"target":"g2","image":"a.png"}`) == nil || out.count("g2", "jumpscare") != 1 {
		t.Error("guest could jumpscare")
	}
}

func TestPresenceIsHostOnly(t *testing.T) {
	r, out := jumpscareRoom()
	for _, p := range []string{`{"focused":true}`, `{"focused":true}`, `{"focused":false}`} {
		if err := send(r, "g1", "presence", p); err != nil {
			t.Fatal(err)
		}
	}
	if n := out.count("h", "focus"); n != 2 {
		t.Errorf("host got %d focus messages, want 2 (repeats are skipped)", n)
	}
	if out.count("g1", "focus")+out.count("g2", "focus") != 0 {
		t.Error("focus leaked to a guest")
	}
	if len(r.auditLog) != 0 {
		t.Errorf("presence was audited: %+v", r.auditLog)
	}
}

func TestIPsAreHostOnly(t *testing.T) {
	r, out := jumpscareRoom()
	r.broadcastIPs()
	if out.count("h", "ips") != 1 {
		t.Errorf("host got %d ips messages, want 1", out.count("h", "ips"))
	}
	if out.count("g1", "ips")+out.count("g2", "ips") != 0 {
		t.Error("ips leaked to a guest")
	}
}

func TestReloadAll(t *testing.T) {
	r, out := jumpscareRoom()
	if send(r, "g1", "reload.all", ``) == nil {
		t.Error("guest could reload everyone")
	}
	if err := send(r, "h", "reload.all", ``); err != nil {
		t.Fatal(err)
	}
	if out.count("g1", "reload") != 1 || out.count("g2", "reload") != 1 || out.count("h", "reload") != 0 {
		t.Fatalf("reload targets wrong: %v", out.sent)
	}
	if last := r.auditLog[len(r.auditLog)-1]; last.Action != "reload.all" || last.Detail != "2 guests" {
		t.Errorf("audit = %+v", last)
	}
}

func TestJumpscareSound(t *testing.T) {
	r, out := jumpscareRoom()
	if err := send(r, "h", "jumpscare.send", `{"target":"g1","image":"a.png","sound":"a.mp3"}`); err != nil {
		t.Fatal(err)
	}
	if last := r.auditLog[len(r.auditLog)-1]; !strings.HasSuffix(last.Detail, "a.png · a.mp3") {
		t.Errorf("audit detail = %q", last.Detail)
	}
	if send(r, "h", "jumpscare.send", `{"target":"g1","image":"a.png","sound":"../x.mp3"}`) == nil || out.count("g1", "jumpscare") != 1 {
		t.Error("unknown sound accepted")
	}
}
