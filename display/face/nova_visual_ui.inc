/* Called only on LVGL thread. One fixed pool, no allocations during animation. */
static lv_obj_t *vis_parts[12];
static uint32_t vis_next,vis_fx_at,vis_queued_at,vis_idle_at,vis_backlight_retry;
static unsigned vis_effect,vis_queued,vis_idle_kind,vis_last_activity;
static bool vis_was_online;
static int vis_last_state=-1,vis_last_theme=-1,vis_last_light=-1,vis_backlight_saved=-1;
static uint32_t vis_last_color[12];
static void vis_part(unsigned i,int x,int y,int w,int h,uint32_t color){
 if(i>=12)return;
 if(vis_last_color[i]!=color){nova_paint(vis_parts[i],color);vis_last_color[i]=color;}
 nova_frect(vis_parts[i],x,y,w,h);nova_show(vis_parts[i],true);
}
static void vis_create(void){
 for(unsigned i=0;i<12;i++){vis_parts[i]=nova_shape(nova_face,0xffffff);vis_last_color[i]=0xffffff;nova_show(vis_parts[i],false);}
}
static void vis_trigger(unsigned fx,uint32_t now){if(fx>VE_NONE&&fx<VE_COUNT){vis_queued=fx;vis_queued_at=now;}}
static void vis_theme_style(void){
 int theme=(int)vis_cfg.v[V_THEME],light=(int)nova_visual_light(&vis_cfg);
 /* v0.9.8: eye and pupil radius are sprung in nova_blink (theme and agent shapes). */
 if(theme!=vis_last_theme)vis_last_theme=theme;
 if(light!=vis_last_light){for(int i=0;i<2;i++)nova_paint(nova_cheek[i],nova_visual_dim(0xf2a0a9,(unsigned)light));vis_last_light=light;}
}
/* Opt-in physical backlight dimming. Never touch the driver while screen is blank;
 * restore the observed level when leaving buddy or exiting night mode. */
static bool vis_set_backlight(int value){char b[8];int fd=open("/dev/backlight",O_WRONLY);if(fd<0)return false;int len=snprintf(b,sizeof(b),"%d",value);ssize_t n=write(fd,b,len);close(fd);return n==len;}
static void vis_backlight_tick(uint32_t now){
 if(g_blank!=NULL || (vis_backlight_retry && (int32_t)(now-vis_backlight_retry)<0))return;
 bool dim=vis_cfg.v[V_NIGHT]&&vis_cfg.v[V_BACKLIGHT]&&lv_screen_active()==g_home;
 if(dim&&vis_backlight_saved<0){int old=backlight_get();vis_backlight_saved=0;if(old>25&&old<=100&&vis_set_backlight(25))vis_backlight_saved=old;}
 else if(!dim&&vis_backlight_saved>=0){if(vis_backlight_saved==0||vis_set_backlight(vis_backlight_saved))vis_backlight_saved=-1;else vis_backlight_retry=now+2000u;}
}
static void vis_update(uint32_t now,int state,bool annoyed,int display_mood){
 (void)display_mood;
 bool urgent=state==N_ERROR||state==N_WARNING||nova_state==N_ERROR||nova_state==N_WARNING||annoyed, speaking=state==N_SPEAKING;
 bool sleep=state==N_SLEEP, touch=nova_touching|| (nova_touched&&now-nova_touch_at<1500u);
 bool voice=speaking||state==N_LISTENING||state==N_THINKING;
 unsigned motion=nova_visual_motion(&vis_cfg), light=nova_visual_light(&vis_cfg);
 unsigned activity=nova_online?vis_activity:VA_DESKTOP;
 uint32_t c=nova_color, dim=nova_visual_dim(0x9ba5ad,light);
 if(nova_online!=vis_was_online){vis_trigger(nova_online?VE_CONNECT:VE_DISCONNECT,now);vis_was_online=nova_online;}
 if(nova_state!=vis_last_state){if(nova_state==N_SUCCESS)vis_trigger(VE_SUCCESS,now);vis_last_state=nova_state;}
 if(activity!=vis_last_activity){if(activity==VA_GAMING)vis_trigger(VE_GAME,now);else if(activity==VA_CODING)vis_trigger(VE_CODE,now);vis_last_activity=activity;}
 if(vis_effect&&now-vis_fx_at>=3000u)vis_effect=VE_NONE;
 if(vis_queued&&now-vis_queued_at>=15000u)vis_queued=VE_NONE;
 if(!vis_cfg.v[V_OVERLAY])vis_queued=vis_effect=VE_NONE;
 if(vis_queued&&!urgent&&!voice&&!sleep&&!(touch&&vis_cfg.v[V_TOUCH])){vis_effect=vis_queued;vis_queued=VE_NONE;vis_fx_at=now;}
 if(!vis_next)vis_next=now+nova_visual_interval(&vis_cfg);
 if((int32_t)(now-vis_next)>=0){vis_next=now+nova_visual_interval(&vis_cfg);if(!urgent&&!voice&&!sleep&&activity==VA_DESKTOP&&vis_cfg.v[V_EFFECTS]&&vis_cfg.v[V_IDLE]&&motion){vis_idle_kind=(vis_idle_kind+1)%4;vis_idle_at=now;}}
 unsigned used=0;
 if(urgent){
  /* Critical warning stays visible, even with decorative overlays disabled. */
  uint32_t warn=nova_visual_dim(0xff947c,light);vis_part(used++,240,22,8,18,warn);vis_part(used++,240,37,8,8,warn);
  if(annoyed&&vis_cfg.v[V_OVERLAY]){vis_part(used++,58,28,5,17,warn);vis_part(used++,68,24,17,5,warn);}
 }
 else if(sleep){if(vis_cfg.v[V_OVERLAY])for(unsigned i=0;i<3;i++)vis_part(used++,385+i*16,60-i*12,5+i*2,5+i*2,dim);}
 else if(voice){
  if(vis_cfg.v[V_OVERLAY])for(unsigned i=0;i<5;i++){int h=speaking?4+(int)vis_audio_level*(int)(5-(i>2?i-2:2-i))/12:4+(int)(((now*motion/100u)/120u+i)%5u)*2;vis_part(used++,205+i*17,190,5,h>14?14:h,c);}
 }
 else if(touch&&vis_cfg.v[V_TOUCH]){if(vis_cfg.v[V_OVERLAY]){uint32_t pink=nova_visual_dim(0xe68c9e,light);vis_part(used++,72,46,15,12,pink);vis_part(used++,86,46,15,12,pink);vis_part(used++,79,54,13,13,pink);}}
 else if(vis_effect&&nova_visual_effect_allowed(&vis_cfg,urgent,speaking,sleep)){
  if(vis_effect==VE_CONNECT||vis_effect==VE_DISCONNECT){uint32_t link=nova_visual_dim(vis_effect==VE_CONNECT?0x85e7c8:0xff947c,light);vis_part(used++,228,25,12,8,link);vis_part(used++,252,25,12,8,link);if(vis_effect==VE_CONNECT)vis_part(used++,240,25,14,4,link);else {vis_part(used++,240,17,4,10,link);vis_part(used++,240,34,4,4,link);}}
  else if(vis_effect==VE_GAME){vis_part(used++,64,91,16,54,dim);vis_part(used++,416,91,16,54,dim);vis_part(used++,64,55,8,26,dim);vis_part(used++,416,55,8,26,dim);vis_part(used++,89,38,53,5,dim);vis_part(used++,391,38,53,5,dim);}
  else if(vis_effect==VE_CODE){for(unsigned i=0;i<2;i++){int x=i?335:145;vis_part(used++,x,47,104,4,dim);vis_part(used++,x,135,104,4,dim);vis_part(used++,x-52,91,4,88,dim);vis_part(used++,x+52,91,4,88,dim);}vis_part(used++,240,89,82,4,dim);vis_part(used++,111,56,22,3,c);vis_part(used++,301,56,22,3,c);}
  else if(vis_effect==VE_HOLIDAY){uint32_t red=nova_visual_dim(0xf45555,light),white=nova_visual_dim(0xffffff,light);vis_part(used++,240,30,70,10,white);vis_part(used++,240,19,53,14,red);vis_part(used++,247,10,30,8,red);vis_part(used++,262,7,9,9,white);}
  else if(vis_effect==VE_ACHIEVE){uint32_t gold=nova_visual_dim(0xf4d477,light);vis_part(used++,240,40,31,20,gold);vis_part(used++,240,54,6,12,gold);vis_part(used++,240,62,32,5,gold);vis_part(used++,220,34,8,14,gold);vis_part(used++,260,34,8,14,gold);}
  else if(vis_effect==VE_FPS){vis_part(used++,240,43,35,6,nova_visual_dim(0x85e7c8,light));}
  else if(vis_effect==VE_SUCCESS||vis_effect==VE_SECRET||vis_effect==VE_BIRTHDAY||vis_effect==VE_NEWYEAR){for(unsigned i=0;i<12;i++){unsigned age=(now-vis_fx_at)*motion/100u;int x=18+(int)((i*83u+age/24u)%444u);int y=18+(int)((i*31u+age/14u)%157u);static const uint32_t p[]={0x85e7c8,0xc8afff,0xf4d477,0xff947c};vis_part(used++,x,y,5,8,nova_visual_dim(p[i%4],light));}}
  else if(vis_effect==VE_HEART){uint32_t pink=nova_visual_dim(0xe68c9e,light);vis_part(used++,232,32,15,13,pink);vis_part(used++,248,32,15,13,pink);vis_part(used++,240,42,14,14,pink);}
  else if(vis_effect==VE_WARN){vis_part(used++,240,30,8,20,nova_visual_dim(0xff947c,light));vis_part(used++,240,44,8,8,nova_visual_dim(0xff947c,light));}
 }
 else if(activity==VA_GAMING||activity==VA_MUSIC){
  if(vis_cfg.v[V_OVERLAY]){vis_part(used++,64,91,16,54,dim);vis_part(used++,416,91,16,54,dim);vis_part(used++,64,55,8,26,dim);vis_part(used++,416,55,8,26,dim);vis_part(used++,89,38,53,5,dim);vis_part(used++,391,38,53,5,dim);if(activity==VA_MUSIC)for(unsigned i=0;i<5;i++){int h=3+(int)(vis_music_level*(5-(i>2?i-2:2-i))/15u);vis_part(used++,205+i*17,190,6,h>15?15:h,c);}}
 }
 else if(activity==VA_CODING){if(vis_cfg.v[V_OVERLAY]){for(unsigned i=0;i<2;i++){int x=i?335:145;vis_part(used++,x,47,104,4,dim);vis_part(used++,x,135,104,4,dim);vis_part(used++,x-52,91,4,88,dim);vis_part(used++,x+52,91,4,88,dim);}vis_part(used++,240,89,82,4,dim);vis_part(used++,111,56,22,3,c);vis_part(used++,301,56,22,3,c);}}
 for(unsigned i=used;i<12;i++)nova_show(vis_parts[i],false);
}
