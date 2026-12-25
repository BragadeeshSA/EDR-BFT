// edr-bft simulator: discrete-event simulator for BFT consensus with and without a committee.
// Each node has a FIFO uplink, a FIFO downlink and a CPU; links add a base
// propagation delay plus exponential jitter. One JSON config in, one JSON result out.
package main

import (
	"encoding/json"
	"fmt"
	"math"
	"math/rand"
	"os"
	"sort"
)

type Cfg struct {
	Proto    string  // pbft-direct | pbft-tree | hotstuff | edr
	N        int     // total nodes
	K        int     // committee size (edr, or hotstuff run by the committee)
	Pipe     int     // consensus instances in flight
	Silent   float64 // fraction of silent (crashed) committee members
	SilentL  float64 // fraction of silent learners
	Msg      float64 // s of network I/O work per message sent and per message received (one core)
	Skip     int     // blocks left out as warm-up in tpsSteady; the last Pipe blocks are left out too
	BadLead  int     // first BadLead slots start with a silent leader
	Blocks   int
	Txs      int     // transactions per block
	TxB      float64 // bytes per transaction
	BW       float64 // bit/s
	Delay    float64 // s one way
	Jit      float64 // mean jitter as fraction of Delay
	Fan      int
	LeafOnly bool // only leaves of the committee tree serve learners
	Cores    float64
	Ver      float64 // s per ed25519 verification
	Sign     float64
	Pair     float64 // s per BLS aggregate verification
	BlsSign  float64
	Timeout  float64
	Seed     int64
	Regions  int     // > 0: nodes are placed at random in this many regions (Delay is then not used)
	RNear    float64 // s one way inside a region
	RLo, RHi float64 // s one way between two regions, uniform per pair of regions
	BWSpread float64 // each node's bandwidth is uniform in BW*(1-x) .. BW*(1+x)
	Loss     float64 // probability that a message needs a retransmission (may repeat)
	RTO      float64 // s added by each retransmission
}

const (
	mBlock = iota
	mPrep
	mCommit
	mVote
	mQC
	mLearn
	mVC
	mTick
	mPull
)

type Ev struct {
	t    float64
	seq  int64
	to   int32
	g    int32 // group
	slot int32
	typ  uint8
	done bool // false: arrived at NIC, true: processed
	a    int32
	size float64
}
type H []Ev

func less(a, b *Ev) bool { return a.t < b.t || (a.t == b.t && a.seq < b.seq) }
func (h *H) push(e Ev) {
	*h = append(*h, e)
	s := *h
	i := len(s) - 1
	for i > 0 {
		p := (i - 1) / 4
		if !less(&s[i], &s[p]) {
			break
		}
		s[i], s[p] = s[p], s[i]
		i = p
	}
}
func (h *H) pop() Ev {
	s := *h
	r := s[0]
	n := len(s) - 1
	s[0] = s[n]
	s = s[:n]
	*h = s
	i := 0
	for {
		m := i
		for c := 4*i + 1; c <= 4*i+4 && c < n; c++ {
			if less(&s[c], &s[m]) {
				m = c
			}
		}
		if m == i {
			break
		}
		s[i], s[m] = s[m], s[i]
		i = m
	}
	return r
}

type Slot struct {
	start    float64
	have     []bool
	prep     []int32
	com      []int32
	sp, sc   []bool // sent prepare / commit
	done     []bool
	ndone    int
	doneT    float64 // (f+1)-th commit
	votes    int
	phase    []int32
	lphase   int32
	vc       int
	proposed bool
}
type Group struct {
	id    int
	mem   []int32
	idx   map[int32]int
	f, q  int
	lead  int // index in mem
	slots []*Slot
	learn []int32 // learners served by this group
}
type Sim struct {
	c              Cfg
	r              *rand.Rand
	now            float64
	seq            int64
	h              H
	up, down, cpu  []float64
	io             []float64
	liveL          int
	silent         []bool
	grp            []*Group
	msgs           int64
	bytes          float64
	learnT         []float64
	nlearn         []int
	stop           bool
	lat            []float64
	started, ldone int
	bw             []float64
	reg            []int
	rd             [][]float64
}

func (s *Sim) delay(a, b int32) float64 {
	d := s.c.Delay
	if s.c.Regions > 0 {
		d = s.rd[s.reg[a]][s.reg[b]]
	}
	d *= 1 + s.c.Jit*s.r.ExpFloat64()
	if s.c.Loss > 0 {
		for s.r.Float64() < s.c.Loss {
			d += s.c.RTO
		}
	}
	return d
}

// conditions that differ between nodes; drawn from their own source, so every protocol gets the same network for a seed
func (s *Sim) conditions() {
	r := rand.New(rand.NewSource(s.c.Seed + 777))
	s.bw = make([]float64, s.c.N)
	s.reg = make([]int, s.c.N)
	for i := range s.bw {
		s.bw[i] = s.c.BW
		if s.c.BWSpread > 0 {
			s.bw[i] = s.c.BW * (1 + s.c.BWSpread*(2*r.Float64()-1))
		}
		if s.c.Regions > 0 {
			s.reg[i] = r.Intn(s.c.Regions)
		}
	}
	s.rd = make([][]float64, s.c.Regions)
	for i := range s.rd {
		s.rd[i] = make([]float64, s.c.Regions)
		s.rd[i][i] = s.c.RNear
		for j := 0; j < i; j++ {
			s.rd[i][j] = s.c.RLo + (s.c.RHi-s.c.RLo)*r.Float64()
			s.rd[j][i] = s.rd[i][j]
		}
	}
}
func (s *Sim) push(e Ev) { s.seq++; e.seq = s.seq; s.h.push(e) }
func (s *Sim) send(from, to int32, size float64, e Ev) {
	if s.silent[from] {
		return
	}
	s.io[from] = math.Max(s.now, s.io[from]) + s.c.Msg
	t := math.Max(s.io[from], s.up[from]) + size*8/s.bw[from]
	s.up[from] = t
	s.msgs++
	s.bytes += size
	if s.silent[to] {
		return
	}
	e.t = t + s.delay(from, to)
	e.to = to
	e.size = size
	s.push(e)
}
func (s *Sim) work(n int32, w float64) { s.cpu[n] = math.Max(s.now, s.cpu[n]) + w/s.c.Cores }
func (s *Sim) blockB() float64         { return float64(s.c.Txs)*s.c.TxB + 300 }

const voteB = 200.0

func mkQ(n int) (int, int) { f := (n - 1) / 3; return f, (n+f)/2 + 1 }

func (g *Group) slot(i int) *Slot {
	for len(g.slots) <= i {
		n := len(g.mem)
		g.slots = append(g.slots, &Slot{have: make([]bool, n), prep: make([]int32, n), com: make([]int32, n),
			sp: make([]bool, n), sc: make([]bool, n), done: make([]bool, n), phase: make([]int32, n)})
	}
	return g.slots[i]
}

// children of rank i in a Fan-ary tree rooted at the leader (rank = offset from leader)
func (s *Sim) forward(g *Group, rank int, sl int, size float64, extra float64) {
	n := len(g.mem)
	src := g.mem[(g.lead+rank)%n]
	s.fwdTo(g, src, rank, sl, size)
}
func (s *Sim) fwdTo(g *Group, src int32, rank, sl int, size float64) {
	n := len(g.mem)
	for c := rank*s.c.Fan + 1; c <= rank*s.c.Fan+s.c.Fan && c < n; c++ {
		to := g.mem[(g.lead+c)%n]
		if s.silent[to] { // orphans are re-served by the live ancestor after a pull timeout
			s.push(Ev{t: s.now + 4*s.c.Delay, to: src, g: int32(g.id), slot: int32(sl), typ: mTick, done: true, a: int32(c + 10), size: size})
			continue
		}
		s.send(src, to, size, Ev{g: int32(g.id), slot: int32(sl), typ: mBlock, a: int32(c)})
	}
}
func (s *Sim) propose(g *Group, sl int, size float64) {
	S := g.slot(sl)
	if S.proposed {
		return
	}
	S.proposed = true
	L := g.mem[g.lead]
	s.work(L, s.c.Sign)
	if s.c.Proto == "pbft-direct" {
		n := len(g.mem)
		for c := 1; c < n; c++ {
			s.send(L, g.mem[(g.lead+c)%n], size, Ev{g: int32(g.id), slot: int32(sl), typ: mBlock, a: -1})
		}
	} else {
		s.fwdTo(g, L, 0, sl, size)
	}
	if s.c.Pipe > 1 {
		s.push(Ev{t: s.up[L], to: L, typ: mTick, done: true, a: -2})
	}
	s.accept(g, g.lead, sl)
}
func (s *Sim) pipeNext(g *Group) {
	L := g.mem[g.lead]
	if s.started+1 >= s.c.Blocks || s.started+1-s.ldone >= s.c.Pipe {
		return
	}
	if s.up[L] > s.now+1e-12 {
		s.push(Ev{t: s.up[L], to: L, typ: mTick, done: true, a: -2})
		return
	}
	s.started++
	s.startSlot(g, s.started)
}

func (s *Sim) bcast(g *Group, i, sl int, typ uint8) {
	me := g.mem[i]
	for j, to := range g.mem {
		if j != i {
			s.send(me, to, voteB, Ev{g: int32(g.id), slot: int32(sl), typ: typ})
		}
	}
}

// member i has a valid proposal for slot sl
func (s *Sim) accept(g *Group, i, sl int) {
	S := g.slot(sl)
	if S.have[i] {
		return
	}
	S.have[i] = true
	if s.c.Proto == "hotstuff" {
		s.hsVote(g, i, sl, 1)
		return
	}
	s.work(g.mem[i], s.c.Sign)
	S.sp[i] = true
	S.prep[i]++
	s.bcast(g, i, sl, mPrep)
	s.check(g, i, sl)
}
func (s *Sim) check(g *Group, i, sl int) {
	S := g.slot(sl)
	if S.have[i] && !S.sc[i] && int(S.prep[i]) >= g.q {
		S.sc[i] = true
		S.com[i]++
		s.work(g.mem[i], s.c.Sign)
		s.bcast(g, i, sl, mCommit)
	}
	if S.sc[i] && !S.done[i] && int(S.com[i]) >= g.q {
		s.commit(g, i, sl)
	}
}
func (s *Sim) hsVote(g *Group, i, sl int, ph int32) {
	S := g.slot(sl)
	S.phase[i] = ph
	L := g.mem[g.lead]
	s.work(g.mem[i], s.c.BlsSign)
	if i == g.lead {
		s.hsCount(g, sl, ph)
		return
	}
	s.send(g.mem[i], L, voteB, Ev{g: int32(g.id), slot: int32(sl), typ: mVote, a: ph})
}
func (s *Sim) hsCount(g *Group, sl int, ph int32) {
	S := g.slot(sl)
	if ph != S.lphase+1 {
		return
	}
	S.votes++
	if S.votes < g.q {
		return
	}
	S.votes = 0
	S.lphase = ph
	L := g.mem[g.lead]
	s.work(L, s.c.Pair) // combine shares and check the certificate once
	t := s.now
	s.now = s.cpu[L]
	for j, to := range g.mem {
		if j != g.lead {
			s.send(L, to, voteB, Ev{g: int32(g.id), slot: int32(sl), typ: mQC, a: ph})
		}
	}
	s.now = t
	if ph == 3 {
		s.commit(g, g.lead, sl)
	} else {
		s.hsVote(g, g.lead, sl, ph+1)
	}
}

func (s *Sim) commit(g *Group, i, sl int) {
	S := g.slot(sl)
	if S.done[i] {
		return
	}
	S.done[i] = true
	S.ndone++
	if S.ndone == g.f+1 {
		S.doneT = s.now
		if len(g.learn) > 0 && s.c.SilentL > 0 {
			for r := range g.mem { // learners below a silent committee leaf
				if p := len(g.mem) - 1 - r; s.silent[g.mem[(g.lead+r)%len(g.mem)]] && p < s.base(g) && p*s.c.Fan < len(g.learn) {
					s.push(Ev{t: s.now + 4*s.c.Delay, g: int32(g.id), slot: int32(sl), typ: mPull, done: true, a: int32(p)})
				}
			}
		}
	}
	me := g.mem[i]
	if len(g.learn) > 0 { // committee leaves serve the learners first
		pos := len(g.mem) - 1 - ((i - g.lead + len(g.mem)) % len(g.mem))
		s.toLearners(g, me, pos, sl)
	}
	if i == g.lead {
		if s.c.Pipe > 1 {
			s.ldone++
			s.pipeNext(g)
		} else if sl+1 < s.c.Blocks {
			s.startSlot(g, sl+1)
		}
	}
}

// size and verification cost of a commit certificate: q Ed25519 signatures, or one BLS aggregate plus a bitmap
func (s *Sim) certB(g *Group) float64 {
	if s.c.Proto == "hotstuff" {
		return 96 + float64(len(g.mem))/8
	}
	return 64 * float64(g.q)
}
func (s *Sim) certV(g *Group) float64 {
	if s.c.Proto == "hotstuff" {
		return s.c.Pair
	}
	return float64(g.q) * s.c.Ver
}

// base is the number of committee positions that serve learners
func (s *Sim) base(g *Group) int {
	n := len(g.mem)
	if s.c.LeafOnly {
		return n - (n-1+s.c.Fan-1)/s.c.Fan
	}
	return n
}
func (s *Sim) serve(g *Group, me int32, pos, sl int, cert float64) {
	for c := pos * s.c.Fan; c < pos*s.c.Fan+s.c.Fan && c < len(g.learn); c++ {
		if s.silent[g.learn[c]] {
			s.push(Ev{t: s.now + 4*s.c.Delay, g: int32(g.id), slot: int32(sl), typ: mPull, done: true, a: int32(s.base(g) + c)})
			continue
		}
		s.send(me, g.learn[c], s.blockB()+cert, Ev{g: int32(g.id), slot: int32(sl), typ: mLearn, a: int32(c)})
	}
}
func (s *Sim) toLearners(g *Group, me int32, pos, sl int) {
	cert := s.certB(g)
	if s.c.LeafOnly && pos < len(g.mem) && pos >= s.base(g) {
		return // internal committee member: no learner duty
	}
	s.serve(g, me, pos, sl, cert)
}
func (s *Sim) relayLearner(g *Group, me int32, pos, sl int) {
	cert := s.certB(g)
	s.serve(g, me, pos, sl, cert)
}
func (s *Sim) startSlot(g *Group, sl int) {
	S := g.slot(sl)
	S.start = s.now
	if sl < s.c.BadLead {
		// silent leader: every replica times out and asks the next leader to take over
		n := len(g.mem)
		nl := (g.lead + 1) % n
		for k := 0; k < n && s.silent[g.mem[nl]]; k++ {
			nl = (nl + 1) % n
		}
		t0 := s.now
		s.now += s.c.Timeout
		old := g.lead
		g.lead = nl
		for j := range g.mem {
			if j != old && j != nl {
				s.send(g.mem[j], g.mem[nl], voteB+64*float64(g.q), Ev{g: int32(g.id), slot: int32(sl), typ: mVC})
			}
		}
		S.vc++
		s.now = t0
		return
	}
	s.propose(g, sl, s.blockB())
}

func (s *Sim) run() {
	for len(s.h) > 0 && !s.stop {
		e := s.h.pop()
		s.now = e.t
		if !e.done { // NIC + CPU admission
			var g *Group
			g = s.grp[e.g]
			i := -1
			if e.typ != mLearn {
				i = g.idx[e.to]
			}
			t := math.Max(s.now, s.down[e.to]) + e.size*8/s.bw[e.to]
			s.down[e.to] = t
			if s.c.Msg > 0 {
				s.io[e.to] = math.Max(t, s.io[e.to]) + s.c.Msg
				t = s.io[e.to]
			}
			w := 0.0
			switch e.typ {
			case mBlock:
				w = s.c.Ver + float64(s.c.Txs)*s.c.Ver
			case mPrep, mCommit:
				S := g.slot(int(e.slot))
				if (e.typ == mPrep && S.sc[i]) || S.done[i] {
					continue // quorum already reached: dropped unverified
				}
				w = s.c.Ver
			case mVC, mVote:
				w = 2e-6
				if e.typ == mVC {
					w = s.c.Ver
				}
			case mQC:
				w = s.c.Pair
			case mLearn:
				w = s.certV(g) + float64(s.c.Txs)*s.c.Ver
			}
			s.cpu[e.to] = math.Max(t, s.cpu[e.to]) + w/s.c.Cores
			e.t = s.cpu[e.to]
			e.done = true
			if e.typ == mBlock && e.a >= 0 { // cut-through: relay on receipt, before verification
				tt := s.now
				s.now = t
				s.fwdTo(g, e.to, int(e.a), int(e.slot), e.size)
				s.now = tt
			}
			if e.typ == mLearn {
				tt := s.now
				s.now = t
				s.relayLearner(g, e.to, s.base(g)+int(e.a), int(e.slot))
				s.now = tt
			}
			s.push(e)
			continue
		}
		if e.typ == mPull {
			g := s.grp[e.g]
			m := g.mem[s.r.Intn(len(g.mem))]
			for s.silent[m] {
				m = g.mem[s.r.Intn(len(g.mem))]
			}
			s.serve(g, m, int(e.a), int(e.slot), s.certB(g))
			continue
		}
		if e.typ == mTick {
			if e.a == -2 {
				s.pipeNext(s.grp[0])
			} else {
				g := s.grp[e.g]
				s.fwdTo(g, e.to, int(e.a-10), int(e.slot), e.size)
			}
			continue
		}
		g := s.grp[e.g]
		sl := int(e.slot)
		switch e.typ {
		case mBlock:
			s.accept(g, g.idx[e.to], sl)
		case mPrep:
			i := g.idx[e.to]
			g.slot(sl).prep[i]++
			s.check(g, i, sl)
		case mCommit:
			i := g.idx[e.to]
			g.slot(sl).com[i]++
			s.check(g, i, sl)
		case mVote:
			s.hsCount(g, sl, e.a)
		case mQC:
			i := g.idx[e.to]
			if e.a == 3 {
				s.commit(g, i, sl)
			} else {
				s.hsVote(g, i, sl, e.a+1)
			}
		case mVC:
			S := g.slot(sl)
			S.vc++
			if S.vc == g.q {
				s.propose(g, sl, s.blockB()+64*float64(g.q))
			}
		case mLearn:
			for len(s.nlearn) <= sl {
				s.nlearn = append(s.nlearn, 0)
				s.learnT = append(s.learnT, 0)
			}
			s.nlearn[sl]++
			if s.nlearn[sl] == int(math.Ceil(0.95*float64(s.liveL))) {
				s.learnT[sl] = s.now - g.slots[sl].start
			}
		}
	}
}

func (s *Sim) mkGroup(id int, mem []int32) *Group {
	g := &Group{id: id, mem: mem, idx: map[int32]int{}}
	for i, m := range mem {
		g.idx[m] = i
	}
	g.f, g.q = mkQ(len(mem))
	k := int(math.Round(s.c.Silent * float64(len(mem))))
	if k > g.f {
		k = g.f
	}
	for _, i := range s.r.Perm(len(mem) - 1)[:k] {
		s.silent[mem[i+1]] = true // leader (index 0) is live unless BadLead
	}
	return g
}

func main() {
	var c Cfg
	if err := json.NewDecoder(os.Stdin).Decode(&c); err != nil {
		panic(err)
	}
	s := &Sim{c: c, r: rand.New(rand.NewSource(c.Seed))}
	s.up, s.down, s.cpu, s.silent = make([]float64, c.N), make([]float64, c.N), make([]float64, c.N), make([]bool, c.N)
	s.io = make([]float64, c.N)
	s.conditions()
	p := make([]int32, c.N)
	for i, v := range s.r.Perm(c.N) {
		p[i] = int32(v)
	}
	out := map[string]any{}
	{
		k := c.N
		if c.Proto == "edr" || (c.Proto == "hotstuff" && c.K > 0) {
			k = c.K // hotstuff with K > 0: the same committee runs HotStuff instead of PBFT
		}
		g := s.mkGroup(0, p[:k])
		g.learn = p[k:]
		s.liveL = len(g.learn)
		if n := int(math.Round(c.SilentL * float64(len(g.learn)))); n > 0 {
			for _, i := range s.r.Perm(len(g.learn))[:n] {
				s.silent[g.learn[i]] = true
			}
			s.liveL -= n
		}
		s.grp = []*Group{g}
		s.startSlot(g, 0)
		s.run()
		last := g.slots[c.Blocks-1]
		L := []float64{}
		for _, S := range g.slots[:c.Blocks] {
			L = append(L, S.doneT-S.start+c.Delay)
		}
		m := 0.0
		for _, x := range L {
			m += x
		}
		dt := []float64{}
		for _, S := range g.slots[:c.Blocks] {
			dt = append(dt, S.doneT)
		}
		sort.Float64s(dt)
		if c.Skip > 0 {
			end := c.Blocks - 1 - c.Pipe // the last window drains without competition from new blocks
			out["tpsSteady"] = float64((end-c.Skip)*c.Txs) / (dt[end] - dt[c.Skip])
			out["doneT"] = dt
		}
		out["tps"] = float64(c.Blocks*c.Txs) / last.doneT
		out["lat"] = m / float64(len(L))
		if len(s.learnT) > 0 {
			q := 0.0
			for _, x := range s.learnT {
				q += x
			}
			out["learn95"] = q / float64(len(s.learnT))
		}
		out["msgsPerBlock"] = float64(s.msgs) / float64(c.Blocks)
		out["MBPerBlock"] = s.bytes / float64(c.Blocks) / 1e6
	}
	b, _ := json.Marshal(out)
	fmt.Println(string(b))
}
