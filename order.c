// Monte Carlo of choosing the pool after the seed is known, with Algorithm 1 and randomly placed Byzantine nodes.
// Draw words come from a splitmix64 generator in place of SHA-256 (speed); the mapping to nodes is Algorithm 1.
#include <stdio.h>
#include <stdlib.h>
#include <stdint.h>
#include <string.h>
static uint64_t sm(uint64_t*s){uint64_t z=(*s+=0x9E3779B97F4A7C15ULL);z=(z^(z>>30))*0xBF58476D1CE4E5B9ULL;z=(z^(z>>27))*0x94D049BB133111EBULL;return z^(z>>31);}
int main(int c,char**v){int N=atoi(v[1]),F=atoi(v[2]),K=atoi(v[3]),x=atoi(v[4]);long T=atol(v[5]);int f=(K-1)/3;uint64_t g=atol(v[6]);
 long bad=0,tot=0,badsets=0;int*id=malloc(N*4),*a=malloc(N*4),*B=malloc(N*4),*ex=malloc(N*4);
 for(long t=0;t<T;t++){
  for(int i=0;i<N;i++){id[i]=i;B[i]=0;ex[i]=-1;}
  for(int i=0;i<F;i++){int j=i+sm(&g)%(N-i);int q=id[i];id[i]=id[j];id[j]=q;B[id[i]]=1;if(i<x)ex[id[i]]=i;}
  uint64_t seed=sm(&g);int hit=0;
  for(uint32_t m=0;m<(1u<<x);m++){int n=0;for(int i=0;i<N;i++)if(!(ex[i]>=0&&(m>>ex[i]&1)))a[n++]=i;
   uint64_t s=seed;int by=0;
   for(int i=0;i<K;i++){uint32_t r=n-i;uint64_t lim=((1ULL<<32)/r)*r;uint32_t w;do w=(uint32_t)sm(&s);while(w>=lim);int j=i+w%r;int q=a[i];a[i]=a[j];a[j]=q;by+=B[a[i]];}
   if(by>f){hit=1;badsets++;}tot++;}
  bad+=hit;}
 printf("N=%d F=%d K=%d x=%d trials=%ld P(any)=%.6g per-pool=%.6g ratio=%.2f of %d pools\n",N,F,K,x,T,(double)bad/T,(double)badsets/tot,((double)bad/T)/((double)badsets/tot),1<<x);}
