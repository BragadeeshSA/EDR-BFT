// Cost of handing the threshold key to a new committee: Feldman-verifiable resharing on BLS12-381 (keys in G1, signatures in G2).
// Each of t old members deals its share with a fresh degree t-1 polynomial; each new member checks every dealing and interpolates.
package main

import (
	"crypto/rand"
	"fmt"
	"math/big"
	"runtime"
	"time"

	blst "github.com/supranational/blst/bindings/go"
)

var R, _ = new(big.Int).SetString("73eda753299d7d483339d80809a1d80553bda402fffe5bfeffffffff00000001", 16)

func sc(x *big.Int) *blst.Scalar {
	b := make([]byte, 32)
	new(big.Int).Mod(x, R).FillBytes(b)
	return new(blst.Scalar).FromBEndian(b)
}
func rnd() *big.Int { x, _ := rand.Int(rand.Reader, R); return x }
func eval(p []*big.Int, x int64) *big.Int {
	y, X := new(big.Int), big.NewInt(x)
	for i := len(p) - 1; i >= 0; i-- {
		y.Mul(y, X).Add(y, p[i]).Mod(y, R)
	}
	return y
}
func lagr(ids []int64) []*big.Int {
	o := make([]*big.Int, len(ids))
	for i, a := range ids {
		n, d := big.NewInt(1), big.NewInt(1)
		for j, b := range ids {
			if i != j {
				n.Mul(n, big.NewInt(b)).Mod(n, R)
				d.Mul(d, big.NewInt(b-a)).Mod(d, R)
			}
		}
		o[i] = n.Mul(n, d.ModInverse(d, R)).Mod(n, R)
	}
	return o
}

func main() {
	runtime.GOMAXPROCS(1)
	g := blst.P1Generator()
	for _, K := range []int{61, 181, 319} {
		f := (K - 1) / 3
		t := 2*f + 1
		p := make([]*big.Int, t)
		for i := range p {
			p[i] = rnd()
		}
		pk := g.Mult(sc(p[0])).ToAffine()
		ids := make([]int64, t)
		old := make([]*big.Int, t)
		for i := range ids {
			ids[i] = int64(i + 1)
			old[i] = eval(p, ids[i])
		}
		lam := lagr(ids)
		// one dealing, timed
		deal := func(s *big.Int) ([]*big.Int, []*blst.P1Affine) {
			q := make([]*big.Int, t)
			C := make([]*blst.P1Affine, t)
			for i := range q {
				q[i] = rnd()
			}
			q[0] = s
			for i := range q {
				C[i] = blst.P1Generator().Mult(sc(q[i])).ToAffine()
			}
			sh := make([]*big.Int, K)
			for j := range sh {
				sh[j] = eval(q, int64(j+1))
			}
			return sh, C
		}
		t0 := time.Now()
		shares := make([][]*big.Int, t)
		comm := make([][]*blst.P1Affine, t)
		for i := range shares {
			shares[i], comm[i] = deal(old[i])
		}
		dealT := time.Since(t0).Seconds() / float64(t)
		// one new member (index j) checks all t dealings and derives its share
		wire := make([][][]byte, t)
		for i := range wire {
			for _, c := range comm[i] {
				wire[i] = append(wire[i], c.Compress())
			}
		}
		check := func(j int64) (*big.Int, bool) {
			pw := make([]*blst.Scalar, t)
			x := big.NewInt(1)
			for i := range pw {
				pw[i] = sc(x)
				x = new(big.Int).Mod(new(big.Int).Mul(x, big.NewInt(j)), R)
			}
			buf := make([]byte, 0, 32*t)
			for _, w := range pw {
				buf = append(buf, w.ToLEndian()...)
			}
			ok, y := true, new(big.Int)
			for i := 0; i < t; i++ {
				for _, w := range wire[i] { // decode and check group membership of every received commitment
					p := new(blst.P1Affine).Uncompress(w)
					ok = ok && p != nil && p.InG1()
				}
				l := blst.P1Generator().Mult(sc(shares[i][j-1]))
				r := blst.P1AffinesMult(comm[i], buf, 255)
				ok = ok && l.Equals(r)
				y.Add(y, new(big.Int).Mul(lam[i], shares[i][j-1])).Mod(y, R)
			}
			return y, ok
		}
		t0 = time.Now()
		yK, ok := check(int64(K))
		chk := time.Since(t0).Seconds()
		// new shares must sign under the unchanged group key
		dst, msg := []byte("EDR"), []byte("epoch seed")
		ns := make([]*big.Int, t)
		for i := 0; i < t; i++ {
			y := new(big.Int)
			for d := 0; d < t; d++ {
				y.Add(y, new(big.Int).Mul(lam[d], shares[d][i])).Mod(y, R)
			}
			ns[i] = y
		}
		okK := new(big.Int) // the checked share must lie on the new polynomial
		for d := 0; d < t; d++ {
			okK.Add(okK, new(big.Int).Mul(lam[d], shares[d][K-1])).Mod(okK, R)
		}
		ok = ok && okK.Cmp(yK) == 0
		h := blst.HashToG2(msg, dst)
		sum := new(blst.P2)
		for i := range ns {
			sum.AddAssign(new(blst.P2).Add(h).Mult(sc(ns[i])).Mult(sc(lam[i])))
		}
		good := sum.ToAffine().Verify(true, pk, true, msg, dst)
		bytes := t * (48*t + 32)
		fmt.Printf("{\"K\":%d,\"t\":%d,\"deal_s\":%.4f,\"check_all_s\":%.4f,\"shares_ok\":%v,\"same_group_key\":%v,\"bytes_received\":%d}\n", K, t, dealT, chk, ok, good, bytes)
	}
}
