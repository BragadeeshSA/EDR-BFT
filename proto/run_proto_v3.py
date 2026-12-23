"""Extra prototype runs: PBFT with tree relay run by all nodes (N = K), and larger pools with 20% double voters."""
import json,subprocess,os
here=os.path.dirname(os.path.abspath(__file__))
def go(c):
    r=subprocess.run([here+'/proto'],input=json.dumps(c),capture_output=True,text=True)
    return json.loads(r.stdout) if r.returncode==0 else dict(ok=False,err=r.stderr[:400])
def sim(c):
    s=dict(Proto='pbft-tree',N=c['N'],K=0,LeafOnly=True,Blocks=c['Slots'],Txs=c['Txs'],TxB=c['TxB'],BW=c['BW'],Delay=c['Delay'],Jit=c['Jit'],Fan=4,Cores=1,Ver=45e-6,Sign=23e-6,Timeout=5,Seed=c['Seed'])
    return json.loads(subprocess.run([here+'/../sim/sim'],input=json.dumps(s),capture_output=True,text=True).stdout)
B=dict(Epochs=1,Slots=10,Txs=100,TxB=5000,Fan=4,BW=1e8,Delay=.05,Jit=.1)
out={'pbft':[],'large':[]}
for n in(13,25,31,43):
    for s in range(5):
        c={**B,'N':n,'K':n,'Seed':s+1}; out['pbft'].append(dict(cfg=c,proto=go(c),sim=sim(c)))
    a=out['pbft'][-5:]; print(n,[x['proto'].get('tps',x['proto'].get('err')) for x in a],[x['sim']['tps'] for x in a],flush=True)
for s in range(20):
    c=dict(N=80,K=25,Epochs=8,Slots=6,Txs=20,TxB=500,Fan=4,BW=1e8,Delay=.02,Jit=.1,Equiv=16,Silent=0,Slow=4,Seed=300+s)
    r=go(c); out['large'].append(dict(cfg=c,proto=r)); print(s,{k:v for k,v in r.items() if k in('ok','err','honestExcluded','excluded','equivNotYetExcluded','sameChainSeedsCommittees','poolLeft','seedLatency')},flush=True)
json.dump(out,open(here+'/proto_v3.json','w'))
