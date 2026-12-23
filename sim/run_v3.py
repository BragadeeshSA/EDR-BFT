"""Runs with several blocks in flight, silent nodes in every role, network I/O cost per message.
Usage: python run_v3.py (needs ./sim: go build -o sim .)"""
import json,subprocess,os,time
from concurrent.futures import ThreadPoolExecutor
from scipy.stats import hypergeom
here=os.path.dirname(os.path.abspath(__file__))
BASE=dict(Txs=2000,TxB=500,BW=1e8,Delay=.05,Jit=.1,Fan=4,Cores=4,Ver=45e-6,Sign=23e-6,Pair=1.02e-3,BlsSign=.46e-3,Timeout=5.0,Blocks=10,LeafOnly=True)
def ks(M,b,e=1e-6): return next(K for K in range(4,M+1,3) if hypergeom.sf((K-1)//3,M,int(b*M+1e-9),K)<=e)
W={1:(10,0),2:(24,8),4:(24,8),8:(40,12),16:(64,24),32:(100,36)}
jobs=[]
def add(tag,reps,w,**kw):
    b,s=W[w]
    if w==1 and kw['Proto']=='pbft-tree' and kw['N']>=1000: b=3
    for i in range(reps): jobs.append((tag,{**BASE,**kw,'Pipe':w,'Blocks':b,'Skip':s,'Seed':2000+i}))
def four(N,K): return [('edr',K),('hotstuff',K),('hotstuff',0),('pbft-tree',0)]
for w in(1,2,4,8,16):
    for p,k in four(1000,181): add('W',3 if p=='pbft-tree' else 10,w,Proto=p,N=1000,K=k)
for N in(100,200,500,2000,5000,10000):
    for p,k in four(N,ks(N,.2)):
        if p=='pbft-tree' and N>2000: continue
        add('NP',1 if p=='pbft-tree' and N==2000 else 3 if p=='pbft-tree' else 10,8,Proto=p,N=N,K=k)
for b in(.10,.15,.25,.30):
    for p in('edr','hotstuff'): add('BP',3,8,Proto=p,N=1000,K=ks(1000,b),)
for q in(.1,.2):
    for w in(1,8):
        for p,k in four(1000,181): add('FA',3 if p=='pbft-tree' else 10,w,Proto=p,N=1000,K=k,Silent=q,SilentL=q)
for m in(0,2e-6,10e-6,50e-6):
    for p,k in four(1000,181): add('MC',1 if p=='pbft-tree' else 5,32,Proto=p,N=1000,K=k,BW=1e9,Msg=m)
for m in(10e-6,50e-6):
    for p,k in four(1000,181): add('ML',1 if p=='pbft-tree' else 5,8,Proto=p,N=1000,K=k,Msg=m)
def one(j):
    t=time.time(); r=subprocess.run([here+'/sim'],input=json.dumps(j[1]),capture_output=True,text=True)
    return dict(tag=j[0],cfg=j[1],secs=round(time.time()-t,2),**(json.loads(r.stdout) if r.returncode==0 else dict(err=r.stderr[:300])))
if __name__=='__main__':
    jobs.sort(key=lambda j:-(j[1]['Blocks']*(2*j[1]['N']**2 if j[1]['Proto']=='pbft-tree' else 2*j[1]['K']**2 if j[1]['Proto']=='edr' else 7*j[1]['N'])))
    out=[]
    with ThreadPoolExecutor(2) as ex:
        for r in ex.map(one,jobs):
            out.append(r)
            if len(out)%25==0: json.dump(out,open(here+'/v3.json','w')); print(len(out),len(jobs),flush=True)
    json.dump(out,open(here+'/v3.json','w')); print('done',len(out),'errors',sum('err' in r for r in out))
