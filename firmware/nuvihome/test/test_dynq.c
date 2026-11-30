/* Host test of nova_dynamic_voice.inc (v0.9.6 queue) with stubbed globals. */
#include <stdio.h>
#include <stdint.h>
#include <stdbool.h>
#include <string.h>
#include <pthread.h>
#include <assert.h>
struct nova_clip { const char *name; const uint8_t *data; unsigned samples; };
static pthread_mutex_t nova_stats_lock = PTHREAD_MUTEX_INITIALIZER;
static bool nv_enabled = true, nova_muted, nv_cancel; static int nv_volume = 65, g_volume = 50;
static unsigned fake_now = 100; static unsigned uptime_s(void){ return fake_now; }
static uint32_t nv_stop_until; static uint32_t vis_clock_ms(void){ return 100000u; }  /* v0.9.8 tap-to-stop */
#include "../nova_dynamic_voice.inc"
static uint32_t crc(const uint8_t *b, unsigned n){ uint32_t c=0xffffffffu; for(unsigned i=0;i<n;i++) c=nd_crc_byte(c,b[i]); return c^0xffffffffu; }
static int run(const char *a,const char *b,const char *c,const char *d){ char *v[6]={"home","voice",(char*)a,(char*)b,(char*)c,(char*)d}; int n=2+(a?1:0)+(b?1:0)+(c?1:0)+(d?1:0); return nd_command(n,v); }
static void upload(unsigned samples, uint8_t fill, int expect_ok){
  uint8_t data[400]; unsigned bytes=(samples+1)/2; memset(data,fill,bytes);
  char n[16], cs[16], off[16], hex[2*NV_DYN_CHUNK+1];
  sprintf(n,"%u",samples); sprintf(cs,"%08x",crc(data,bytes));
  int r=run("begin",n,cs,NULL); if(!expect_ok){ assert(r!=0); return; } assert(r==0);
  for(unsigned o=0;o<bytes;o+=NV_DYN_CHUNK){ unsigned k=bytes-o<NV_DYN_CHUNK?bytes-o:NV_DYN_CHUNK; for(unsigned i=0;i<k;i++) sprintf(hex+2*i,"%02x",data[o+i]); sprintf(off,"%u",o); assert(run("data",off,hex,NULL)==0); }
  assert(run("commit",NULL,NULL,NULL)==0);
}
int main(void){
  for(int i=0;i<4;i++) upload(500,(uint8_t)i,1);          /* fill all 4 slots */
  assert(nd_count(NS_READY)==4 && nd_count(NS_FREE)==0);
  upload(500,9,0);                                         /* 5th refused: busy */
  int a=nd_next_ready(); nd_slots[a].state=NS_PLAYING;     /* worker takes oldest */
  assert(nd_slots[a].data[0]==0);                          /* FIFO order */
  nd_slots[a].state=NS_FREE; nd_done++;                    /* finished */
  int b=nd_next_ready(); assert(nd_slots[b].data[0]==1);
  upload(500,7,1);                                         /* a free slot is reused while others queue */
  /* bad CRC commit is rejected and frees its slot */
  run("flush",NULL,NULL,NULL); assert(nd_count(NS_READY)==0);
  assert(run("begin","10","00000000",NULL)==0); assert(run("data","0","0102030405",NULL)==0);
  assert(run("commit",NULL,NULL,NULL)!=0 && nd_count(NS_FREE)==4);
  /* out-of-order offset rejected */
  assert(run("begin","10","00000000",NULL)==0); assert(run("data","3","01",NULL)!=0); run("abort",NULL,NULL,NULL);
  /* muted: begin refused with mute status */
  nova_muted=true; assert(nd_begin(10,0,fake_now)==-1); nova_muted=false;
  /* stale transfer expires after 15 s */
  assert(run("begin","10","00000000",NULL)==0); fake_now+=16; nd_expire(fake_now); assert(nd_count(NS_FREE)==4 && nd_rx<0);
  /* oversize chunk rejected (line limit) */
  char big[2*NV_DYN_CHUNK+3]; memset(big,'a',sizeof big-1); big[sizeof big-1]=0;
  assert(run("begin","1000","00000000",NULL)==0); assert(run("data","0",big,NULL)!=0); run("abort",NULL,NULL,NULL);
  run("queue",NULL,NULL,NULL);
  puts("dynq tests passed"); return 0;
}
