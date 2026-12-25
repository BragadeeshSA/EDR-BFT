"""Related committee designs under equal conditions (tag REL) and mixed network conditions (tag FLD).
Usage: python run_v4.py (needs ./sim: go build -o sim .)"""
import json,subprocess,os,time
from concurrent.futures import ThreadPoolExecutor
here=os.path.dirname(os.path.abspath(__file__))
BASE=dict(Txs=2000,TxB=500,BW=1e8,Delay=.05,Jit=.1,Fan=4,Cores=4,Ver=45e-6,Sign=23e-6,Pair=1.02e-3,BlsSign=.46e-3,Timeout=5.0,LeafOnly=True,N=1000)
W={1:(10,0),8:(40,12)}
REG=dict(Regions=5,RNear=.005,RLo=.03,RHi=.13); BWS=dict(BWSpread=.5); LOS=dict(Loss=.01,RTO=.2)
COND={'regions':REG,'links':BWS,'loss':LOS,'all':{**REG,**BWS,**LOS}}
jobs=[]
def add(tag,name,reps,w,**kw):
    b,s=W[w]
    if w==1 and kw['Proto']=='pbft-tree': b=3
    for i in range(reps): jobs.append((tag,name,{**BASE,**kw,'Pipe':w,'Blocks':b,'Skip':s,'Seed':2000+i}))
for w in(1,8):
    for k in(4,10,21,181,229): add('REL','pbft-committee',10,w,Proto='edr',K=k)
    for k in(181,229): add('REL','hotstuff-committee',10,w,Proto='hotstuff',K=k)
    for n,c in COND.items():
        for p,k in(('edr',181),('hotstuff',181),('hotstuff',0),('pbft-tree',0)):
            add('FLD',n,(3 if w==8 else 10) if p=='pbft-tree' else 10,w,Proto=p,K=k,**c)
def one(j):
    t=time.time(); r=subprocess.run([here+'/sim'],input=json.dumps(j[2]),capture_output=True,text=True)
    return dict(tag=j[0],name=j[1],cfg=j[2],secs=round(time.time()-t,2),**(json.loads(r.stdout) if r.returncode==0 else dict(err=r.stderr[:300])))
if __name__=='__main__':
    jobs.sort(key=lambda j:j[2]['Blocks']*(2e6 if j[2]['Proto']=='pbft-tree' else 2*j[2]['K']**2 if j[2]['Proto']=='edr' else 7000))
    out=[]
    with ThreadPoolExecutor(2) as ex:
        for r in ex.map(one,jobs):
            out.append(r)
            if len(out)%20==0: json.dump(out,open(here+'/v4.json','w')); print(len(out),len(jobs),flush=True)
    json.dump(out,open(here+'/v4.json','w')); print('done',len(out),'errors',sum('err' in r for r in out))
