// Time of Algorithm 1 for large pools (one core).
package main
import ("crypto/sha256";"encoding/binary";"fmt";"time")
func draw(M,K int,seed [32]byte) []int32 {
	a:=make([]int32,M); for i:=range a {a[i]=int32(i)}
	var buf [40]byte; copy(buf[:],seed[:]); var h [32]byte; ctr,o:=uint64(0),32
	next:=func() uint32 { if o==32 {binary.BigEndian.PutUint64(buf[32:],ctr);h=sha256.Sum256(buf[:]);ctr++;o=0}; x:=binary.BigEndian.Uint32(h[o:]);o+=4;return x }
	for i:=0;i<K;i++ { r:=uint64(M-i); lim:=(uint64(1)<<32)/r*r; x:=uint64(next()); for x>=lim {x=uint64(next())}; j:=i+int(x%r); a[i],a[j]=a[j],a[i] }
	return a[:K] }
func main(){ for _,c:=range [][2]int{{1000,181},{10000,223},{1000000,300}} { n:=100; t:=time.Now(); for i:=0;i<n;i++ {s:=sha256.Sum256([]byte{byte(i)});draw(c[0],c[1],s)}; fmt.Printf("{\"M\":%d,\"K\":%d,\"ms\":%.4f}\n",c[0],c[1],time.Since(t).Seconds()*1000/float64(n)) } }
