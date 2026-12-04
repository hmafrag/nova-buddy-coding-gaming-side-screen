/* NOVA v1.2 gaming screen, same idea as coding: half NOVA, half info.
 *   top    : "SPILLER 1t 23m  siden 20:14"  ...  clock "21:37" (timer amber after 2 h)
 *   left   : small pixel-style NOVA (gaming face)
 *   right  : game name, big FPS + 1% low, FPS graph (last ~2 min), session average,
 *            GPU peak temperature, time played today
 *   bottom : one line of hardware: CPU % / C, GPU % / C, RAM, VRAM
 * All LVGL work runs on the launcher thread. */
#define NOVA_GM_X 252
#define NOVA_GM_R 472
#define NOVA_GM_BASE 146          /* FPS graph baseline */
#define NOVA_GM_BAR_H 48
static struct nova_gameinfo nova_gm, nova_gm_pending;
static bool nova_gm_received, nova_gm_visible=true, nova_gm_top_visible=true;
static uint32_t nova_gm_at, nova_gm_sample_at;
static struct nova_fps_hist nova_gm_hist;
static lv_obj_t *nova_gm_dot, *nova_gm_state, *nova_gm_time, *nova_gm_since, *nova_gm_clock;
static lv_obj_t *nova_gm_name, *nova_gm_fpscap, *nova_gm_bar[NOVA_FPS_HIST], *nova_gm_cap[3], *nova_gm_val[3];
static int nova_gm_bar_h[NOVA_FPS_HIST], nova_gm_bar_c[NOVA_FPS_HIST];
static int nova_gm_long_shown=-1;

static int nova_gm_tw(const char *s, const lv_font_t *f) { return (int)lv_text_get_width(s,(uint32_t)strlen(s),f,0); }
/* Big FPS number (the hardware updater writes its text and drop colour). */
static lv_obj_t *nova_gm_fps_create(void)
{
  lv_obj_t *l=nova_bar_label(nova_face,&lv_font_montserrat_24,0xe6edf1,NOVA_GM_X,50);
  lv_obj_set_style_transform_scale(l,384,0);       /* 36 px digits */
  lv_obj_set_style_transform_pivot_x(l,0,0); lv_obj_set_style_transform_pivot_y(l,0,0);
  lv_label_set_text(l,"N/A");
  return l;
}
static lv_obj_t *nova_gm_low_create(void)
{
  lv_obj_t *l=nova_bar_label(nova_face,&nova_font_da14,0xd3c0ae,NOVA_GM_X+100,66);
  lv_obj_set_width(l,NOVA_GM_R-NOVA_GM_X-100);
  lv_obj_set_style_text_align(l,LV_TEXT_ALIGN_RIGHT,0);
  return l;
}
static void nova_gm_create(void)
{
  nova_gm_dot=nova_shape(nova_face,0xffb078);
  lv_obj_set_style_radius(nova_gm_dot,0,0);
  nova_rect(nova_gm_dot,16,12,8,8);
  nova_gm_state=nova_bar_label(nova_face,&nova_font_da14,0xffb078,26,4);
  nova_gm_time=nova_bar_label(nova_face,&nova_font_da14,0xe6edf1,110,4);
  nova_gm_since=nova_bar_label(nova_face,&nova_font_da14,0x8a96a0,180,4);
  nova_gm_clock=nova_bar_label(nova_face,&nova_font_da14,0xe6edf1,NOVA_GM_R-40,4);
  nova_gm_name=nova_bar_label(nova_face,&nova_font_da16,0xffb078,NOVA_GM_X,26);
  lv_obj_set_width(nova_gm_name,NOVA_GM_R-NOVA_GM_X);
  lv_label_set_long_mode(nova_gm_name,LV_LABEL_LONG_DOT);
  nova_gm_fpscap=nova_bar_label(nova_face,&nova_font_da14,0x8a96a0,NOVA_GM_X+60,66);
  lv_label_set_text(nova_gm_fpscap,"FPS");
  for(int i=0;i<NOVA_FPS_HIST;i++)
    {
      nova_gm_bar[i]=nova_shape(nova_face,0x7a5a44);
      lv_obj_set_style_radius(nova_gm_bar[i],0,0);
      nova_gm_bar_h[i]=-1; nova_gm_bar_c[i]=-1;
    }
  for(int i=0;i<3;i++)
    {
      nova_gm_cap[i]=nova_bar_label(nova_face,&nova_font_da14,0x8a96a0,NOVA_GM_X,160+i*26);
      nova_gm_val[i]=nova_bar_label(nova_face,&nova_font_da16,0xe6edf1,NOVA_GM_R,158+i*26);
    }
}
static void nova_gm_show_top(bool on)
{
  if(on==nova_gm_top_visible) return;
  nova_gm_top_visible=on;
  nova_show(nova_gm_dot,on); nova_show(nova_gm_state,on); nova_show(nova_gm_time,on);
  nova_show(nova_gm_since,on); nova_show(nova_gm_clock,on);
}
static void nova_gm_show(bool on)
{
  if(on==nova_gm_visible) return;
  nova_gm_visible=on;
  nova_show(nova_gm_name,on); nova_show(nova_gm_fpscap,on);
  if(nova_hw_labels[5]) nova_show(nova_hw_labels[5],on);
  if(nova_game_extra_labels[1]) nova_show(nova_game_extra_labels[1],on);
  for(int i=0;i<3;i++) { nova_show(nova_gm_cap[i],on); nova_show(nova_gm_val[i],on); }
  for(int i=0;i<NOVA_FPS_HIST;i++) { nova_show(nova_gm_bar[i],false); nova_gm_bar_h[i]=-1; }
}
static void nova_gm_value(int i, const char *cap, const char *val)
{
  nova_label_set(nova_gm_cap[i],cap);
  if(strcmp(lv_label_get_text(nova_gm_val[i]),val))
    {
      lv_label_set_text(nova_gm_val[i],val);
      lv_obj_set_pos(nova_gm_val[i],NOVA_GM_R-nova_gm_tw(val,&nova_font_da16),158+i*26);
    }
}
static void nova_gm_update(uint32_t now, bool gaming)
{
  nova_gm_show_top(gaming);
  bool on=gaming && nova_compact && nova_lay_mode==VA_GAMING && nova_lay_s<=760;
  nova_gm_show(on);
  if(!gaming) { nova_gm_hist.count=0; return; }
  /* FPS history: one sample every 3 s (~2 minutes on screen). */
  if(!nova_gm_sample_at || now-nova_gm_sample_at>=3000u)
    {
      nova_gm_sample_at=now;
      int f=nova_hw_shown[5];
      nova_fps_push(&nova_gm_hist,f>0?f:0);
    }
  bool da=nova_time.valid && nova_time.da;
  bool fresh=nova_gm_at && now-nova_gm_at<30000u;
  int secs=fresh?nova_gm.secs+(int)((now-nova_gm_at)/1000u):-1;
  /* Top line. */
  char t[24], since[32];
  nova_label_set(nova_gm_state,da?"SPILLER":"PLAYING");
  if(secs>=0) nova_play_text(secs,da,t,sizeof t); else t[0]=0;
  nova_label_set(nova_gm_time,t);
  int tx=26+nova_gm_tw(lv_label_get_text(nova_gm_state),&nova_font_da14)+8;
  if(lv_obj_get_x(nova_gm_time)!=tx) lv_obj_set_pos(nova_gm_time,tx,4);
  int lng=secs>=0 && nova_play_long(secs);
  if(lng!=nova_gm_long_shown)
    {
      nova_gm_long_shown=lng;
      lv_obj_set_style_text_color(nova_gm_time,lv_color_hex(lng?0xffb078:0xe6edf1),0);
    }
  since[0]=0;
  if(nova_time.valid)
    {
      int64_t local=nova_local_now(&nova_time,vis_clock_ms());
      struct nova_civil c=nova_civil_from(local);
      char clk[8];
      nova_clock_text(&c,clk,sizeof clk);
      if(strcmp(lv_label_get_text(nova_gm_clock),clk))
        { lv_label_set_text(nova_gm_clock,clk); lv_obj_set_pos(nova_gm_clock,NOVA_GM_R-nova_gm_tw(clk,&nova_font_da14),4); }
      if(secs>=0)
        {
          struct nova_civil s=nova_civil_from(local-secs);
          char st[8];
          nova_clock_text(&s,st,sizeof st);
          snprintf(since,sizeof since,"%s %s",da?"siden":"since",st);
        }
    }
  else nova_label_set(nova_gm_clock,"");
  nova_label_set(nova_gm_since,since);
  int sx=tx+nova_gm_tw(t,&nova_font_da14)+12;
  if(lv_obj_get_x(nova_gm_since)!=sx) lv_obj_set_pos(nova_gm_since,sx,4);
  if(!on) return;
  /* Right half. */
  nova_label_set(nova_gm_name,fresh && nova_gm.name[0]?nova_gm.name:(da?"SPIL":"GAME"));
  if(nova_hw_labels[5])
    {
      int w=nova_gm_tw(lv_label_get_text(nova_hw_labels[5]),&lv_font_montserrat_24)*384/256;
      int x=NOVA_GM_X+w+6;
      if(lv_obj_get_x(nova_gm_fpscap)!=x) lv_obj_set_pos(nova_gm_fpscap,x,66);
    }
  int peak=nova_fps_peak(&nova_gm_hist);
  int first=NOVA_FPS_HIST-nova_gm_hist.count;
  for(int i=0;i<NOVA_FPS_HIST;i++)
    {
      int k=i-first, v=k>=0?nova_gm_hist.v[k]:-1;
      int h=v>0?v*NOVA_GM_BAR_H/peak:(v==0?4:0);
      if(h>0 && h<4) h=4;
      h&=~3;                                  /* pixel style: 4 px steps */
      int col=v<0?0:(k==nova_gm_hist.count-1?0xffb078:(v>0 && v<30?0xd0574c:(v==0?0x2c2420:0x7a5a44)));
      if(h!=nova_gm_bar_h[i])
        {
          nova_gm_bar_h[i]=h;
          nova_show(nova_gm_bar[i],h>0);
          if(h>0) { lv_obj_set_size(nova_gm_bar[i],4,h); lv_obj_set_pos(nova_gm_bar[i],NOVA_GM_X+i*5,NOVA_GM_BASE-h); }
        }
      if(col!=nova_gm_bar_c[i] && col) { nova_gm_bar_c[i]=col; nova_paint(nova_gm_bar[i],(uint32_t)col); }
    }
  char v[24];
  if(fresh && nova_gm.avg_fps>=0) snprintf(v,sizeof v,"%d",nova_gm.avg_fps); else snprintf(v,sizeof v,"--");
  nova_gm_value(0,da?"Snit FPS":"Avg FPS",v);
  if(fresh && nova_gm.max_gpu>=0) snprintf(v,sizeof v,"%d\xc2\xb0",nova_gm.max_gpu); else snprintf(v,sizeof v,"--");
  nova_gm_value(1,da?"GPU maks":"GPU peak",v);
  if(fresh) nova_minutes_text(nova_gm.today_min,da,v,sizeof v); else snprintf(v,sizeof v,"--");
  nova_gm_value(2,da?"Spillet i dag":"Played today",v);
}
