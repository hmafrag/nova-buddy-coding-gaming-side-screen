/* Include after NOVA states and stats lock. Firmware v0.9.6 (base v0.4.3.1). */
#include "nova_voice_clips.h"
#include "nova_voice_codec.h"
/* Shared mailbox: NSH publishes, UI arbitrates audio ownership, worker writes PCM. */
static int nv_request=-1;
static uint32_t nv_request_at;
static bool nv_active, nv_done, nv_enabled=true, nv_cancel;
static int nv_volume=65, nv_play_volume;
static bool nv_ui_active, nv_ui_annoyed;
static struct nova_taps nv_taps;
static uint32_t nv_annoyed_at;
static bool nv_annoyed, nv_touch_pending, nv_short_press;
/* v0.9.8 tap to stop: new dynamic clips are refused for a moment after a stop,
 * so chunks the Bridge was already sending cannot restart the message. */
static uint32_t nv_stop_until;
#include "nova_dynamic_voice.inc"
static int nv_lookup(const char *name)
{
  for(unsigned i=0;i<NOVA_CLIP_COUNT;i++)
    if(strcmp(name,nova_clips[i].name)==0) return (int)i;
  return -1;
}
static bool nv_cancelled(void)
{
  bool c;
  pthread_mutex_lock(&nova_stats_lock);
  c=nv_cancel || !nv_enabled;
  pthread_mutex_unlock(&nova_stats_lock);
  return c;
}
/* Low-resolution mouth envelope (40 ms frames, max 8 s), published for the UI. */
static void nv_publish_envelope(const struct nova_clip *clip)
{
  uint8_t levels[200];unsigned count=0;
  struct nova_decoder env={0,0};
  for(unsigned pos=0;pos<clip->samples && count<200u;){
    unsigned n=clip->samples-pos;if(n>640u)n=640u;uint32_t sum=0;
    for(unsigned j=0;j<n;j++){unsigned k=pos+j;int v=nova_decode(&env,(clip->data[k/2]>>((k&1)*4))&15);sum+=(unsigned)(v<0?-v:v);}
    levels[count++]=(uint8_t)nova_visual_envelope_value(sum,n);pos+=n;
  }
  pthread_mutex_lock(&nova_stats_lock);memcpy(vis_envelope,levels,count);vis_envelope_n=count;vis_audio_start=vis_clock_ms();pthread_mutex_unlock(&nova_stats_lock);
}
static void *nv_play_thread(void *arg)
{
  const struct nova_clip *clip=arg;
  int16_t samples[512];
  int fd=open("/dev/audio0",O_WRONLY);
  bool ok=fd>=0;
  if(ok)
    {
      /* Drain any previous short UI chirp before writing voice. */
      ioctl(fd,PCMIOC_DRAIN,0);
      ok=ioctl(fd,PCMIOC_SETRATE,16000)>=0 && ioctl(fd,PCMIOC_SETVOL,(unsigned long)nv_play_volume)>=0;
    }
  while(clip)
    {
      struct nova_decoder d={0,0};
      bool complete=false;
      if(ok)
        {
          nv_publish_envelope(clip);
          unsigned pos=0;
          for(;pos<clip->samples && !nv_cancelled();)
            {
              unsigned n=clip->samples-pos;
              if(n>512) n=512;
              for(unsigned j=0;j<n;j++)
                {
                  unsigned k=pos+j;
                  unsigned c=(clip->data[k/2]>>((k&1)*4))&15;
                  samples[j]=nova_decode(&d,c);
                }
              ssize_t w=write(fd,samples,n*sizeof(samples[0]));
              if(w!=(ssize_t)(n*sizeof(samples[0]))) { ok=false; break; }
              pos+=n;
            }
          complete=pos>=clip->samples;
        }
      /* Release this clip's slot and chain the next committed sentence without
       * closing or draining the device, so there is no audible gap. */
      const struct nova_clip *next=NULL;
      pthread_mutex_lock(&nova_stats_lock);
      int slot=nd_slot_of(clip);
      if(slot>=0) { nd_slots[slot].state=NS_FREE; if(complete) nd_done++; }
      if(slot>=0 && ok && !nv_cancel && nv_enabled && !nova_muted && g_volume>0 && nv_volume>0)
        {
          int r=nd_next_ready();
          if(r>=0) { nd_slots[r].state=NS_PLAYING; next=&nd_slots[r].clip; }
        }
      pthread_mutex_unlock(&nova_stats_lock);
      clip=next;
    }
  if(fd>=0)
    {
      if(ok) ioctl(fd,PCMIOC_DRAIN,0);
      close(fd);
    }
  pthread_mutex_lock(&nova_stats_lock);
  vis_envelope_n=0;
  nv_done=true;
  pthread_mutex_unlock(&nova_stats_lock);
  return NULL;
}
/* Called by the LVGL launcher, never by a shell thread. */
static void nv_tick(uint32_t now)
{
  int id=-1;
  const struct nova_clip *play_clip=NULL;
  pthread_mutex_lock(&nova_stats_lock);
  if(nv_done)
    {
      nv_done=false; nv_active=false; nv_ui_active=false; nv_ui_annoyed=false;
      g_playing=false; snd_setvol(g_volume);
    }
  if(nova_muted || !nv_enabled || g_volume==0 || nv_volume==0)
    { nv_request=-1; nv_touch_pending=false; nv_cancel=true; nd_flush(); }
  nd_expire(uptime_s());
  if(nv_request>=0 && uptime_s()-nv_request_at>=10u) nv_request=-1;
  if(nv_annoyed && now-nv_annoyed_at>=8000u)
    { nv_annoyed=false; nv_touch_pending=false; }
  if(!g_playing && !nv_active && nv_enabled && !nova_muted && g_volume>0 && nv_volume>0)
    {
      if(nv_touch_pending)
        { id=nv_lookup("en_annoyed"); nv_touch_pending=false; }
      else if(nv_request>=0)
        { id=nv_request; nv_request=-1; }
      if(id>=0) play_clip=&nova_clips[id];
      else { int r=nd_next_ready(); if(r>=0) { nd_slots[r].state=NS_PLAYING; play_clip=&nd_slots[r].clip; } }
      if(play_clip)
        {
          nv_active=true; nv_cancel=false; nv_ui_active=true;
          nv_ui_annoyed=strcmp(play_clip->name,"en_annoyed")==0;
          nv_play_volume=g_volume<nv_volume?g_volume:nv_volume;
          g_playing=true;
        }
    }
  pthread_mutex_unlock(&nova_stats_lock);
  if(play_clip)
    {
      pthread_t th;
      pthread_attr_t attr;
      int e=pthread_attr_init(&attr);
      if(e==0)
        {
          e=pthread_attr_setstacksize(&attr,4096);
          if(e==0) e=pthread_create(&th,&attr,nv_play_thread,(void *)play_clip);
          pthread_attr_destroy(&attr);
        }
      if(e==0) pthread_detach(th);
      else
        {
          pthread_mutex_lock(&nova_stats_lock);
          nv_active=false; nv_ui_active=false; nv_ui_annoyed=false; g_playing=false;
          int slot=nd_slot_of(play_clip);
          if(slot>=0) nd_slots[slot].state=NS_READY;   /* retry on the next tick */
          pthread_mutex_unlock(&nova_stats_lock);
        }
    }
}
/* v0.9.8: a tap while NOVA speaks stops the whole message (UI thread only).
 * Returns true when speech was stopped, so the tap is not counted as poking. */
static bool nv_stop_speech(void)
{
  bool speaking;
  pthread_mutex_lock(&nova_stats_lock);
  speaking=nv_ui_active || nd_rx>=0 || nd_count(NS_READY)>0;
  if(speaking)
    {
      nd_flush(); nv_request=-1; nv_touch_pending=false;
      if(nv_active) nv_cancel=true;
      nv_stop_until=vis_clock_ms()+2500u;
    }
  pthread_mutex_unlock(&nova_stats_lock);
  return speaking;
}
static void nv_on_tap(uint32_t now)
{
  if(nv_annoyed) return;
  if(nova_tap(&nv_taps,now)==5)
    {
      nv_taps.count=0; nv_annoyed=true; nv_annoyed_at=now;
      nv_touch_pending=true;
    }
}
static int nv_command(int argc,char *argv[])
{
  if(!g_home_running) goto error;
  if(argc>=3 && (!strcmp(argv[2],"dynamic") || !strcmp(argv[2],"begin") || !strcmp(argv[2],"data") || !strcmp(argv[2],"commit") || !strcmp(argv[2],"abort") || !strcmp(argv[2],"queue") || !strcmp(argv[2],"flush")))
    return nd_command(argc,argv);
  if(argc==3 && strcmp(argv[2],"status")==0)
    { printf("NOVA VOICE: READY V1\n"); return 0; }
  if(argc==5 && strcmp(argv[2],"config")==0)
    {
      unsigned int vol;
      if((strcmp(argv[3],"on") && strcmp(argv[3],"off")) || !nova_pct(argv[4],&vol)) goto error;
      pthread_mutex_lock(&nova_stats_lock);
      nv_enabled=strcmp(argv[3],"on")==0; nv_volume=(int)vol;
      if(!nv_enabled || !vol) { nv_cancel=true; nv_request=-1; nd_flush(); }
      pthread_mutex_unlock(&nova_stats_lock);
      printf("NOVA VOICE CONFIG: %s %u\n",argv[3],vol); return 0;
    }
  if(argc==4 && strcmp(argv[2],"play")==0)
    {
      int id=nv_lookup(argv[3]);
      int ok=0;
      if(id<0) goto error;
      pthread_mutex_lock(&nova_stats_lock);
      /* v0.9.6: never acknowledge a clip that the UI would silently drop. */
      if(nova_muted || g_volume==0) ok=-1;
      else if(nv_enabled && nv_volume>0 && !g_playing && !nv_active && nv_request<0)
        { nv_request=id; nv_request_at=uptime_s(); ok=1; }
      pthread_mutex_unlock(&nova_stats_lock);
      if(ok<0) { printf("NOVA ERROR: voice muted or volume 0\n"); return 1; }
      if(!ok) goto error;
      printf("NOVA VOICE QUEUED: %s\n",argv[3]); return 0;
    }
error:
  printf("NOVA ERROR: voice unavailable, busy or invalid command\n"); return 1;
}
