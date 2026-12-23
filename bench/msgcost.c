// CPU time per 200-byte message on loopback TCP: one write and one read system call each, C connections, TCP_NODELAY.
#include <stdio.h>
#include <stdlib.h>
#include <unistd.h>
#include <string.h>
#include <sys/epoll.h>
#include <sys/socket.h>
#include <sys/resource.h>
#include <sys/wait.h>
#include <netinet/in.h>
#include <netinet/tcp.h>
static double cpu(int w){struct rusage r;getrusage(w,&r);return r.ru_utime.tv_sec+r.ru_stime.tv_sec+1e-6*(r.ru_utime.tv_usec+r.ru_stime.tv_usec);}
static void full(int f,char*b,int n){int k=0;while(k<n){int r=read(f,b+k,n-k);if(r<=0)exit(1);k+=r;}}
int main(int c,char**v){int C=atoi(v[1]);long M=atol(v[2]);struct sockaddr_in a={.sin_family=AF_INET,.sin_addr.s_addr=htonl(INADDR_LOOPBACK)};socklen_t l=sizeof a;
 int s=socket(AF_INET,SOCK_STREAM,0);bind(s,(void*)&a,l);listen(s,4096);getsockname(s,(void*)&a,&l);int p[2];pipe(p);
 if(!fork()){int ep=epoll_create1(0);for(int i=0;i<C;i++){int f=accept(s,0,0);struct epoll_event e={.events=EPOLLIN,.data.fd=f};epoll_ctl(ep,EPOLL_CTL_ADD,f,&e);}
  char b[200];struct epoll_event e[64];double t=cpu(RUSAGE_SELF);long n=0;while(n<M){int k=epoll_wait(ep,e,64,-1);for(int i=0;i<k;i++){full(e[i].data.fd,b,200);n++;}}
  t=(cpu(RUSAGE_SELF)-t)/M;write(p[1],&t,8);exit(0);}
 int*f=malloc(4*C);for(int i=0;i<C;i++){f[i]=socket(AF_INET,SOCK_STREAM,0);connect(f[i],(void*)&a,l);int o=1;setsockopt(f[i],IPPROTO_TCP,TCP_NODELAY,&o,4);}
 char b[200]={0};double t=cpu(RUSAGE_SELF);for(long i=0;i<M;i++)if(write(f[i%C],b,200)!=200)return 1;t=(cpu(RUSAGE_SELF)-t)/M;double r;read(p[0],&r,8);wait(0);
 printf("connections %d messages %ld: write %.2f us, read %.2f us\n",C,M,t*1e6,r*1e6);}
