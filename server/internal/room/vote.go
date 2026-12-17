package room

import (
	"fmt"
	"slices"
	"time"
)

// Vote mode: a guest's playback command becomes a proposal that runs only once
// more than half of the connected members agree. Hosts are never gated.
//
// castVote and propose only edit the ballot; settleVote (called from flush,
// so after every action and tick) decides its fate.

const voteTTL = 30 * time.Second

// votedCommands are the commands a guest has to put to a vote.
var votedCommands = map[string]bool{
	"play": true, "pause": true, "seek": true, "next": true, "prev": true, "playNow": true,
}

// pendingVote is what the room keeps about State.Vote beyond the wire fields.
type pendingVote struct {
	env    Envelope // the command to run when the vote passes
	actor  Member   // proposer, for the audit log
	itemID string   // current item when proposed; a track change cancels
	target string   // playNow: queue item id
}

type voteTarget struct {
	title string
	pos   float64
	id    string // playNow queue item id
}

func (r *Room) currentID() string {
	if r.st.Current == nil {
		return ""
	}
	return r.st.Current.ID
}

// voteSubject describes what env would act on. ok is false when the command
// would do nothing, so there is nothing to vote about.
func (r *Room) voteSubject(env Envelope) (t voteTarget, ok bool, err error) {
	cur := r.st.Current
	if cur != nil {
		t.title = cur.Title
	}
	switch env.Type {
	case "play":
		if cur == nil {
			if len(r.st.Queue) == 0 {
				return t, false, fmt.Errorf("the queue is empty")
			}
			t.title = r.st.Queue[0].Title
			return t, true, nil
		}
		return t, r.st.Status != StatusPlaying, nil
	case "pause":
		return t, cur != nil && r.st.Status != StatusPaused, nil
	case "seek":
		p, err := decode[struct{ Pos float64 }](env.Payload)
		if err != nil {
			return t, false, err
		}
		if cur == nil {
			return t, false, nil
		}
		t.pos = max(0, p.Pos)
		if cur.Duration > 0 {
			t.pos = min(t.pos, max(0, cur.Duration-1))
		}
		return t, true, nil
	case "playNow":
		p, err := decode[struct{ ID string }](env.Payload)
		if err != nil {
			return t, false, err
		}
		t.id, t.title = p.ID, r.queueTitle(p.ID)
		return t, slices.ContainsFunc(r.st.Queue, func(it Item) bool { return it.ID == p.ID }), nil
	}
	return t, cur != nil, nil // next, prev
}

// propose opens a vote for env, or counts as a yes when the same thing is
// already being voted on.
func (r *Room) propose(m Member, env Envelope) error {
	t, ok, err := r.voteSubject(env)
	if err != nil || !ok {
		return err
	}
	if v := r.st.Vote; v != nil {
		if v.Action == env.Type && r.vote.target == t.id && v.Pos == t.pos {
			r.castVote(m, v.ID, true)
			r.audit(m, "vote.cast", "yes", false)
			return nil
		}
		return fmt.Errorf("a vote is already running")
	}
	r.vote = pendingVote{env: env, actor: m, itemID: r.currentID(), target: t.id}
	r.st.Vote = &Vote{
		ID: newID(), Action: env.Type, By: m.Name, Title: t.title, Pos: t.pos,
		Yes: []string{m.ID}, No: []string{},
		Needed:    len(r.st.Members)/2 + 1,
		ExpiresAt: nowMs() + voteTTL.Milliseconds(),
	}
	r.mark("vote")
	r.audit(m, "vote.start", env.Type, false)
	return nil
}

// castVote moves m to the yes or no side of the running vote.
func (r *Room) castVote(m Member, id string, yes bool) {
	v := r.st.Vote
	if v == nil || v.ID != id {
		r.out.Send(m.ID, Encode("toast", map[string]any{"msg": "The vote has ended", "kind": "info"}))
		return
	}
	n := *v
	n.Yes = without(v.Yes, m.ID)
	n.No = without(v.No, m.ID)
	if yes {
		n.Yes = append(n.Yes, m.ID)
	} else {
		n.No = append(n.No, m.ID)
	}
	r.st.Vote = &n
	r.mark("vote")
}

// without returns a copy of ids minus id (never nil: it goes on the wire).
func without(ids []string, id string) []string {
	out := make([]string, 0, len(ids)+1)
	for _, x := range ids {
		if x != id {
			out = append(out, x)
		}
	}
	return out
}

// voteStale reports why the running vote no longer makes sense, or "".
func (r *Room) voteStale() string {
	v := r.st.Vote
	switch {
	case !r.st.VoteMode:
		return "mode vote dimatikan"
	case r.st.Locks.Playback:
		return "playback is locked by the host"
	case r.currentID() != r.vote.itemID:
		return "the song has changed"
	case v.Action == "playNow" && !slices.ContainsFunc(r.st.Queue, func(it Item) bool { return it.ID == r.vote.target }):
		return "the song is no longer in the queue"
	case v.Action == "play" && r.st.Status == StatusPlaying:
		return "the song is already playing"
	case v.Action == "pause" && r.st.Status == StatusPaused:
		return "the song is already paused"
	}
	return ""
}

// settleVote drops ballots of members who left, then cancels, passes, fails or
// keeps the running vote.
func (r *Room) settleVote() {
	v := r.st.Vote
	if v == nil {
		return
	}
	if why := r.voteStale(); why != "" {
		r.endVote("Vote dibatalkan: "+why, "info")
		return
	}
	gone := func(id string) bool { return r.member(id) == nil }
	yes := slices.DeleteFunc(slices.Clone(v.Yes), gone)
	no := slices.DeleteFunc(slices.Clone(v.No), gone)
	total := len(r.st.Members)
	needed := total/2 + 1
	if len(yes) != len(v.Yes) || len(no) != len(v.No) || needed != v.Needed {
		n := *v
		n.Yes, n.No, n.Needed = yes, no, needed
		r.st.Vote = &n
		r.mark("vote")
	}
	switch {
	case len(yes) >= needed:
		r.passVote()
	case len(yes) == 0 || total-len(no) < needed:
		r.endVote("Vote rejected", "info")
	case nowMs() >= v.ExpiresAt:
		r.endVote("Vote habis waktu", "info")
	}
}

func (r *Room) endVote(msg, kind string) {
	r.st.Vote, r.vote = nil, pendingVote{}
	r.mark("vote")
	r.toastAll(msg, kind)
}

// passVote runs the voted command in the proposer's name.
func (r *Room) passVote() {
	p := r.vote
	r.endVote("Vote lolos", "success")
	pre := r.auditBefore(p.env)
	if err := r.playbackCommand(p.env); err != nil {
		r.toastAll(err.Error(), "error")
		return
	}
	r.auditAfter(p.actor, p.env, pre)
}
