"""Runs the sweeps with one block at a time. Usage: python run_all.py (needs ./sim: go build -o sim .)"""
import json,subprocess,os,sys
from concurrent.futures import ThreadPoolExecutor
from scipy.stats import hypergeom
here=os.path.dirname(os.path.abspath(__file__))
BASE=dict(Txs=2000,TxB=500,BW=1e8,Delay=.05,Jit=.1,Fan=4,Cores=4,Ver=45e-6,Sign=23e-6,Pair=1.02e-3,BlsSign=.46e-3,Timeout=5.0,Blocks=10,LeafOnly=True)
def ks(M,b,e):
    F=int(b*M+1e-9)
    return next(K for K in range(4,M+1,3) if hypergeom.sf((K-1)//3,M,F,K)<=e)
jobs=[]
def add(tag,reps,**kw):
    for s in range(reps): jobs.append((tag,{**BASE,**kw,'Seed':1000+s}))
K1000=ks(1000,.2,1e-6)
for N in(100,200,500,1000,2000,5000,10000):
    add('N',10,Proto='edr',N=N,K=ks(N,.2,1e-6)); add('N',10,Proto='hotstuff',N=N)
    if N<=1000: add('N',10 if N<1000 else 5,Proto='pbft-direct',N=N,Blocks=10 if N<1000 else 3); 
    if N<=2000: add('N',10 if N<1000 else 5 if N==1000 else 3,Proto='pbft-tree',N=N,Blocks=10 if N<1000 else 3)
for K in(7,13,31,61,100,151,181,199,259,400): add('K',10,Proto='edr',N=1000,K=K)
for T in(100,250,500,1000,2000,4000,8000):
    add('T',10,Proto='edr',N=1000,K=K1000,Txs=T); add('T',10,Proto='hotstuff',N=1000,Txs=T); add('T',3,Proto='pbft-tree',N=1000,Txs=T,Blocks=3)
for s in(0,.1,.2,.3,.33): add('S',10,Proto='edr',N=K1000,K=K1000,Silent=s)
for b in(1,2,3,5): add('L',10,Proto='edr',N=1000,K=K1000,BadLead=b)
for bw in(1e8,1e9):
    for d in(.005,.05,.1):
        for p in('edr','hotstuff','pbft-tree'): add('B',10 if p!='pbft-tree' else 3,Proto=p,N=1000,K=K1000 if p=='edr' else 0,BW=bw,Delay=d,Blocks=10 if p!='pbft-tree' else 3)
for N in(100,200,500,1000,2000,5000,10000): add('R',10,Proto='edr',N=N,K=ks(N,.2,1e-6),LeafOnly=False)   # ablation: all members relay
for d in(2,3,4,6,8): add('F',10,Proto='edr',N=1000,K=K1000,Fan=d)
def one(j):
    r=subprocess.run([here+'/sim'],input=json.dumps(j[1]),capture_output=True,text=True)
    if r.returncode: return dict(tag=j[0],cfg=j[1],err=r.stderr[:400])
    return dict(tag=j[0],cfg=j[1],**json.loads(r.stdout))
if __name__=='__main__':
    heavy=lambda j:j[1]['Proto'].startswith('pbft') and j[1]['N']>=2000
    out=[]
    with ThreadPoolExecutor(2) as ex:
        for i,r in enumerate(ex.map(one,[j for j in jobs if not heavy(j)])):
            out.append(r)
            if i%100==0: print(i,len(jobs),flush=True)
    for j in jobs:
        if heavy(j): out.append(one(j))
    json.dump(out,open(here+'/../results/sweeps.json','w')); print('done',len(out),'errors',sum('err' in r for r in out))
    for r in out:
        if 'err' in r: print(r['tag'],r['cfg'],r['err'][:200]); break
