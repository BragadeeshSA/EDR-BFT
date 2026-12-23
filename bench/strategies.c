// Unsafe-committee frequency when the adversary exposes its own nodes by a strategy; pool fixed before each seed.
#include <stdio.h>
#include <stdlib.h>
#include <stdint.h>
static uint64_t g;static inline uint64_t sm(){uint64_t z=(g+=0x9E3779B97F4A7C15ULL);z=(z^(z>>30))*0xBF58476D1CE4E5B9ULL;z=(z^(z>>27))*0x94D049BB133111EBULL;return z^(z>>31);}
int main(int c,char**v){int N=atoi(v[1]),F=atoi(v[2]),K=atoi(v[3]),E=atoi(v[4]);long T=atol(v[5]);int st=atoi(v[6]);g=atol(v[7]);int f=(K-1)/3;
 int a[1000];char out[1000],in[1000];long bad=0,tot=0,ex=0;
 for(long t=0;t<T;t++){for(int i=0;i<N;i++)out[i]=in[i]=0; /* nodes 0..F-1 are Byzantine */ int lastX=0;
  for(int e=0;e<E;e++){
   if(st==1&&e){int n=0;for(int i=0;i<F&&n<1;i++)if(!out[i]){out[i]=1;n++;ex++;}}            /* expose one per epoch */
   if(st==2&&e)for(int i=0;i<F;i++)if(in[i]&&!out[i]&&sm()%2){out[i]=1;ex++;}               /* expose half of those that just served */
   if(st==3&&e&&lastX<f)for(int i=0,n=0;i<F&&n<3;i++)if(!out[i]&&!in[i]){out[i]=1;n++;ex++;} /* react to the last draw: expose three that were not drawn */
   int n=0;for(int i=0;i<N;i++)if(!out[i])a[n++]=i;if(n<K)break;for(int i=0;i<N;i++)in[i]=0;int X=0;
   for(int i=0;i<K;i++){uint32_t r=n-i,w;uint64_t lim=((1ULL<<32)/r)*r;do w=(uint32_t)sm();while(w>=lim);int j=i+w%r,q=a[i];a[i]=a[j];a[j]=q;in[a[i]]=1;X+=a[i]<F;}
   lastX=X;bad+=X>f;tot++;}}
 printf("{\"N\":%d,\"F\":%d,\"K\":%d,\"strategy\":%d,\"epochs\":%ld,\"unsafe\":%ld,\"exposed_per_run\":%.2f}\n",N,F,K,st,tot,bad,(double)ex/T);}
