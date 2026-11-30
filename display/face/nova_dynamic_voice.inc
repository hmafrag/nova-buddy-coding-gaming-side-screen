/* NOVA v0.9.6: bounded, checksummed RAM-only dynamic voice queue.
 * Included under native voice state. Every function modifying nd_* is called
 * with nova_stats_lock held.
 *
 * Protocol V1 (unchanged, used by older Bridges): begin/data/commit/abort.
 * Protocol V2 additions:
 *   home voice queue  -> NOVA DYN QUEUE V2 free=F ready=R playing=P done=D chunk=C
 *   home voice flush  -> drops every queued clip and stops dynamic playback.
 * Up to NV_DYN_SLOTS clips may be queued; the playback worker chains them
 * without closing the audio device, so sentences follow each other gaplessly.
 * "done" counts dynamic clips that finished playing (real completion). */
#define NV_DYN_MAX_SAMPLES 128000u
#define NV_DYN_CHUNK 224u
#define NV_DYN_SLOTS 4u
#define NV_DYN_BYTES ((NV_DYN_MAX_SAMPLES+1u)/2u)
enum { NS_FREE, NS_RX, NS_READY, NS_PLAYING };
struct nd_slot
{
  unsigned state, used, at, seq;
  uint32_t crc, expected;
  struct nova_clip clip;
  uint8_t data[NV_DYN_BYTES];
};
static struct nd_slot nd_slots[NV_DYN_SLOTS];
static int nd_rx = -1;              /* slot currently being received */
static unsigned nd_seq, nd_done;     /* commit order and completed clips */
static uint32_t nd_crc_byte(uint32_t c, unsigned b)
{
  c ^= b;
  for(unsigned i=0;i<8;i++) c=(c>>1)^((c&1u)?0xedb88320u:0u);
  return c;
}
static int nd_hex(char c)
{
  if(c>='0' && c<='9') return c-'0';
  if(c>='a' && c<='f') return c-'a'+10;
  if(c>='A' && c<='F') return c-'A'+10;
  return -1;
}
static bool nd_number(const char *s, unsigned base, uint32_t max, uint32_t *out)
{
  uint32_t v=0;
  if(!*s) return false;
  for(;*s;s++)
    {
      int d=nd_hex(*s);
      if(d<0 || (unsigned)d>=base || (unsigned)d>max || v>(max-(unsigned)d)/base) return false;
      v=v*base+(unsigned)d;
    }
  *out=v; return true;
}
static int nd_slot_of(const struct nova_clip *c)
{
  for(unsigned i=0;i<NV_DYN_SLOTS;i++) if(c==&nd_slots[i].clip) return (int)i;
  return -1;
}
static unsigned nd_count(unsigned state)
{
  unsigned n=0;
  for(unsigned i=0;i<NV_DYN_SLOTS;i++) n+=nd_slots[i].state==state;
  return n;
}
/* Oldest committed clip, or -1. */
static int nd_next_ready(void)
{
  int best=-1;
  for(unsigned i=0;i<NV_DYN_SLOTS;i++)
    if(nd_slots[i].state==NS_READY && (best<0 || (int)(nd_slots[i].seq-nd_slots[best].seq)<0)) best=(int)i;
  return best;
}
static void nd_expire(unsigned now)
{
  for(unsigned i=0;i<NV_DYN_SLOTS;i++)
    {
      struct nd_slot *s=&nd_slots[i];
      /* An abandoned transfer, or a clip nobody could play for a minute. */
      if((s->state==NS_RX && now-s->at>=15u) || (s->state==NS_READY && now-s->at>=60u))
        { s->state=NS_FREE; if(nd_rx==(int)i) nd_rx=-1; }
    }
}
static bool nd_available(void)
{
  return nv_enabled && !nova_muted && nv_volume>0 && g_volume>0;
}
/* Returns 1 ok, 0 busy/invalid, -1 muted. */
static int nd_begin(unsigned n, uint32_t crc, unsigned now)
{
  nd_expire(now);
  if(!nd_available()) return -1;
  if(n<1u || n>NV_DYN_MAX_SAMPLES) return 0;
  if(nd_rx>=0) nd_slots[nd_rx].state=NS_FREE;   /* a new begin replaces an unfinished one */
  nd_rx=-1;
  for(unsigned i=0;i<NV_DYN_SLOTS;i++)
    if(nd_slots[i].state==NS_FREE)
      {
        struct nd_slot *s=&nd_slots[i];
        s->clip.name="dynamic"; s->clip.data=s->data;
        s->clip.samples=n; s->used=0; s->crc=0xffffffffu; s->expected=crc;
        s->at=now; s->state=NS_RX; nd_rx=(int)i; return 1;
      }
  return 0;
}
static int nd_chunk(unsigned offset,const char *hex,unsigned now)
{
  size_t len=strlen(hex);
  uint8_t buf[NV_DYN_CHUNK];
  nd_expire(now);
  if(!nd_available()) return -1;
  if(nd_rx<0) return 0;
  struct nd_slot *s=&nd_slots[nd_rx];
  if(s->state!=NS_RX || offset!=s->used || !len || (len&1u) || len>2u*NV_DYN_CHUNK) return 0;
  unsigned n=(unsigned)len/2u, total=(s->clip.samples+1u)/2u;
  if(n>total-s->used) return 0;
  for(unsigned i=0;i<n;i++)
    {
      int a=nd_hex(hex[2*i]), b=nd_hex(hex[2*i+1]);
      if(a<0 || b<0) return 0;
      buf[i]=(uint8_t)((a<<4)|b);
    }
  memcpy(s->data+s->used,buf,n);
  for(unsigned i=0;i<n;i++) s->crc=nd_crc_byte(s->crc,buf[i]);
  s->used+=n; s->at=now; return 1;
}
static int nd_finish(unsigned now)
{
  nd_expire(now);
  if(!nd_available()) return -1;
  if(nd_rx<0) return 0;
  struct nd_slot *s=&nd_slots[nd_rx];
  nd_rx=-1;
  if(s->state!=NS_RX || s->used!=(s->clip.samples+1u)/2u || (s->crc^0xffffffffu)!=s->expected)
    { s->state=NS_FREE; return 0; }
  s->state=NS_READY; s->at=now; s->seq=nd_seq++; return 1;
}
/* V1 abort: discard only the transfer in progress. */
static void nd_abort(void)
{
  if(nd_rx>=0 && nd_slots[nd_rx].state==NS_RX) nd_slots[nd_rx].state=NS_FREE;
  nd_rx=-1;
}
/* Drop everything not yet playing; the caller cancels the worker if needed. */
static void nd_flush(void)
{
  nd_abort();
  for(unsigned i=0;i<NV_DYN_SLOTS;i++) if(nd_slots[i].state==NS_READY) nd_slots[i].state=NS_FREE;
}
static int nd_command(int argc,char *argv[])
{
  int ok=0; uint32_t n=0,crc=0; unsigned used=0;
  if(argc==3 && strcmp(argv[2],"dynamic")==0)
    { printf("NOVA DYN READY V1\n"); return 0; }
  pthread_mutex_lock(&nova_stats_lock);
  unsigned now=uptime_s();
  nd_expire(now);
  if(argc==3 && strcmp(argv[2],"queue")==0)
    {
      unsigned f=nd_count(NS_FREE), r=nd_count(NS_READY), p=nd_count(NS_PLAYING), d=nd_done;
      bool avail=nd_available();
      pthread_mutex_unlock(&nova_stats_lock);
      printf("NOVA DYN QUEUE V2 free=%u ready=%u playing=%u done=%u chunk=%u audio=%s\n",
             f,r,p,d,NV_DYN_CHUNK,avail?"on":(nova_muted?"muted":"off"));
      return 0;
    }
  if(argc==3 && strcmp(argv[2],"flush")==0)
    {
      nd_flush(); if(nd_count(NS_PLAYING)) nv_cancel=true;
      pthread_mutex_unlock(&nova_stats_lock);
      printf("NOVA DYN FLUSHED\n"); return 0;
    }
  if(argc==5 && strcmp(argv[2],"begin")==0 && (int32_t)(vis_clock_ms()-nv_stop_until)<0)
    ok=0;   /* v0.9.8: just stopped by a tap; refuse the rest of that message */
  else if(argc==5 && strcmp(argv[2],"begin")==0 && nd_number(argv[3],10,NV_DYN_MAX_SAMPLES,&n) && strlen(argv[4])==8 && nd_number(argv[4],16,0xffffffffu,&crc))
    ok=nd_begin(n,crc,now);
  else if(argc==5 && strcmp(argv[2],"data")==0 && nd_number(argv[3],10,NV_DYN_BYTES,&n))
    { ok=nd_chunk(n,argv[4],now); if(nd_rx>=0) used=nd_slots[nd_rx].used; }
  else if(argc==3 && strcmp(argv[2],"commit")==0) ok=nd_finish(now);
  else if(argc==3 && strcmp(argv[2],"abort")==0) { nd_abort(); ok=1; }
  pthread_mutex_unlock(&nova_stats_lock);
  if(ok<0) { printf("NOVA ERROR: dynamic voice muted or volume 0\n"); return 1; }
  if(!ok) { printf("NOVA ERROR: dynamic voice invalid, busy or timed out\n"); return 1; }
  if(strcmp(argv[2],"begin")==0) printf("NOVA DYN BEGIN\n");
  else if(strcmp(argv[2],"data")==0) printf("NOVA DYN DATA %u\n",used);
  else if(strcmp(argv[2],"commit")==0) printf("NOVA DYN QUEUED\n");
  else printf("NOVA DYN ABORT\n");
  return 0;
}
