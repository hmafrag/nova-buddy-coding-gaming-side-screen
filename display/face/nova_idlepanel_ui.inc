/* NOVA v1.2.2 idle screen, same idea as coding and gaming: half NOVA, half info.
 * The old idle bar (clock, date, weather) becomes the right half: x 248..476,
 * y 24..244. Under the clock and weather: what you did today (coded, jobs done,
 * tokens, played). The usage line (Codex / Claude 5H, 7D) stays at the bottom.
 * All LVGL work runs on the launcher thread. */
#define NOVA_IP_W 228
#define NOVA_IP_R 226
static struct nova_daysum nova_ds, nova_ds_pending;
static bool nova_ds_received;
static uint32_t nova_ds_at;
static lv_obj_t *nova_wx_box, *nova_ip_head, *nova_ip_cap[4], *nova_ip_val[4];

/* The idle bar turns into the right half; the weather group (drawn in the old
 * bar's coordinates) moves as one box next to the clock. */
static void nova_ip_box_create(void)
{
  lv_obj_set_size(nova_idle_bar,NOVA_IP_W,220); lv_obj_set_pos(nova_idle_bar,248,24);
  nova_wx_box=lv_obj_create(nova_idle_bar);
  lv_obj_remove_style_all(nova_wx_box);
  lv_obj_set_size(nova_wx_box,480,73); lv_obj_set_pos(nova_wx_box,-224,0);
  lv_obj_remove_flag(nova_wx_box,LV_OBJ_FLAG_CLICKABLE);
  lv_obj_remove_flag(nova_wx_box,LV_OBJ_FLAG_SCROLLABLE);
}
static void nova_ip_create(void)
{
  lv_obj_set_pos(nova_clk_time,2,0);
  lv_obj_set_pos(nova_clk_wday,2,46);
  lv_obj_set_pos(nova_clk_date,2,64);
  lv_obj_set_width(nova_idle_name,NOVA_IP_W); lv_obj_set_pos(nova_idle_name,0,30);
  nova_ip_head=nova_bar_label(nova_idle_bar,&nova_font_da14,0x8a96a0,2,98);
  for(int i=0;i<4;i++)
    {
      nova_ip_cap[i]=nova_bar_label(nova_idle_bar,&nova_font_da14,0x9caab5,2,120+i*22);
      nova_ip_val[i]=nova_bar_label(nova_idle_bar,&nova_font_da16,0xe6edf1,NOVA_IP_R,118+i*22);
    }
}
static void nova_ip_update(uint32_t now, bool desktop)
{
  if(!desktop) return;
  bool da=nova_time.valid ? nova_time.da : true;
  bool fresh=nova_ds_at && now-nova_ds_at<90000u;
  nova_label_set(nova_ip_head,da?"I DAG":"TODAY");
  for(int i=0;i<4;i++)
    {
      char v[24];
      if(!fresh) snprintf(v,sizeof v,"--");
      else if(i==0) nova_minutes_text(nova_ds.work_min,da,v,sizeof v);
      else if(i==1) snprintf(v,sizeof v,"%d",nova_ds.done);
      else if(i==2) nova_tok_text(nova_ds.tok_k,da,v,sizeof v);
      else nova_minutes_text(nova_ds.play_min,da,v,sizeof v);
      nova_label_set(nova_ip_cap[i],nova_daysum_caption(i,da));
      if(strcmp(lv_label_get_text(nova_ip_val[i]),v))
        {
          lv_label_set_text(nova_ip_val[i],v);
          lv_obj_set_pos(nova_ip_val[i],NOVA_IP_R-(int)lv_text_get_width(v,(uint32_t)strlen(v),&nova_font_da16,0),118+i*22);
        }
    }
}
