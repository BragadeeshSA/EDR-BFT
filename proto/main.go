// edr-proto: working prototype of EDR-BFT. Every node is a separate TCP endpoint on the
// loopback interface and runs the real protocol: Ed25519 transactions and votes, quorum
// certificates, equivocation evidence, pool freeze, BLS12-381 threshold seed, committee draw.
// Link bandwidth and propagation delay are emulated at the sender and the receiver.
// Not included: view change; key resharing is replaced by a trusted dealer.
package main

import (
	"bytes"
	"container/heap"
	"crypto/ed25519"
	"crypto/sha256"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"io"
	"math"
	"math/big"
	"math/rand"
	"net"
	"os"
	"sort"
	"sync"
	"time"

	blst "github.com/supranational/blst/bindings/go"
)

type Cfg struct {
	N, K, Epochs, Slots, Txs, TxB, Fan int
	BW, Delay, Jit                     float64
	Equiv, Silent, Slow                int // Byzantine double voters, silent nodes, honest nodes with 10x delay
	Seed                               int64
}

const (
	kBlock = iota
	kPrep
	kCommit
	kLearn
	kShare
	kPull
	kSync
)

type Msg struct {
	At                      int64 // emulated arrival time, ns
	Kind                    byte
	Epoch, Slot, From, Rank int32
	Hash                    [32]byte
	Sig                     [96]byte
	Body, Cert              []byte
	Size                    float64 // charged on the emulated link
}

func (m *Msg) enc() []byte {
	b := make([]byte, 8+1+16+32+96+8+8, 8+1+16+32+96+16+len(m.Body)+len(m.Cert))
	binary.LittleEndian.PutUint64(b, uint64(m.At))
	b[8] = m.Kind
	for i, v := range []int32{m.Epoch, m.Slot, m.From, m.Rank} {
		binary.LittleEndian.PutUint32(b[9+4*i:], uint32(v))
	}
	copy(b[25:], m.Hash[:])
	copy(b[57:], m.Sig[:])
	binary.LittleEndian.PutUint32(b[153:], uint32(len(m.Body)))
	binary.LittleEndian.PutUint32(b[157:], uint32(len(m.Cert)))
	binary.LittleEndian.PutUint64(b[161:], math.Float64bits(m.Size))
	return append(append(b, m.Body...), m.Cert...)
}
func dec(r io.Reader) (*Msg, error) {
	b := make([]byte, 169)
	if _, e := io.ReadFull(r, b); e != nil {
		return nil, e
	}
	m := &Msg{At: int64(binary.LittleEndian.Uint64(b)), Kind: b[8]}
	for i, p := range []*int32{&m.Epoch, &m.Slot, &m.From, &m.Rank} {
		*p = int32(binary.LittleEndian.Uint32(b[9+4*i:]))
	}
	copy(m.Hash[:], b[25:])
	copy(m.Sig[:], b[57:])
	m.Body = make([]byte, binary.LittleEndian.Uint32(b[153:]))
	m.Cert = make([]byte, binary.LittleEndian.Uint32(b[157:]))
	m.Size = math.Float64frombits(binary.LittleEndian.Uint64(b[161:]))
	if _, e := io.ReadFull(r, m.Body); e != nil {
		return nil, e
	}
	_, e := io.ReadFull(r, m.Cert)
	return m, e
}

type inq []*Msg

func (q inq) Len() int           { return len(q) }
func (q inq) Less(i, j int) bool { return q[i].At < q[j].At }
func (q inq) Swap(i, j int)      { q[i], q[j] = q[j], q[i] }
func (q *inq) Push(x any)        { *q = append(*q, x.(*Msg)) }
func (q *inq) Pop() any          { o := *q; x := o[len(o)-1]; *q = o[:len(o)-1]; return x }

// ---- threshold BLS: secret shared by a dealer, one polynomial per epoch, same group key ----
var ord, _ = new(big.Int).SetString("73eda753299d7d483339d80809a1d80553bda402fffe5bfeffffffff00000001", 16)
var dst = []byte("EDR-BFT-SEED-V1")

type Dealer struct {
	secret *big.Int
	pk     *blst.P1Affine
	seed   int64
}

func toSK(x *big.Int) *blst.SecretKey {
	var b [32]byte
	x.FillBytes(b[:])
	return new(blst.SecretKey).Deserialize(b[:])
}
func newDealer(seed int64) *Dealer {
	s := new(big.Int).Rand(rand.New(rand.NewSource(seed)), ord)
	return &Dealer{s, new(blst.P1Affine).From(toSK(s)), seed}
}
func (d *Dealer) share(epoch, rank, t int) *blst.SecretKey {
	r := rand.New(rand.NewSource(d.seed*1000003 + int64(epoch)))
	y, x, p := new(big.Int).Set(d.secret), big.NewInt(int64(rank+1)), big.NewInt(1)
	for i := 1; i < t; i++ {
		p.Mod(p.Mul(p, x), ord)
		y.Mod(y.Add(y, new(big.Int).Mul(new(big.Int).Rand(r, ord), p)), ord)
	}
	return toSK(y)
}
func combine(sh map[int]*blst.P2Affine) *blst.P2Affine {
	ids := []int{}
	for i := range sh {
		ids = append(ids, i)
	}
	sort.Ints(ids)
	acc := new(blst.P2)
	for _, i := range ids {
		num, den := big.NewInt(1), big.NewInt(1)
		for _, j := range ids {
			if j != i {
				num.Mod(num.Mul(num, big.NewInt(int64(j+1))), ord)
				den.Mod(den.Mul(den, big.NewInt(int64(j-i))), ord)
			}
		}
		l := num.Mul(num, den.ModInverse(den, ord))
		l.Mod(l, ord)
		var le [32]byte
		be := l.FillBytes(make([]byte, 32))
		for k := range be {
			le[31-k] = be[k]
		}
		var p blst.P2
		p.FromAffine(sh[i])
		acc.AddAssign(p.Mult(le[:], 256))
	}
	return acc.ToAffine()
}

// ---- committee draw (Algorithm 1) ----
func draw(seed [32]byte, pool []int, k int) []int {
	a := append([]int{}, pool...)
	ctr := uint64(0)
	var buf []byte
	for i := 0; i < k; i++ {
		r := uint64(len(a) - i)
		lim := (uint64(1) << 32) / r * r
		for {
			if len(buf) < 4 {
				h := sha256.Sum256(append(append([]byte{}, seed[:]...), be64(ctr)...))
				buf = h[:]
				ctr++
			}
			x := uint64(binary.BigEndian.Uint32(buf))
			buf = buf[4:]
			if x < lim {
				j := i + int(x%r)
				a[i], a[j] = a[j], a[i]
				break
			}
		}
	}
	return a[:k]
}
func be64(x uint64) []byte { b := make([]byte, 8); binary.BigEndian.PutUint64(b, x); return b }
func voteMsg(kind byte, e, s int32, h [32]byte) []byte {
	return append([]byte{'E', 'D', 'R', kind, byte(e), byte(e >> 8), byte(s), byte(s >> 8)}, h[:]...)
}
func poolRoot(e int, prev [32]byte, pool []int) [32]byte {
	b := append(be64(uint64(e)), prev[:]...)
	for _, p := range pool {
		b = append(b, be64(uint64(p))...)
	}
	return sha256.Sum256(b)
}

// ---- shared, read-only after start ----
type World struct {
	c      Cfg
	pub    []ed25519.PublicKey
	txs    []byte // Txs transactions of TxB bytes: payload || signature
	cpub   ed25519.PublicKey
	d      *Dealer
	addr   []string
	equiv  map[int]bool
	silent map[int]bool
	slow   map[int]bool
	mu     sync.Mutex
	start  map[[2]int32]time.Time
	com    map[[2]int32][]time.Time
	learn  map[[2]int32][]time.Time
	seedT  []float64
	left   int
	done   chan bool
}

type slotState struct {
	body         []byte
	hash         [32]byte
	have, sp, sc bool
	prep, comm   map[int32][]byte // verified votes for hash
	early        []*Msg
	lsig         [96]byte
	late         time.Time      // first vote seen without the block
	seen         map[int32]*Msg // first prepare vote of each sender
	committed    bool
}
type Node struct {
	w     *World
	id    int
	sk    ed25519.PrivateKey
	conns map[int]net.Conn
	oq    []outItem
	omu   sync.Mutex
	ocv   *sync.Cond
	in    chan *Msg
	core  chan *Msg
	r     *rand.Rand
	// protocol state
	epoch    int
	pool     []int
	seed     [32]byte
	seedSig  []byte
	com      []int
	learners []int
	rank     int // committee rank, or -1
	lpos     int
	sl       map[int32]*slotState
	next     int32 // next slot to apply
	future   []*Msg
	bad      map[int]bool // proven equivocators in finalised blocks up to the freeze
	evid     map[int][]byte
	shares   map[int]*blst.P2Affine
	root     [32]byte
	frozen   bool
	frozenAt time.Time
	nextPool []int
	newSeed  []byte
	waitSeed bool
	chain    [][32]byte
	coms     [][]int
	arch     map[[2]int32]*Msg // finalised blocks with certificates, served on request
	idle     time.Time
	asked    time.Time
	r2       *rand.Rand
	excl     []int
	lastH    [32]byte
}
type outItem struct {
	to int
	m  Msg
	q  time.Time
}

func (n *Node) send(to int, m Msg) {
	if n.w.silent[n.id] {
		return
	}
	m.From = int32(n.id)
	n.omu.Lock()
	n.oq = append(n.oq, outItem{to, m, time.Now()})
	n.omu.Unlock()
	n.ocv.Signal()
}
func (n *Node) uplink() {
	free := time.Now()
	c := n.w.c
	d := c.Delay
	if n.w.slow[n.id] {
		d *= 10
	}
	for {
		n.omu.Lock()
		for len(n.oq) == 0 {
			n.ocv.Wait()
		}
		it := n.oq[0]
		n.oq = n.oq[1:]
		n.omu.Unlock()
		if it.q.After(free) {
			free = it.q
		}
		free = free.Add(time.Duration(it.m.Size * 8 / c.BW * 1e9))
		it.m.At = free.Add(time.Duration(d * (1 + c.Jit*n.r.ExpFloat64()) * 1e9)).UnixNano()
		time.Sleep(time.Until(free))
		cn := n.conns[it.to]
		if cn == nil {
			var e error
			if cn, e = net.Dial("tcp", n.w.addr[it.to]); e != nil {
				return
			}
			n.conns[it.to] = cn
		}
		cn.Write(it.m.enc())
	}
}
func (n *Node) listen(l net.Listener) {
	for {
		c, e := l.Accept()
		if e != nil {
			return
		}
		go func() {
			for {
				m, e := dec(c)
				if e != nil {
					return
				}
				n.in <- m
			}
		}()
	}
}
func (n *Node) downlink() {
	q := &inq{}
	free := time.Now()
	for {
		if q.Len() == 0 {
			heap.Push(q, <-n.in)
			continue
		}
		at := time.Unix(0, (*q)[0].At)
		if w := time.Until(at); w > 0 {
			select {
			case m := <-n.in:
				heap.Push(q, m)
			case <-time.After(w):
			}
			continue
		}
		select {
		case m := <-n.in:
			heap.Push(q, m)
			continue
		default:
		}
		m := heap.Pop(q).(*Msg)
		if at = time.Unix(0, m.At); at.After(free) {
			free = at
		}
		free = free.Add(time.Duration(m.Size * 8 / n.w.c.BW * 1e9))
		time.Sleep(time.Until(free))
		n.core <- m
	}
}

func (n *Node) f() int { return (n.w.c.K - 1) / 3 }
func (n *Node) q() int { return 2*n.f() + 1 }
func (n *Node) slot(s int32) *slotState {
	S := n.sl[s]
	if S == nil {
		S = &slotState{prep: map[int32][]byte{}, comm: map[int32][]byte{}, seen: map[int32]*Msg{}}
		n.sl[s] = S
	}
	return S
}
func (n *Node) enter(e int) {
	n.epoch = e
	n.sl, n.next, n.evid = map[int32]*slotState{}, 0, map[int][]byte{}
	n.shares, n.frozen, n.newSeed, n.waitSeed = map[int]*blst.P2Affine{}, false, nil, false
	n.com = draw(n.seed, n.pool, n.w.c.K)
	for i, x := range n.com { // view change is not implemented: the first live member leads
		if !n.w.silent[x] {
			n.com[0], n.com[i] = n.com[i], n.com[0]
			break
		}
	}
	n.coms = append(n.coms, n.com)
	in := map[int]bool{}
	n.rank, n.lpos, n.learners = -1, -1, nil
	for i, x := range n.com {
		in[x] = true
		if x == n.id {
			n.rank = i
		}
	}
	for i := 0; i < n.w.c.N; i++ { // excluded nodes still receive the ledger
		if !in[i] {
			if i == n.id {
				n.lpos = len(n.learners)
			}
			n.learners = append(n.learners, i)
		}
	}
	if n.rank == 0 {
		n.propose(0)
	}
	old := n.future
	n.future = nil
	for _, m := range old {
		n.handle(m)
	}
}

// block body: prev hash | #evidence | evidence... | seed signature (96, last slot) | transactions
func (n *Node) propose(s int32) {
	last := s == int32(n.w.c.Slots-1)
	if last && n.newSeed == nil {
		n.waitSeed = true
		return
	}
	b := bytes.NewBuffer(nil)
	b.Write(n.lastH[:])
	ids := []int{}
	for i := range n.evid {
		if !n.bad[i] {
			ids = append(ids, i)
		}
	}
	sort.Ints(ids)
	b.WriteByte(byte(len(ids)))
	for _, i := range ids {
		b.Write(n.evid[i])
	}
	if last {
		b.Write(n.newSeed)
	} else {
		b.Write(make([]byte, 96))
	}
	b.Write(n.w.txs)
	body := b.Bytes()
	k := [2]int32{int32(n.epoch), s}
	n.w.mu.Lock()
	n.w.start[k] = time.Now()
	n.w.mu.Unlock()
	m := &Msg{Kind: kBlock, Epoch: int32(n.epoch), Slot: s, Body: body, Hash: sha256.Sum256(body)}
	copy(m.Sig[:], ed25519.Sign(n.sk, voteMsg(kBlock, m.Epoch, s, m.Hash)))
	n.relayBlock(m, 0)
	n.accept(m, false)
}
func (n *Node) blockSize() float64 { return float64(n.w.c.Txs*n.w.c.TxB) + 300 }
func (n *Node) relayBlock(m *Msg, rank int) {
	for c := rank*n.w.c.Fan + 1; c <= rank*n.w.c.Fan+n.w.c.Fan && c < n.w.c.K; c++ {
		x := *m
		x.Rank, x.Size = int32(c), n.blockSize()
		n.send(n.com[c], x)
	}
}
func (n *Node) base() int { return n.w.c.K - (n.w.c.K-1+n.w.c.Fan-1)/n.w.c.Fan }
func (n *Node) relayLearn(m *Msg, pos int) {
	for c := pos * n.w.c.Fan; c < pos*n.w.c.Fan+n.w.c.Fan && c < len(n.learners); c++ {
		x := *m
		x.Rank, x.Size = int32(c), n.blockSize()+64*float64(n.q())
		n.send(n.learners[c], x)
	}
}

const evLen = 4 + 4 + 4 + 2*(32+64)

func (n *Node) checkEvidence(ev []byte) (int, bool) {
	id := int(binary.LittleEndian.Uint32(ev))
	e, s := int32(binary.LittleEndian.Uint32(ev[4:])), int32(binary.LittleEndian.Uint32(ev[8:]))
	var a, b [32]byte
	copy(a[:], ev[12:])
	copy(b[:], ev[108:])
	return id, id < n.w.c.N && a != b && ed25519.Verify(n.w.pub[id], voteMsg(kPrep, e, s, a), ev[44:108]) && ed25519.Verify(n.w.pub[id], voteMsg(kPrep, e, s, b), ev[140:204])
}
func (n *Node) validBody(b []byte, h [32]byte, s int32) bool {
	if sha256.Sum256(b) != h {
		return false
	}
	ne := int(b[32])
	for i := 0; i < ne; i++ {
		if _, ok := n.checkEvidence(b[33+i*evLen : 33+(i+1)*evLen]); !ok {
			return false
		}
	}
	o := 33 + ne*evLen + 96
	for t := b[o:]; len(t) > 0; t = t[n.w.c.TxB:] {
		if !ed25519.Verify(n.w.cpub, t[:n.w.c.TxB-64], t[n.w.c.TxB-64:n.w.c.TxB]) {
			return false
		}
	}
	return true
}
func (n *Node) bcast(m Msg) {
	m.Size = 200
	for i, x := range n.com {
		if i != n.rank {
			n.send(x, m)
		}
	}
}
func (n *Node) accept(m *Msg, check bool) {
	S := n.slot(m.Slot)
	if S.have {
		return
	}
	if check && (!ed25519.Verify(n.w.pub[n.com[0]], voteMsg(kBlock, m.Epoch, m.Slot, m.Hash), m.Sig[:64]) || !n.validBody(m.Body, m.Hash, m.Slot)) {
		return
	}
	S.have, S.body, S.hash, S.lsig = true, m.Body, m.Hash, m.Sig
	v := Msg{Kind: kPrep, Epoch: m.Epoch, Slot: m.Slot, Hash: m.Hash}
	copy(v.Sig[:], ed25519.Sign(n.sk, voteMsg(kPrep, m.Epoch, m.Slot, m.Hash)))
	S.prep[int32(n.id)] = append([]byte{}, v.Sig[:64]...)
	n.bcast(v)
	if n.w.equiv[n.id] { // double vote for another block of the same slot
		x := v
		x.Hash = sha256.Sum256(m.Hash[:])
		copy(x.Sig[:], ed25519.Sign(n.sk, voteMsg(kPrep, m.Epoch, m.Slot, x.Hash)))
		n.bcast(x)
	}
	old := S.early
	S.early = nil
	for _, x := range old {
		n.vote(x)
	}
	n.progress(m.Slot)
}
func (n *Node) vote(m *Msg) {
	S := n.slot(m.Slot)
	if m.Kind == kPrep {
		if p := S.seen[m.From]; p == nil {
			S.seen[m.From] = m
		} else if p.Hash != m.Hash && n.evid[int(m.From)] == nil {
			ev := make([]byte, 12, evLen)
			binary.LittleEndian.PutUint32(ev, uint32(m.From))
			binary.LittleEndian.PutUint32(ev[4:], uint32(m.Epoch))
			binary.LittleEndian.PutUint32(ev[8:], uint32(m.Slot))
			ev = append(append(append(append(ev, p.Hash[:]...), p.Sig[:64]...), m.Hash[:]...), m.Sig[:64]...)
			if _, ok := n.checkEvidence(ev); ok {
				n.evid[int(m.From)] = ev
			}
		}
	}
	if !S.have {
		if len(S.early) == 0 {
			S.late = time.Now()
		}
		S.early = append(S.early, m)
		return
	}
	set := S.prep
	if m.Kind == kCommit {
		set = S.comm
	}
	if m.Hash != S.hash || set[m.From] != nil || (m.Kind == kPrep && S.sc) || S.committed {
		return
	}
	if ed25519.Verify(n.w.pub[m.From], voteMsg(m.Kind, m.Epoch, m.Slot, m.Hash), m.Sig[:64]) {
		set[m.From] = append([]byte{}, m.Sig[:64]...)
	}
	n.progress(m.Slot)
}
func (n *Node) progress(s int32) {
	S := n.slot(s)
	if S.have && !S.sc && len(S.prep) >= n.q() {
		S.sc = true
		v := Msg{Kind: kCommit, Epoch: int32(n.epoch), Slot: s, Hash: S.hash}
		copy(v.Sig[:], ed25519.Sign(n.sk, voteMsg(kCommit, v.Epoch, s, S.hash)))
		S.comm[int32(n.id)] = append([]byte{}, v.Sig[:64]...)
		n.bcast(v)
	}
	if S.sc && !S.committed && len(S.comm) >= n.q() {
		S.committed = true
		n.stamp(n.w.com, s)
		cert := []byte{}
		c := 0
		for id, sg := range S.comm {
			if c < n.q() {
				cert = append(append(cert, be64(uint64(id))...), sg...)
				c++
			}
		}
		fin := &Msg{Kind: kLearn, Epoch: int32(n.epoch), Slot: s, Hash: S.hash, Body: S.body, Cert: cert}
		n.arch[[2]int32{fin.Epoch, s}] = fin
		if pos := n.w.c.K - 1 - n.rank; pos < n.base() {
			n.relayLearn(fin, pos)
		}
		n.apply()
	}
}
func (n *Node) stamp(t map[[2]int32][]time.Time, s int32) {
	n.w.mu.Lock()
	k := [2]int32{int32(n.epoch), s}
	t[k] = append(t[k], time.Now())
	n.w.mu.Unlock()
}

// apply finalised blocks in order: evidence, freeze, seed, epoch change
func (n *Node) apply() {
	c := n.w.c
	for {
		S := n.sl[n.next]
		if S == nil || !S.committed {
			return
		}
		s := n.next
		n.next++
		n.idle = time.Now()
		n.chain = append(n.chain, S.hash)
		n.lastH = S.hash
		freeze := int32(c.Slots / 2)
		ne := int(S.body[32])
		for i := 0; i < ne; i++ {
			id, _ := n.checkEvidence(S.body[33+i*evLen : 33+(i+1)*evLen])
			n.bad[id] = true // blocks after the freeze take effect one epoch later, see below
		}
		if s == freeze { // the pool of the next epoch is now fixed by finalised blocks only
			n.nextPool = nil
			for _, p := range n.pool {
				if !n.bad[p] {
					n.nextPool = append(n.nextPool, p)
				} else {
					n.excl = append(n.excl, p)
				}
			}
			n.root = poolRoot(n.epoch+1, n.seed, n.nextPool)
			n.frozen, n.frozenAt = true, time.Now()
			if n.rank >= 0 {
				sg := new(blst.P2Affine).Sign(n.w.d.share(n.epoch, n.rank, n.q()), n.root[:], dst)
				m := Msg{Kind: kShare, Epoch: int32(n.epoch), Rank: int32(n.rank)}
				copy(m.Sig[:], sg.Compress())
				n.shares[n.rank] = sg
				n.bcast(m)
				n.trySeed()
			}
		}
		last := s == int32(c.Slots-1)
		if last {
			o := 33 + ne*evLen
			sg := new(blst.P2Affine).Uncompress(S.body[o : o+96])
			if sg == nil || !sg.Verify(true, n.w.d.pk, true, n.root[:], dst) {
				panic("invalid seed in block")
			}
			n.seed = sha256.Sum256(S.body[o : o+96])
			n.pool = n.nextPool
			if n.epoch+1 >= c.Epochs {
				n.w.mu.Lock()
				if !n.w.silent[n.id] {
					n.w.left--
				}
				if n.w.left == 0 && !n.w.silent[n.id] {
					close(n.w.done)
				}
				n.w.mu.Unlock()
				n.epoch = 1 << 30
				return
			}
			n.enter(n.epoch + 1)
			return
		}
		if n.rank == 0 {
			n.propose(s + 1)
		}
	}
}
func (n *Node) trySeed() {
	if !n.frozen || n.newSeed != nil || len(n.shares) < n.q() {
		return
	}
	pick := map[int]*blst.P2Affine{}
	for i, s := range n.shares {
		if len(pick) < n.q() {
			pick[i] = s
		}
	}
	sg := combine(pick)
	if !sg.Verify(true, n.w.d.pk, true, n.root[:], dst) {
		return // a bad share: wait for more (not exercised in the tests)
	}
	n.newSeed = sg.Compress()
	n.w.mu.Lock()
	n.w.seedT = append(n.w.seedT, time.Since(n.frozenAt).Seconds())
	n.w.mu.Unlock()
	if n.waitSeed {
		n.waitSeed = false
		n.propose(int32(n.w.c.Slots - 1))
	}
}

// tick asks a random committee member for a block that others already vote on or that is overdue
func (n *Node) tick() {
	if n.epoch >= n.w.c.Epochs || n.w.silent[n.id] {
		return
	}
	d := time.Duration(n.w.c.Delay * 1e9)
	x := time.Duration(float64(n.w.c.Fan) * n.blockSize() * 8 / n.w.c.BW * 1e9) // one relay step
	S := n.sl[n.next]
	missing := n.rank >= 0 && S != nil && !S.have && len(S.early) > 0 && time.Since(S.late) > 4*d+2*x
	if (missing || time.Since(n.idle) > 40*d+8*x) && time.Since(n.asked) > 4*d {
		n.asked = time.Now()
		to := n.com[n.r2.Intn(len(n.com))]
		if to != n.id {
			n.send(to, Msg{Kind: kPull, Epoch: int32(n.epoch), Slot: n.next, Size: 200})
		}
	}
}
func (n *Node) handle(m *Msg) {
	if m.Kind == kPull {
		k := [2]int32{m.Epoch, m.Slot}
		if a := n.arch[k]; a != nil {
			x := *a
			x.Kind, x.Size = kSync, n.blockSize()+64*float64(n.q())
			n.send(int(m.From), x)
		} else if int(m.Epoch) == n.epoch && n.rank >= 0 && n.sl[m.Slot] != nil && n.sl[m.Slot].have {
			S := n.sl[m.Slot]
			n.send(int(m.From), Msg{Kind: kBlock, Epoch: m.Epoch, Slot: m.Slot, Rank: -1, Hash: S.hash, Sig: S.lsig, Body: S.body, Size: n.blockSize()})
		}
		return
	}
	if int(m.Epoch) > n.epoch {
		n.future = append(n.future, m)
		return
	}
	if int(m.Epoch) < n.epoch {
		return
	}
	switch m.Kind {
	case kBlock:
		if n.rank > 0 {
			if m.Rank >= 0 {
				n.relayBlock(m, int(m.Rank))
			} // cut-through: relay before verification
			n.accept(m, true)
		}
	case kPrep, kCommit:
		if n.rank >= 0 {
			n.vote(m)
		}
	case kShare:
		if n.rank >= 0 {
			if s := new(blst.P2Affine).Uncompress(m.Sig[:]); s != nil {
				n.shares[int(m.Rank)] = s
				n.trySeed()
			}
		}
	case kLearn, kSync:
		S := n.slot(m.Slot)
		if S.committed || (m.Kind == kLearn && n.rank >= 0) {
			return
		}
		if m.Kind == kLearn {
			n.relayLearn(m, n.base()+int(m.Rank))
		}
		ok := map[uint64]bool{}
		in := map[uint64]bool{}
		for _, x := range n.com {
			in[uint64(x)] = true
		}
		for c := m.Cert; len(c) >= 72; c = c[72:] {
			id := binary.BigEndian.Uint64(c)
			if in[id] && ed25519.Verify(n.w.pub[id], voteMsg(kCommit, m.Epoch, m.Slot, m.Hash), c[8:72]) {
				ok[id] = true
			}
		}
		if len(ok) < n.q() || !n.validBody(m.Body, m.Hash, m.Slot) {
			return
		}
		S.body, S.hash, S.committed, S.have = m.Body, m.Hash, true, true
		n.arch[[2]int32{m.Epoch, m.Slot}] = &Msg{Epoch: m.Epoch, Slot: m.Slot, Hash: m.Hash, Body: m.Body, Cert: m.Cert}
		if n.rank < 0 {
			n.stamp(n.w.learn, m.Slot)
		}
		n.apply()
	}
}

func main() {
	var c Cfg
	if e := json.NewDecoder(os.Stdin).Decode(&c); e != nil {
		panic(e)
	}
	r := rand.New(rand.NewSource(c.Seed))
	w := &World{c: c, d: newDealer(c.Seed + 7), equiv: map[int]bool{}, silent: map[int]bool{}, slow: map[int]bool{},
		start: map[[2]int32]time.Time{}, com: map[[2]int32][]time.Time{}, learn: map[[2]int32][]time.Time{}, done: make(chan bool)}
	p := r.Perm(c.N)
	for i, x := range p {
		if i < c.Equiv {
			w.equiv[x] = true
		} else if i < c.Equiv+c.Silent {
			w.silent[x] = true
		} else if i < c.Equiv+c.Silent+c.Slow {
			w.slow[x] = true
		}
	}
	cp, csk, _ := ed25519.GenerateKey(r)
	w.cpub = cp
	for i := 0; i < c.Txs; i++ {
		t := make([]byte, c.TxB-64)
		r.Read(t)
		w.txs = append(append(w.txs, t...), ed25519.Sign(csk, t)...)
	}
	w.left = c.N - c.Silent
	nodes := make([]*Node, c.N)
	pool := make([]int, c.N)
	for i := range nodes {
		pool[i] = i
		pk, sk, _ := ed25519.GenerateKey(r)
		w.pub = append(w.pub, pk)
		l, e := net.Listen("tcp", "127.0.0.1:0")
		if e != nil {
			panic(e)
		}
		w.addr = append(w.addr, l.Addr().String())
		n := &Node{w: w, id: i, sk: sk, conns: map[int]net.Conn{}, in: make(chan *Msg, 65536), core: make(chan *Msg, 65536),
			r: rand.New(rand.NewSource(c.Seed*131 + int64(i))), bad: map[int]bool{}, arch: map[[2]int32]*Msg{}, idle: time.Now(), r2: rand.New(rand.NewSource(c.Seed*17 + int64(i)))}
		n.ocv = sync.NewCond(&n.omu)
		nodes[i] = n
		go n.listen(l)
	}
	seed := sha256.Sum256(be64(uint64(c.Seed)))
	// the first leader is live and honest; later leaders are redrawn below if they are not
	for ; ; seed = sha256.Sum256(seed[:]) {
		x := draw(seed, pool, c.K)[0]
		if !w.silent[x] && !w.equiv[x] {
			break
		}
	}
	for _, n := range nodes {
		n.pool, n.seed = append([]int{}, pool...), seed
		go n.uplink()
		go n.downlink()
	}
	t0 := time.Now()
	for _, n := range nodes {
		n := n
		go func() {
			n.enter(0)
			tk := time.NewTicker(time.Duration(c.Delay * 1e9))
			for {
				select {
				case m := <-n.core:
					n.handle(m)
				case <-tk.C:
					n.tick()
				}
			}
		}()
	}
	out := map[string]any{"ok": true}
	select {
	case <-w.done:
	case <-time.After(150 * time.Second):
		out["ok"] = false
		w.mu.Lock()
		out["left"] = w.left
		w.mu.Unlock()
	}
	time.Sleep(100 * time.Millisecond)
	w.mu.Lock()
	defer w.mu.Unlock()
	fT := (c.K - 1) / 3
	lat, end, l95, nl := 0.0, 0.0, 0.0, 0
	for k, st := range w.start {
		ts := w.com[k]
		sort.Slice(ts, func(i, j int) bool { return ts[i].Before(ts[j]) })
		if len(ts) > fT {
			lat += ts[fT].Sub(st).Seconds() + c.Delay
			nl++
			end = math.Max(end, ts[fT].Sub(t0).Seconds())
		}
		if L := w.learn[k]; len(L) > 0 {
			sort.Slice(L, func(i, j int) bool { return L[i].Before(L[j]) })
			l95 += L[int(math.Ceil(.95*float64(len(L))))-1].Sub(st).Seconds()
		}
	}
	out["lat"], out["tps"], out["learn95"], out["blocks"] = lat/float64(nl), float64(nl*c.Txs)/end, l95/float64(nl), nl
	if out["ok"].(bool) { // consistency checks over all nodes
		ref := nodes[0]
		for _, n := range nodes {
			if !w.silent[n.id] {
				ref = n
			}
		}
		same, wrong, reuse, missed := true, 0, 0, 0
		for _, n := range nodes {
			if w.silent[n.id] {
				continue
			}
			if len(n.chain) != len(ref.chain) || n.seed != ref.seed || fmt.Sprint(n.coms) != fmt.Sprint(ref.coms) {
				same = false
			}
			for i := range n.chain {
				if same && n.chain[i] != ref.chain[i] {
					same = false
				}
			}
		}
		ex := map[int]bool{}
		for _, x := range ref.excl {
			ex[x] = true
			if !w.equiv[x] {
				wrong++
			}
		}
		for i := range w.equiv {
			if !ex[i] {
				missed++
			}
		}
		in := map[int]bool{}
		for _, x := range ref.pool {
			in[x] = true
		}
		for x := range ex {
			if in[x] {
				reuse++
			}
		}
		out["sameChainSeedsCommittees"], out["honestExcluded"], out["excluded"], out["equivNotYetExcluded"], out["excludedStillInPool"] = same, wrong, len(ex), missed, reuse
		out["chain"], out["poolLeft"] = len(ref.chain), len(ref.pool)
		s := 0.0
		for _, x := range w.seedT {
			s += x
		}
		out["seedLatency"] = s / float64(len(w.seedT))
	}
	b, _ := json.Marshal(out)
	fmt.Println(string(b))
}
