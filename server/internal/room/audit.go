package room

import (
	"fmt"
	"slices"
	"strconv"
	"strings"

	"youbejam/internal/audio"
)

// auditMax caps the audit log (oldest entries drop first).
const auditMax = 500

// AuditEntry is one human action in the room. The log is host-only: it is
// never part of State, so it is never broadcast to ordinary clients.
type AuditEntry struct {
	ID        string `json:"id"`
	At        int64  `json:"at"` // unix ms
	ActorID   string `json:"actorId"`
	ActorName string `json:"actorName"`
	ActorHost bool   `json:"actorHost"`
	IP        string `json:"ip"`     // address the actor connected from
	Device    string `json:"device"` // "Browser · OS" from the User-Agent
	Action    string `json:"action"`
	Detail    string `json:"detail"`
	Denied    bool   `json:"denied"` // blocked by a lock
}

// audit appends an entry and pushes it to every host.
func (r *Room) audit(actor Member, action, detail string, denied bool) {
	ci := r.clients[actor.ID]
	e := AuditEntry{
		ID: newID(), At: nowMs(),
		ActorID: actor.ID, ActorName: actor.Name, ActorHost: actor.IsHost,
		IP: ci.IP, Device: ci.Device,
		Action: action, Detail: detail, Denied: denied,
	}
	r.auditLog = append(r.auditLog, e)
	if len(r.auditLog) > auditMax {
		r.auditLog = slices.Clone(r.auditLog[len(r.auditLog)-auditMax:])
	}
	r.scheduleSave()
	msg := Encode("auditEntry", e)
	for _, m := range r.st.Members {
		if m.IsHost {
			r.out.Send(m.ID, msg)
		}
	}
}

// sendAudit replies with the whole log. Callers must have checked IsHost.
func (r *Room) sendAudit(clientID string) {
	log := r.auditLog
	if log == nil {
		log = []AuditEntry{}
	}
	r.out.Send(clientID, Encode("auditLog", log))
}

func (r *Room) queueTitle(id string) string {
	for _, it := range r.st.Queue {
		if it.ID == id {
			return it.Title
		}
	}
	return ""
}

func queueIDs(q []Item) string {
	ids := make([]string, len(q))
	for i, it := range q {
		ids[i] = it.ID
	}
	return strings.Join(ids, ",")
}

// auditPre captures what a command is about to destroy or move (titles,
// target names) before the handler runs.
type auditPre struct {
	detail string
	queue  string
}

func (r *Room) auditBefore(env Envelope) auditPre {
	switch env.Type {
	case "queue.remove", "playNow":
		if p, err := decode[struct{ ID string }](env.Payload); err == nil {
			return auditPre{detail: r.queueTitle(p.ID)}
		}
	case "queue.move":
		if p, err := decode[struct {
			ID string `json:"id"`
		}](env.Payload); err == nil {
			return auditPre{detail: r.queueTitle(p.ID), queue: queueIDs(r.st.Queue)}
		}
	case "queue.clear":
		return auditPre{detail: count(len(r.st.Queue), "song", "songs")}
	// Message text is deliberately left out of the log: it is saved to disk.
	case "chat.delete":
		if p, err := decode[struct{ ID string }](env.Payload); err == nil {
			if i := r.chatIndex(p.ID); i >= 0 {
				return auditPre{detail: r.chat[i].SenderName}
			}
		}
	case "chat.clear":
		return auditPre{detail: count(len(r.chat), "message", "messages")}
	case "reload.all":
		n := 0
		for _, m := range r.st.Members {
			if !m.IsHost {
				n++
			}
		}
		return auditPre{detail: count(n, "guest", "guests")}
	case "jumpscare.send":
		if p, err := decode[struct {
			Target string `json:"target"`
			Image  string `json:"image"`
			Sound  string `json:"sound"`
		}](env.Payload); err == nil {
			who := "everyone"
			if t := r.member(p.Target); t != nil {
				who = t.Name
			}
			detail := who + " · " + p.Image
			if p.Sound != "" {
				detail += " · " + p.Sound
			}
			return auditPre{detail: detail}
		}
	case "kick":
		if p, err := decode[struct{ MemberID string }](env.Payload); err == nil {
			if t := r.member(p.MemberID); t != nil && !t.IsHost {
				return auditPre{detail: t.Name}
			}
			return auditPre{detail: "-"} // not kicked: no entry
		}
	}
	return auditPre{}
}

// count renders "1 song" / "3 songs".
func count(n int, one, many string) string {
	if n == 1 {
		return "1 " + one
	}
	return strconv.Itoa(n) + " " + many
}

func onOff(b bool) string {
	if b {
		return "on"
	}
	return "off"
}

// auditAfter logs a successfully handled command. Commands that log
// themselves elsewhere (queue.add* in enqueue) or are read-only return early.
func (r *Room) auditAfter(actor Member, env Envelope, pre auditPre) {
	detail := pre.detail
	switch env.Type {
	case "search", "channel", "queue.add", "queue.addMany", "audit.get", "presence", "chat.send", "lyrics.set", "lyrics.offset":
		return // lyrics.set/offset are logged when the async change lands
	case "join":
		if m := r.member(actor.ID); m != nil && m.Name != actor.Name {
			r.audit(*m, "join", m.Name, false)
		}
		return
	case "queue.move":
		if pre.queue == queueIDs(r.st.Queue) {
			return // nothing moved
		}
	case "kick":
		if pre.detail == "-" || pre.detail == "" {
			return
		}
	case "queue.remove", "playNow", "chat.delete":
		if pre.detail == "" {
			return // unknown id: no-op
		}
	case "play", "pause", "next", "prev":
		if c := r.st.Current; c != nil {
			detail = c.Title
		}
	case "seek":
		detail = fmt.Sprintf("%ds", int(r.position()))
	case "volume.set":
		detail = fmt.Sprintf("%d%%", r.st.Volume.Level)
	case "volume.mute":
		detail = onOff(r.st.Volume.Muted)
	case "crossfade.set":
		detail = fmt.Sprintf("%ds", r.st.Crossfade)
	case "voteMode.set":
		detail = onOff(r.st.VoteMode)
	case "christmas.set":
		detail = onOff(r.st.Christmas)
	case "vote.cast":
		p, err := decode[struct {
			Yes bool `json:"yes"`
		}](env.Payload)
		if err != nil {
			return
		}
		detail = "no"
		if p.Yes {
			detail = "yes"
		}
	case "bpmSync.set":
		detail = onOff(r.st.BPMSync)
	case "eq.preset":
		detail = r.st.EQ.Preset
	case "eq.bands":
		detail = audio.CustomPreset
	case "eq.bypass":
		detail = onOff(r.st.EQ.Bypass)
	case "dj.set":
		detail = djDetail(r.st.DJ)
	case "sound.play":
		if p, err := decode[struct {
			Title string `json:"title"`
		}](env.Payload); err == nil {
			detail = p.Title
			if rs := []rune(detail); len(rs) > 80 {
				detail = string(rs[:80])
			}
		}
	case "lock.set":
		if p, err := decode[struct {
			Key   string `json:"key"`
			Value bool   `json:"value"`
		}](env.Payload); err == nil {
			detail = p.Key + "=" + onOff(p.Value)
		}
	}
	r.audit(actor, env.Type, detail, false)
}

// auditEnqueued logs songs added to the queue (called from enqueue, where the
// final titles are known; add commands can be async).
func (r *Room) auditEnqueued(clientID string, items []Item) {
	m := r.member(clientID)
	if m == nil || len(items) == 0 {
		return
	}
	detail := items[0].Title
	if len(items) > 1 {
		detail = count(len(items), "song", "songs")
	}
	r.audit(*m, "queue.add", detail, false)
}

// djDetail is the audit text of a DJ EQ setting, e.g. "L -6 · M 0 · H kill".
func djDetail(d DJEQ) string {
	band := func(name string, g float64, kill bool) string {
		if kill {
			return name + " kill"
		}
		return name + " " + strconv.FormatFloat(g, 'f', -1, 64)
	}
	return band("L", d.Low, d.KillLow) + " · " + band("M", d.Mid, d.KillMid) + " · " + band("H", d.High, d.KillHigh)
}
