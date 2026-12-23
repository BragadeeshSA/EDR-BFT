// P(some pool among 2^x is unsafe) when the pool may be chosen after the seed is known. Algorithm 1 mapping.
#include <stdio.h>
#include <stdlib.h>
#include <stdint.h>
#include <string.h>
static inline uint64_t sm(uint64_t*s){uint64_t z=(*s+=0x9E3779B97F4A7C15ULL);z=(z^(z>>30))*0xBF58476D1CE4E5B9ULL;z=(z^(z>>27))*0x94D049BB133111EBULL;return z^(z>>31);}
int main(int c,char**v){int N=atoi(v[1]),F=atoi(v[2]),K=atoi(v[3]),x=atoi(v[4]);long T=atol(v[5]);uint64_t g=atol(v[6]);int f=(K-1)/3;
 static int id[20000];static uint8_t B[20000],a[20000];uint32_t w[4096];long bad=0,first=0;
 for(long t=0;t<T;t++){for(int i=0;i<N;i++)id[i]=i;memset(B,0,N);int e[32];
  for(int i=0;i<F;i++){int j=i+sm(&g)%(N-i);int q=id[i];id[i]=id[j];id[j]=q;B[id[i]]=1;if(i<x)e[i]=id[i];}
  for(int i=1;i<x;i++){int q=e[i],j=i;while(j&&e[j-1]>q){e[j]=e[j-1];j--;}e[j]=q;}
  for(int i=0;i<K+40;i++)w[i]=(uint32_t)sm(&g);
  int hit=0;for(uint32_t m=0;m<(1u<<x)&&!hit;m++){int n=0,p=0;for(int k=0;k<x;k++)if(m>>k&1){memcpy(a+n,B+p,e[k]-p);n+=e[k]-p;p=e[k]+1;}memcpy(a+n,B+p,N-p);n+=N-p;
   int by=0,z=0;for(int i=0;i<K;i++){uint32_t r=n-i;uint32_t rej=(uint32_t)((1ULL<<32)%r);uint32_t u;do u=w[z++];while(u>=(uint32_t)(0u-rej)&&rej);int j=i+u%r;uint8_t q=a[j];a[j]=a[i];by+=q;}
   if(by>f){hit=1;if(m==0)first++;}}
  bad+=hit;}
 printf("{\"K\":%d,\"x\":%d,\"trials\":%ld,\"hits\":%ld,\"base_hits\":%ld,\"seed\":%s}\n",K,x,T,bad,first,v[6]);}
