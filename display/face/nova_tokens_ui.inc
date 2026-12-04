/* NOVA v1.2 coding screen: half NOVA, half info.
 * In coding mode the whole face is drawn through one transform (scale ~70 %,
 * centred in the left half) in a minimal pixel style: every part snapped to a
 * 4 px grid, no rounded corners, no gradients, no glints. The right half shows
 * the token meter: prompt / session / today / 7 days and today's tokens per hour.
 * The layout eases between normal and compact so the change is smooth.
 * All LVGL work runs on the launcher thread. */
#define NOVA_LAY_PIVOT_Y 104
#define NOVA_TK_X 252           /* panel: x 252..472, y 26..244 */
#define NOVA_TK_R 472
#define NOVA_TK_BASE 222        /* chart baseline */
#define NOVA_TK_BAR_H 60
static struct nova_tokens nova_tok, nova_tok_pending;
static bool nova_tok_received, nova_tok_visible;
static uint32_t nova_tok_at;
static lv_obj_t *nova_tk_title, *nova_tk_agent, *nova_tk_cap[4], *nova_tk_val[4], *nova_tk_bar[24], *nova_tk_hour[4];
static int nova_tk_bar_shown[24], nova_tk_bar_col[24];
static int nova_tk_agent_shown=-1;

static int nova_fx(int x) { return nova_lay_x+(x-240)*nova_lay_s/1000; }
static int nova_fy(int y) { return nova_lay_y+(y-NOVA_LAY_PIVOT_Y)*nova_lay_s/1000; }
/* Face part: centre x/y and size in normal-layout coordinates. */
static void nova_frect(lv_obj_t *o, int x, int y, int w, int h)
{
  int fw=w*nova_lay_s/1000, fh=h*nova_lay_s/1000;
  if(fw<1) fw=1;
  if(fh<1) fh=1;
  int l=nova_fx(x)-fw/2, t=nova_fy(y)-fh/2;
  if(nova_pixel) nova_pixel_snap(&l,&t,&fw,&fh);
  nova_rect(o,l+fw/2,t+fh/2,fw,fh);
}
static int nova_ease(int v, int target)
{
  int d=target-v;
  if(!d) return v;
  int s=d/4;
  if(!s) s=d>0?1:-1;
  return v+s;
}
/* Called once per frame before the face is drawn, with the screen mode.
 * Coding and idle: 66 % at x 140 (the buttons sit at x 2..38). Gaming: 66 % at x 124,
 * so the headphones fit on screen. */
static int nova_lay_mode=-1;
static void nova_layout_step(int mode)
{
  bool compact=mode==VA_CODING || mode==VA_GAMING || mode==VA_DESKTOP;   /* v1.2.2: idle too */
  bool gaming=mode==VA_GAMING;
  nova_compact=compact;
  if(compact) nova_lay_mode=mode;
  nova_lay_s=nova_ease(nova_lay_s,compact?660:1000);
  nova_lay_x=nova_ease(nova_lay_x,compact?(gaming?124:140):240);   /* v1.2.3: room for the left buttons */
  nova_lay_y=nova_ease(nova_lay_y,compact?128:NOVA_LAY_PIVOT_Y);
  bool pixel=compact;
  if(pixel!=nova_pixel)
    {
      nova_pixel=pixel;
      for(int i=0;i<2;i++)
        if(nova_ring[i]) lv_obj_set_style_bg_grad_dir(nova_ring[i],pixel?LV_GRAD_DIR_NONE:LV_GRAD_DIR_VER,0);
      /* Square every face part (dots, cheeks, hands, glasses lines, keys ...);
       * the original radii come back when the normal face returns. Eyes, pupils,
       * brows and mouth are re-styled every frame from nova_pixel as well. */
      static int16_t saved[192];
      uint32_t n=lv_obj_get_child_count(nova_face);
      for(uint32_t i=0;i<n && i<192u;i++)
        {
          lv_obj_t *o=lv_obj_get_child(nova_face,(int32_t)i);
          if(lv_obj_check_type(o,&lv_label_class)) continue;
          if(pixel) { saved[i]=(int16_t)lv_obj_get_style_radius(o,0); if(saved[i]) lv_obj_set_style_radius(o,0,0); }
          else if(saved[i]) lv_obj_set_style_radius(o,saved[i],0);
        }
    }
}
static int nova_tk_tw(const char *s, const lv_font_t *f) { return (int)lv_text_get_width(s,(uint32_t)strlen(s),f,0); }
static void nova_tok_create(void)
{
  nova_tk_title=nova_bar_label(nova_face,&nova_font_da14,0x9caab5,NOVA_TK_X,28);
  lv_label_set_text(nova_tk_title,"TOKENS");
  nova_tk_agent=nova_bar_label(nova_face,&nova_font_da14,0x9caab5,NOVA_TK_R,28);
  for(int i=0;i<4;i++)
    {
      nova_tk_cap[i]=nova_bar_label(nova_face,&nova_font_da14,0x9caab5,NOVA_TK_X,54+i*24);
      nova_tk_val[i]=nova_bar_label(nova_face,&nova_font_da16,0xe6edf1,NOVA_TK_R,52+i*24);
    }
  for(int i=0;i<24;i++)
    {
      nova_tk_bar[i]=nova_shape(nova_face,0x4f6470);
      lv_obj_set_style_radius(nova_tk_bar[i],0,0);
      nova_tk_bar_shown[i]=-1; nova_tk_bar_col[i]=-1;
    }
  static const char *const hrs[4]={"00","06","12","18"};
  for(int i=0;i<4;i++)
    {
      nova_tk_hour[i]=nova_bar_label(nova_face,&nova_font_da14,0x6f7f8a,NOVA_TK_X+i*54,226);
      lv_label_set_text(nova_tk_hour[i],hrs[i]);
    }
  nova_tok_visible=true;     /* forces the first hide */
}
static void nova_tok_show(bool on)
{
  if(on==nova_tok_visible) return;
  nova_tok_visible=on;
  nova_show(nova_tk_title,on); nova_show(nova_tk_agent,on);
  for(int i=0;i<4;i++) { nova_show(nova_tk_cap[i],on); nova_show(nova_tk_val[i],on); nova_show(nova_tk_hour[i],on); }
  for(int i=0;i<24;i++) { nova_show(nova_tk_bar[i],false); nova_tk_bar_shown[i]=-1; }
  nova_tk_agent_shown=-1;
}
static void nova_tok_update(uint32_t now)
{
  /* The panel appears once the face has made room for it. */
  bool on=nova_compact && nova_lay_mode==VA_CODING && nova_lay_s<=760;
  nova_tok_show(on);
  if(!on) return;
  bool da=nova_time.valid && nova_time.da;
  bool fresh=nova_tok_at && now-nova_tok_at<45000u;
  const struct nova_tokens *t=&nova_tok;
  int agent=fresh?t->agent:0;
  uint32_t ac=agent==1?0x85d9b1:agent==2?0xe1ad87:0x8dd7f1;
  if(agent!=nova_tk_agent_shown)
    {
      nova_tk_agent_shown=agent;
      const char *name=agent==1?"CODEX":agent==2?"CLAUDE":"";
      lv_label_set_text(nova_tk_agent,name);
      lv_obj_set_style_text_color(nova_tk_agent,lv_color_hex(ac),0);
      lv_obj_set_pos(nova_tk_agent,NOVA_TK_R-nova_tk_tw(name,&nova_font_da14),28);
    }
  const unsigned long vals[4]={t->prompt,t->session,t->today,t->week};
  for(int i=0;i<4;i++)
    {
      char b[24];
      nova_label_set(nova_tk_cap[i],nova_tok_caption(i,da));
      if(fresh) nova_tok_text(vals[i],da,b,sizeof b);
      else snprintf(b,sizeof b,"--");
      if(strcmp(lv_label_get_text(nova_tk_val[i]),b))
        {
          lv_label_set_text(nova_tk_val[i],b);
          lv_obj_set_pos(nova_tk_val[i],NOVA_TK_R-nova_tk_tw(b,&nova_font_da16),52+i*24);
        }
    }
  /* Today per hour: past hours grey, this hour in the agent's colour, the rest empty. */
  unsigned long peak=0;
  for(int i=0;i<24;i++) if(t->hourly[i]>peak) peak=t->hourly[i];
  for(int i=0;i<24;i++)
    {
      int h=fresh?nova_tok_bar(t->hourly[i],peak,NOVA_TK_BAR_H):0;
      bool future=!fresh || i>t->hour;
      if(h<4) h=future?0:4;            /* an idle past hour is one dark pixel row */
      h&=~3;                           /* pixel style: 4 px steps */
      int col=future?0x1b252b:(i==t->hour?(int)ac:(t->hourly[i]?0x5d7380:0x26323a));
      if(h!=nova_tk_bar_shown[i])
        {
          nova_tk_bar_shown[i]=h;
          nova_show(nova_tk_bar[i],h>0);
          if(h>0) { lv_obj_set_size(nova_tk_bar[i],6,h); lv_obj_set_pos(nova_tk_bar[i],NOVA_TK_X+i*9,NOVA_TK_BASE-h); }
        }
      if(col!=nova_tk_bar_col[i]) { nova_tk_bar_col[i]=col; nova_paint(nova_tk_bar[i],(uint32_t)col); }
    }
}
