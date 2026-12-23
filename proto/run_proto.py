"""Prototype runs : timing against the simulator, and protocol checks. Usage: python run_proto.py (needs ./proto and ../sim/sim)"""
import json,subprocess,os,sys
here=os.path.dirname(os.path.abspath(__file__))
def go(c):
    r=subprocess.run([here+'/proto'],input=json.dumps(c),capture_output=True,text=True)
    return json.loads(r.stdout) if r.returncode==0 else dict(ok=False,err=r.stderr[:300])
def sim(c):
    s=dict(Proto='edr',N=c['N'],K=c['K'],LeafOnly=True,Blocks=c['Slots'],Txs=c['Txs'],TxB=c['TxB'],BW=c['BW'],Delay=c['Delay'],Jit=c['Jit'],Fan=4,Cores=1,Ver=45e-6,Sign=23e-6,Timeout=5,Seed=c['Seed'])
    return json.loads(subprocess.run([here+'/../sim/sim'],input=json.dumps(s),capture_output=True,text=True).stdout)
B=dict(Epochs=1,Slots=10,Txs=100,TxB=5000,Fan=4,BW=1e8,Delay=.05,Jit=.1)
T=[dict(K=k) for k in(4,7,13,19,25,31,43)]+[dict(K=19,BW=b) for b in(2e7,5e7,2e8)]+[dict(K=19,Delay=d) for d in(.01,.025,.1)]
out={'timing':[],'checks':[]}
for t in T:
    for s in range(5):
        c={**B,**t,'N':2*t['K'],'Seed':s+1}; out['timing'].append(dict(cfg=c,proto=go(c),sim=sim(c)))
    json.dump(out,open(here+'/proto_results.json','w')); print(t,flush=True)
for s in range(20 if len(sys.argv)<2 else 0):
    c=dict(N=40,K=25,Epochs=8,Slots=6,Txs=20,TxB=500,Fan=4,BW=1e8,Delay=.02,Jit=.1,Equiv=5,Silent=3,Slow=3,Seed=100+s)
    out['checks'].append(dict(cfg=c,proto=go(c))); json.dump(out,open(here+'/proto_results.json','w'))
print('done')
