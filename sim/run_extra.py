"""Extra sweeps for the paper. Usage: python run_extra.py (needs ./sim)"""
import json,subprocess,os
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
for N in(100,200,500,1000,2000,5000,10000): add('HC',10,Proto='hotstuff',N=N,K=ks(N,.2,1e-6))
for b in(.10,.15,.20,.25,.30):
    for p in('edr','hotstuff'): add('BETA',5,Proto=p,N=1000,K=ks(1000,b,1e-6),Beta=b)
for e in(1e-3,1e-6,1e-9,1e-12): add('EPS',5,Proto='edr',N=1000,K=ks(1000,.2,e),Eps=e)
def one(j):
    r=subprocess.run([here+'/sim'],input=json.dumps({k:v for k,v in j[1].items() if k not in('Beta','Eps')}),capture_output=True,text=True)
    return dict(tag=j[0],cfg=j[1],**(json.loads(r.stdout) if r.returncode==0 else dict(err=r.stderr[:300])))
if __name__=='__main__':
    with ThreadPoolExecutor(2) as ex: out=list(ex.map(one,jobs))
    json.dump(out,open(here+'/extra.json','w')); print('done',len(out),'errors',sum('err' in r for r in out))
