package main

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"slices"
	"sync"
	"time"

	skipcap "github.com/skipcap-api/skipcap-go"
)

// session is the state of one server process: its counters, the tasks whose
// outcome it has not seen yet, and the calls by the fingerprint of their
// arguments. Finished entries are dropped; the counters stay.
type session struct {
	limit int
	now   func() time.Time

	mu        sync.Mutex
	sent      int
	pending   int // first submits of a key under way
	uncertain int // keys whose submit ended without an answer, a repeat under way too; each may have created a task
	done      int
	failed    int
	charged   int
	tasks     map[string]*taskInfo // unfinished tasks of this session by task_id
	calls     map[string]*call     // by fingerprint
	// recent keeps what the hints need about finished tasks, for a later
	// skipcap_get_result; bounded, so the state does not grow.
	recent    map[string]taskInfo
	recentIDs []string
	// chargeOpen: finished tasks with no charge decision yet, so that a charge
	// confirmed later is counted once; bounded to the newest maxRecent entries,
	// so in a very long session the charged counter is a lower bound.
	chargeOpen *fifoSet
	// forgotten: tasks the API answered 404 for while another read of their
	// result was under way; that read's terminal answer still counts once.
	forgotten map[string]bool
	reading   map[string]int // reads of a task's result under way
}

const maxRecent = 256

// maxTracked bounds the entries by fingerprint, and so the tasks whose result
// this session has not read, even when SKIPCAP_MAX_TASKS=0.
const maxTracked = 1024

// clock: a variable so that tests move the calendar. The session reads it
// without the monotonic reading (wall).
var clock = time.Now

// safeRepeat: the API keeps an Idempotency-Key for 24 hours; a repeat after
// that may become a new paid task. One hour is left as a margin.
const safeRepeat = 23 * time.Hour

// wall is the calendar time: Go's monotonic clock pauses while a Mac sleeps,
// whereas the API's 24-hour idempotency window does not.
func (s *session) wall() time.Time { return s.now().Round(0) }

type taskInfo struct {
	captchaType     string
	challenge       bool
	awsWafChallenge bool
	akamaiOneShot   bool
	fingerprint     string
}

func newSession(limit int) *session {
	return &session{limit: limit, now: func() time.Time { return clock() }, tasks: map[string]*taskInfo{}, calls: map[string]*call{}, recent: map[string]taskInfo{}, chargeOpen: newFIFOSet(maxRecent), forgotten: map[string]bool{}, reading: map[string]int{}}
}

func newKey() string {
	var b [16]byte
	_, _ = rand.Read(b[:])
	return "mcp-" + hex.EncodeToString(b[:])
}

// fingerprint of the normalized arguments: the picture by its bytes and the
// proxy as parsed, not as the agent wrote them.
func fingerprint(args solveArgs, image []byte) string {
	// A confirmation is not a value of the CAPTCHA: the same call with it stays the same call.
	args.NewTaskOK = false
	if image != nil {
		sum := sha256.Sum256(image)
		args.ImagePath, args.ImageURL, args.ImageBase64 = "", "", hex.EncodeToString(sum[:])
	}
	proxy, _ := args.proxy()
	args.Proxy = nil
	mat, _ := args.akamaiMaterial()
	args.Material = nil
	args.Cookies = cleanCookies(args.Cookies)
	body, _ := json.Marshal(struct {
		Args     solveArgs
		Proxy    *skipcap.TaskProxy
		Material *skipcap.AkamaiMaterial `json:",omitempty"`
	}{args, proxy, mat})
	sum := sha256.Sum256(body)
	return hex.EncodeToString(sum[:])
}

func (s *session) task(taskID string) (taskInfo, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if info, ok := s.tasks[taskID]; ok {
		return *info, true
	}
	info, ok := s.recent[taskID]
	return info, ok
}

// finish counts the first terminal answer of a task of this session once,
// also after a 404 for it, and lets the same arguments create a new task
// again. A charge confirmed by a later answer for a task that ended without
// one is counted then, once.
func (s *session) finish(taskID string, completed bool, charged *bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	isCharged := charged != nil && *charged
	first := s.forgotten[taskID]
	delete(s.forgotten, taskID)
	if !first && !s.drop(taskID) {
		if charged != nil && s.chargeOpen.remove(taskID) {
			if isCharged {
				s.charged++
			}
		}
		return
	}
	if completed {
		s.done++
	} else {
		s.failed++
	}
	switch {
	case isCharged:
		s.charged++
	case charged == nil:
		// No decision about the charge yet: a later answer may bring one.
		s.chargeOpen.add(taskID)
	}
}

// sayCharged is the charged a result for fp may say: none while a submit of
// fp may have made a task nobody has seen, and then e says so. fp "": the task
// is no longer linked to its CAPTCHA, so charged: false only while no CAPTCHA
// of the session may have made such a task.
func (s *session) sayCharged(fp string, charged *bool, e *toolError) (*bool, *toolError) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if charged == nil || *charged {
		return charged, e
	}
	if fp == "" {
		for _, c := range s.calls {
			if c.mayBeCharged() {
				return nil, e
			}
		}
		return charged, e
	}
	if c := s.calls[fp]; c == nil || !c.mayBeCharged() {
		return charged, e
	}
	return nil, withLostNote(e)
}

// startRead marks a read of the result of taskID under way; the returned
// function ends it. A 404 keeps a task in forgotten only while another read
// of it is under way.
func (s *session) startRead(taskID string) func() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.reading[taskID]++
	return func() {
		s.mu.Lock()
		defer s.mu.Unlock()
		if s.reading[taskID]--; s.reading[taskID] == 0 {
			delete(s.reading, taskID)
			delete(s.forgotten, taskID)
		}
	}
}

// forget drops a task the API does not know; its outcome stays unknown until
// a terminal answer read before the 404 comes.
func (s *session) forget(taskID string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	// The API no longer knows it: no later answer will decide its charge.
	s.chargeOpen.remove(taskID)
	if s.drop(taskID) && s.reading[taskID] > 1 {
		s.forgotten[taskID] = true
	}
}

// drop moves an unfinished task to the history and marks it ended in its
// entry. An entry without a lost submit goes; a call still waiting reads the
// task_id from its own submit.
func (s *session) drop(taskID string) bool {
	info, ok := s.tasks[taskID]
	if !ok {
		return false
	}
	delete(s.tasks, taskID)
	if c, ok := s.calls[info.fingerprint]; ok && c.taskID == taskID {
		c.taskEnded = true
		if !c.lost {
			delete(s.calls, info.fingerprint)
		}
	}
	s.recent[taskID] = *info
	s.recentIDs = append(s.recentIDs, taskID)
	if len(s.recentIDs) > maxRecent {
		delete(s.recent, s.recentIDs[0])
		s.recentIDs = s.recentIDs[1:]
	}
	return true
}

// ended: the task has ended for this session (or the API no longer knows it).
func (s *session) ended(taskID string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	_, open := s.tasks[taskID]
	return !open
}

type sessionCounters struct {
	Sent      int `json:"sent"`
	Completed int `json:"completed"`
	Failed    int `json:"failed"`
	Charged   int `json:"charged"`
	// Unknown: tasks whose outcome this session has not seen, and submits
	// that got no answer.
	Unknown      int      `json:"unknown"`
	UnknownTasks []string `json:"unknown_task_ids,omitempty"`
	// UnknownNoID: submits that got no answer, so no task_id.
	UnknownNoID int  `json:"unknown_without_task_id,omitempty"`
	Limit       *int `json:"limit,omitempty"`
	Left        *int `json:"left,omitempty"`
}

const maxListedTasks = 10

func (s *session) counters() sessionCounters {
	s.mu.Lock()
	defer s.mu.Unlock()
	c := sessionCounters{Sent: s.sent, Completed: s.done, Failed: s.failed, Charged: s.charged,
		Unknown: s.sent - s.done - s.failed + s.uncertain, UnknownNoID: s.uncertain}
	// The first maxListedTasks IDs in order, without sorting all of them.
	for id := range s.tasks {
		i, _ := slices.BinarySearch(c.UnknownTasks, id)
		if i < maxListedTasks {
			c.UnknownTasks = slices.Insert(c.UnknownTasks, i, id)
			c.UnknownTasks = c.UnknownTasks[:min(len(c.UnknownTasks), maxListedTasks)]
		}
	}
	if s.limit > 0 {
		limit, left := s.limit, max(0, s.limit-s.sent-s.pending-s.uncertain)
		c.Limit, c.Left = &limit, &left
	}
	return c
}

type fifoEntry struct {
	id  string
	seq uint64
}

// fifoSet is a set that keeps its newest cap members.
// Each insert carries a sequence number so evicting a stale removed copy never
// drops a later re-insertion of the same ID.
type fifoSet struct {
	cap   int
	next  uint64
	m     map[string]uint64
	order []fifoEntry
}

func newFIFOSet(capacity int) *fifoSet { return &fifoSet{cap: capacity, m: map[string]uint64{}} }

func (f *fifoSet) add(id string) {
	if _, ok := f.m[id]; ok {
		return
	}
	f.next++
	f.m[id] = f.next
	f.order = append(f.order, fifoEntry{id: id, seq: f.next})
	for len(f.order) > f.cap {
		head := f.order[0]
		f.order = f.order[1:]
		if f.m[head.id] == head.seq {
			delete(f.m, head.id)
		}
	}
}

// remove reports whether id was a member.
func (f *fifoSet) remove(id string) bool {
	if _, ok := f.m[id]; !ok {
		return false
	}
	delete(f.m, id)
	return true
}

func (f *fifoSet) len() int { return len(f.m) }
