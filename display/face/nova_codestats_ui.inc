/* NOVA v1.1 coding screen: a status line at the top of the face and typing keys
 * under it while an agent works. All LVGL work runs on the launcher thread.
 *   left : state dot + "ARBEJDER 2:14" / "VENTER 0:35" / "FÆRDIG 4:12" / "I DAG 1t 20m" (else "KLAR")
 *   right: today's counters "5 færdige  3 godkendt  1 venter  0 fejl"
 * Hidden outside coding mode and when the Bridge has not sent stats for 30 s. */
static bool nova_cs_visible;
static int nova_cs_color_key=-1;
static unsigned nova_cs_dot_opa=999u;
static int nova_key_lit[7]={-1,-1,-1,-1,-1,-1,-1};
static uint32_t nova_key_color;
static bool nova_cs_set(lv_obj_t *l,const char *t)
{
  if(!l || !strcmp(lv_label_get_text(l),t)) return false;
  lv_label_set_text(l,t);
  return true;
}
static void nova_cs_show(bool on)
{
  nova_show(nova_cs_dot,on); nova_show(nova_cs_state,on); nova_show(nova_cs_time,on);
  for(int i=0;i<4;i++) { nova_show(nova_cs_cdot[i],on); nova_show(nova_cs_count[i],on); }
}
static void nova_cs_create(void)
{
  nova_cs_dot=nova_shape(nova_face,0x9caab5);
  nova_rect(nova_cs_dot,15,12,10,10);
  nova_cs_state=nova_bar_label(nova_face,&nova_font_da14,0x9caab5,26,4);
  nova_cs_time=nova_bar_label(nova_face,&nova_font_da14,0xe6edf1,110,4);
  for(int i=0;i<4;i++)
    {
      nova_cs_cdot[i]=nova_shape(nova_face,nova_codestat_color(i));
      nova_rect(nova_cs_cdot[i],300+i*40,12,8,8);
      nova_cs_count[i]=nova_bar_label(nova_face,&nova_font_da14,0xc9d3d9,310+i*40,4);
    }
  for(int i=0;i<7;i++)
    {
      nova_key[i]=nova_shape(nova_face,0x22303a);
      lv_obj_set_style_radius(nova_key[i],3,0);
      nova_rect(nova_key[i],240+(i-3)*24,188,18,9);
      nova_show(nova_key[i],false);
    }
  nova_cs_show(false);
}
/* Exact text width in the strip font (no layout pass needed). */
static int nova_cs_tw(const char *s) { return (int)lv_text_get_width(s,(uint32_t)strlen(s),&nova_font_da14,0); }
static void nova_cs_update(uint32_t now,bool coding)
{
  bool fresh=coding && nova_cs_at && now-nova_cs_at<30000u;
  if(fresh!=nova_cs_visible) { nova_cs_visible=fresh; nova_cs_show(fresh); nova_cs_color_key=-1; }
  if(!fresh) return;
  const struct nova_codestats *c=&nova_cs;
  bool da=nova_time.valid && nova_time.da;
  int st=c->state;
  const char *state=st==NCS_WAITING?(da?"VENTER":"NEEDS YOU"):nova_codestate_text(st,da);
  if(st==NCS_READY && c->work_min>0) state=da?"I DAG":"TODAY";   /* what got done today */
  char tm[32], cnt[4][24];
  if(st==NCS_READY)
    {
      int m=c->work_min;
      if(m<=0) tm[0]=0;
      else if(m<60) snprintf(tm,sizeof tm,"%d min",m);
      else snprintf(tm,sizeof tm,"%d%s %02dm",m/60,da?"t":"h",m%60);
    }
  else if(st==NCS_ERROR) tm[0]=0;
  else nova_duration_text(nova_codestats_secs(c,now-nova_cs_at),da,tm,sizeof tm);
  const int values[4]={c->done,c->approved,c->waiting,c->errors};
  /* Captions are dropped (numbers only) when the line would collide. The decision
   * depends only on the strings, so it never flickers between frames. */
  int need=26+nova_cs_tw(state)+8+nova_cs_tw(tm)+12;
  for(int i=0;i<4;i++)
    {
      snprintf(cnt[i],sizeof cnt[i],"%d %s",values[i],nova_codestat_caption(i,da));
      need+=nova_cs_tw(cnt[i])+16;
    }
  if(need>472) for(int i=0;i<4;i++) snprintf(cnt[i],sizeof cnt[i],"%d",values[i]);
  bool moved=nova_cs_set(nova_cs_state,state);
  moved|=nova_cs_set(nova_cs_time,tm);
  for(int i=0;i<4;i++) moved|=nova_cs_set(nova_cs_count[i],cnt[i]);
  int color_key=st*4+(values[2]>0?2:0)+(values[3]>0?1:0);
  if(color_key!=nova_cs_color_key)
    {
      nova_cs_color_key=color_key;
      uint32_t col=nova_codestate_color(st);
      nova_paint(nova_cs_dot,col);
      lv_obj_set_style_text_color(nova_cs_state,lv_color_hex(col),0);
      for(int i=0;i<4;i++)
        {
          bool hot=(i==2 || i==3) && values[i]>0;      /* waiting and errors light up */
          lv_obj_set_style_text_color(nova_cs_count[i],lv_color_hex(hot?nova_codestat_color(i):0xc9d3d9),0);
        }
    }
  if(moved)
    {
      lv_obj_set_pos(nova_cs_time,26+nova_cs_tw(state)+8,4);
      int right=472;
      for(int i=3;i>=0;i--)
        {
          right-=nova_cs_tw(cnt[i]);
          lv_obj_set_pos(nova_cs_count[i],right,4);
          nova_rect(nova_cs_cdot[i],right-8,12,8,8);
          right-=16;
        }
    }
  /* Dot: breathes while working, blinks while waiting for you. */
  unsigned opa=255u;
  if(st==NCS_WORKING) { unsigned p=now%1400u; opa=90u+(p<700u?p:1400u-p)*165u/700u; }
  else if(st==NCS_WAITING) opa=(now/450u)%2u?255u:70u;
  if(opa/12u!=nova_cs_dot_opa/12u) { lv_obj_set_style_bg_opa(nova_cs_dot,(lv_opa_t)opa,0); nova_cs_dot_opa=opa; }
}
/* Working face: keys light up under NOVA while the agent types. */
static void nova_typing(uint32_t now,bool on,int agent)
{
  uint32_t lit=agent==NA_CODEX?0x85d9b1:agent==NA_CLAUDE?0xe1ad87:0x8dd7f1;
  if(lit!=nova_key_color) { nova_key_color=lit; for(int i=0;i<7;i++) nova_key_lit[i]=-1; }
  unsigned step=now/110u;
  /* v1.2: keys sit well below the mouth. Normal face: y 193 (mouth ends ~187);
   * compact pixel face: y 212 under the small mouth (~182), 16x8 keys on the grid. */
  int span=1000-nova_lay_s; if(span<0) span=0; if(span>300) span=300;
  int ky=193+span*19/300, pitch=nova_pixel?20:24, kw=nova_pixel?16:18, kh=nova_pixel?8:9;
  for(int i=0;i<7;i++)
    {
      if(on) nova_rect(nova_key[i],nova_lay_x+(i-3)*pitch,ky,kw,kh);
      nova_show(nova_key[i],on);
      int l=on && nova_typing_key_lit((unsigned)i,step);
      if(on && l!=nova_key_lit[i]) { nova_paint(nova_key[i],l?lit:0x22303a); nova_key_lit[i]=l; }
    }
}
