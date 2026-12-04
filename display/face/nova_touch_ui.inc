/* All objects created once, UI thread only.
 * v1.2.3: three buttons on the left under NOVA, just above the usage line
 * (MIC, sound, settings). The + menu and the Zz button are gone. One settings
 * page covers the screen above the usage line (480x248).
 * v1.2.4: battery indicator top-left + charging animation (nova_battery_ui.inc). */
#include "nova_touch.h"
#define NOVA_FW_VERSION "v1.2.4"
static struct nt_mailbox nt_mail;
static lv_obj_t *nt_buttons[3],*nt_menu,*nt_mute_label,*nt_status,*nt_title;
static lv_obj_t *nt_mic_label;
static bool nt_auto_hide=true,nt_sleep,nt_mic_on,nt_long,nt_face_valid,nt_dirty;
static uint32_t nt_last,nt_tap_at;
static int nt_x,nt_y,nt_menu_id,nt_mood=-1,nt_mode=-1,nt_theme=-1;
static int nt_theme_from=-1,nt_vol_saved=50;
static bool nt_remote_mic;
/* Text buttons follow the Bridge's language (Danish until it says otherwise). */
struct nt_text{lv_obj_t *l;int id;const char *da,*en;};
static struct nt_text nt_texts[12];
static int nt_ntexts,nt_lang=-1;
static bool nt_da(void){return nova_time.valid?nova_time.da:true;}
static void nt_texts_set(bool force){
 int da=nt_da();if(!force&&da==nt_lang)return;nt_lang=da;
 if(nt_title)lv_label_set_text(nt_title,da?"INDSTILLINGER":"SETTINGS");
 for(int i=0;i<nt_ntexts;i++){
  char b[32];const char *s=da?nt_texts[i].da:nt_texts[i].en;
  if(nt_texts[i].id==24){snprintf(b,sizeof b,"%s: %s",da?"Skjul":"Hide",nt_auto_hide?(da?"til":"on"):(da?"fra":"off"));s=b;}
  lv_label_set_text(nt_texts[i].l,s);
 }
}
#include "nova_battery_ui.inc"
static void nt_post_ui(unsigned event){pthread_mutex_lock(&nova_stats_lock);nt_post(&nt_mail,event,vis_clock_ms());pthread_mutex_unlock(&nova_stats_lock);}
/* n: 0 closed, 1 settings. Light and volume go to the SD card when it closes. */
static void nt_menu_show(int n){
 if(nt_menu_id&&!n&&nt_dirty&&vis_backlight_saved<0){nt_dirty=false;g_volume_init=g_volume;settings_save();}
 nt_menu_id=n;nt_last=lv_tick_get();nova_show(nt_menu,n!=0);
 for(int i=0;i<3;i++)nova_show(nt_buttons[i],n==0);
 if(n)nt_texts_set(true);
}
static void nt_theme_next(void){nt_theme=(int)(vis_cfg.v[V_THEME]+1u)%9;vis_cfg.v[V_THEME]=(unsigned)nt_theme;}
static void nt_volume(int d){int v=nova_limit(g_volume+d,0,100);snd_setvol(v);if(v>0)nt_vol_saved=v;nt_dirty=true;}
static void nt_mute(void){if(g_volume>0){nt_vol_saved=g_volume;snd_setvol(0);}else snd_setvol(nt_vol_saved>0?nt_vol_saved:50);}
static void nt_brightness(int d){int old=vis_backlight_saved>0?vis_backlight_saved:backlight_get();int v=nova_limit(old+d,10,100);if(vis_backlight_saved>0)vis_backlight_saved=v;else vis_set_backlight(v);nt_dirty=true;}
static void nt_action(int id,bool hold){
 nt_last=lv_tick_get();
 switch(id){
 case 1: nt_sleep=false;nt_post_ui(hold?NT_WAKE_TOGGLE:NT_LISTEN);break;
 case 2: if(hold)nt_menu_show(1);else nt_mute();break;
 case 3: nt_menu_show(1);break;
 case 20: nt_brightness(-10);break;
 case 21: nt_brightness(10);break;
 case 22: nt_volume(-10);break;
 case 23: nt_volume(10);break;
 case 24: nt_auto_hide=!nt_auto_hide;nt_texts_set(true);break;
 case 25: nt_theme_next();break;
 case 26: nt_mode=-1;nt_mood=-1;nt_theme=-1;if(nt_theme_from>=0)vis_cfg.v[V_THEME]=(unsigned)nt_theme_from;else vis_cfg.v[V_THEME]=0;nt_menu_show(0);break;
 case 27: nt_post_ui(NT_WAKE_TOGGLE);break;
 case 28: snd_melody();break;
 case 29: nt_menu_show(0);screen_off_animated();break;
 case 30: nt_menu_show(0);break;
 }
}
static void nt_button_cb(lv_event_t *e){lv_event_code_t c=lv_event_get_code(e);int id=(int)(intptr_t)lv_event_get_user_data(e);
 if(c==LV_EVENT_PRESSED){nt_long=false;nt_last=lv_tick_get();}
 else if(c==LV_EVENT_LONG_PRESSED&&id<=3){nt_long=true;nt_action(id,true);}
 else if(c==LV_EVENT_CLICKED&&!nt_long)nt_action(id,false);
}
static lv_obj_t *nt_button(lv_obj_t *parent,int id,int x,int y,int w,int h,const char *label,lv_obj_t **out){
 lv_obj_t *b=lv_button_create(parent);lv_obj_set_pos(b,x,y);lv_obj_set_size(b,w,h);lv_obj_set_style_pad_all(b,0,0);lv_obj_set_style_radius(b,6,0);lv_obj_set_style_border_width(b,0,0);lv_obj_set_style_shadow_width(b,0,0);lv_obj_set_style_bg_color(b,lv_color_hex(0x202428),0);lv_obj_set_style_bg_color(b,lv_color_hex(0x50565c),LV_STATE_PRESSED);lv_obj_remove_flag(b,LV_OBJ_FLAG_SCROLLABLE);lv_obj_add_event_cb(b,nt_button_cb,LV_EVENT_ALL,(void *)(intptr_t)id);
 lv_obj_t *l=lv_label_create(b);lv_label_set_text(l,label);lv_obj_set_style_text_color(l,lv_color_hex(0xe4e7e9),0);lv_obj_center(l);if(out)*out=l;return b;
}
static void nt_text_button(int id,int x,int y,int w,const char *da,const char *en){
 lv_obj_t *l;nt_button(nt_menu,id,x,y,w,46,da,&l);lv_obj_set_style_text_font(l,&nova_font_da16,0);
 if(nt_ntexts<12)nt_texts[nt_ntexts++]=(struct nt_text){l,id,da,en};
}
static void nt_create(void){
 /* Left column, x 2..38: clear of the small NOVA (from x 48) and above CODEX (y 248). */
 nt_buttons[0]=nt_button(nova_face,1,2,116,36,40,"MIC",&nt_mic_label);
 nt_buttons[1]=nt_button(nova_face,2,2,160,36,40,LV_SYMBOL_VOLUME_MAX,&nt_mute_label);
 nt_buttons[2]=nt_button(nova_face,3,2,204,36,40,LV_SYMBOL_SETTINGS,NULL);
 nb_create();
 nt_menu=nova_shape(nova_face,0x101316);lv_obj_set_style_radius(nt_menu,0,0);lv_obj_set_size(nt_menu,480,248);lv_obj_set_pos(nt_menu,0,0);lv_obj_add_flag(nt_menu,LV_OBJ_FLAG_CLICKABLE);
 nt_button(nt_menu,30,430,4,43,34,LV_SYMBOL_CLOSE,NULL);
 nt_title=nova_bar_label(nt_menu,&nova_font_da16,0xd8dce0,10,10);
 nt_status=nova_bar_label(nt_menu,&nova_font_da14,0x9ca5ab,10,42);
 nb_menu_label=nova_bar_label(nt_menu,&nova_font_da14,0x9ca5ab,200,14);
 for(int i=0;i<4;i++){static const char *da[]={"Lys -","Lys +","Lyd -","Lyd +"},*en[]={"Light -","Light +","Vol -","Vol +"};nt_text_button(20+i,10+i*116,68,110,da[i],en[i]);}
 nt_text_button(25,10,122,110,"Tema","Theme");
 nt_text_button(24,126,122,110,"Skjul","Hide");
 nt_text_button(27,242,122,110,"Hey Nova","Hey Nova");
 nt_text_button(28,358,122,110,"Test lyd","Test sound");
 nt_text_button(26,10,176,226,"Nulstil ansigt","Reset face");
 nt_text_button(29,242,176,226,"Sluk sk\xc3\xa6rm","Screen off");
 nb_create_big();
 nt_last=lv_tick_get();nt_menu_show(0);
}
static void nt_tick(uint32_t now){
 bool linked;pthread_mutex_lock(&nova_stats_lock);linked=nt_linked(&nt_mail,vis_clock_ms());nt_mic_on=linked&&nt_remote_mic;pthread_mutex_unlock(&nova_stats_lock);
 bool show=nt_visible(nt_auto_hide,nova_touching,now,nt_last);
 if(nt_menu_id==0)for(int i=0;i<3;i++)nova_show(nt_buttons[i],show);
 static int old_mic=-1,old_mute=-1;int mic=nt_mic_on?2:linked?1:0,muted=g_volume==0;
 if(mic!=old_mic){lv_label_set_text(nt_mic_label,mic==2?"MIC*":mic==1?"MIC":"--");old_mic=mic;}
 if(muted!=old_mute){lv_label_set_text(nt_mute_label,muted?LV_SYMBOL_MUTE:LV_SYMBOL_VOLUME_MAX);old_mute=muted;}
 nb_tick(now);
 static uint32_t refreshed;static bool once;
 if(nt_menu_id&&(now-refreshed>=500u||!once)){
  once=true;refreshed=now;bool da=nt_da();char b[112];
  snprintf(b,sizeof b,"%s %d%%  |  %s %d%%  |  Bridge %s  |  MIC %s  |  " NOVA_FW_VERSION,
   da?"Lys":"Light",vis_backlight_saved>0?vis_backlight_saved:backlight_get(),da?"Lyd":"Volume",g_volume,
   linked?"online":"offline",nt_mic_on?(da?"til":"on"):(da?"fra":"off"));
  nova_label_set(nt_status,b);
  nb_menu_text();
  nt_texts_set(false);
 }
}
/* Read-only local screen snapshot. No arbitrary addresses, file paths or writes. */
#include "nova_mirror.h"
static uint8_t nt_mirror_prev[NMIR_FRAME];
static uint32_t nt_mirror_hash;
static bool nt_mirror_valid;
static int nt_mirror_frame(bool v2,bool hasbase,uint32_t base)
{
  struct fb_videoinfo_s vi;
  struct fb_planeinfo_s pi;
  uint8_t *frame=NULL,*line=NULL;
  char *hexline=NULL;
  int fd=open("/dev/fb0",O_RDONLY),ret=1;
  if(fd<0)goto done;
  memset(&vi,0,sizeof(vi));memset(&pi,0,sizeof(pi));
  if(ioctl(fd,FBIOGET_VIDEOINFO,(unsigned long)(uintptr_t)&vi)<0 ||
     ioctl(fd,FBIOGET_PLANEINFO,(unsigned long)(uintptr_t)&pi)<0 ||
     vi.xres!=480 || vi.yres!=272 || vi.nplanes!=1 || vi.fmt!=FB_FMT_RGB16_565 ||
     pi.bpp!=16 || !nmir_geometry(pi.stride,pi.fblen,pi.xoffset,pi.yoffset))goto done;
  frame=malloc(NMIR_FRAME);line=malloc(960u);hexline=malloc(NMIR_ROW*2u+1u);
  if(!frame||!line||!hexline)goto done;
  /* Capture before transmitting. The display can refresh mid-capture. */
  for(unsigned y=0;y<NMIR_H;y++){
    off_t offset=(off_t)(4u*y*pi.stride);
    if(lseek(fd,offset,SEEK_SET)!=offset)goto done;
    size_t got=0;
    while(got<960u){ssize_t n=read(fd,line+got,960u-got);if(n<=0)goto done;got+=(size_t)n;}
    nmir_sample(line,frame+y*NMIR_ROW);
  }
  uint32_t hash=nmir_hash(2166136261u,frame,NMIR_FRAME);
  bool delta=v2&&hasbase&&nt_mirror_valid&&base==nt_mirror_hash;
  if(v2){if(delta)printf("NOVA MIRROR BEGIN V2 120 68 %08lx\n",(unsigned long)base);else printf("NOVA MIRROR BEGIN V2 120 68 full\n");}
  else printf("NOVA MIRROR BEGIN V1 120 68\n");
  for(unsigned y=0;y<NMIR_H;y++){
    const uint8_t *row=frame+y*NMIR_ROW;
    if(delta&&!memcmp(row,nt_mirror_prev+y*NMIR_ROW,NMIR_ROW))continue;
    if(v2){
      if(nmir_rle(row,hexline,NMIR_ROW*2u+1u))printf("NOVA MIRROR ROW %02u R %s\n",y,hexline);
      else {nmir_hex(row,hexline);printf("NOVA MIRROR ROW %02u H %s\n",y,hexline);}
    }else{nmir_hex(row,hexline);printf("NOVA MIRROR ROW %02u %s\n",y,hexline);}
  }
  printf("NOVA MIRROR END %08lx\n",(unsigned long)hash);
  if(v2){memcpy(nt_mirror_prev,frame,NMIR_FRAME);nt_mirror_hash=hash;nt_mirror_valid=true;}
  fflush(stdout);ret=0;
 done:
  if(fd>=0)close(fd);
  free(frame);free(line);free(hexline);
  if(ret)printf("NOVA ERROR: framebuffer unavailable\n");
  return ret;
}
static int nt_shell(int argc,char *argv[]){
 if(!g_home_running||argc<3)goto bad;
 if(argc==4&&!strcmp(argv[2],"mirror")){
  if(!strcmp(argv[3],"status")){printf("NOVA MIRROR READY V1\n");return 0;}
  if(!strcmp(argv[3],"frame"))return nt_mirror_frame(false,false,0);
 }
 if(argc==4&&!strcmp(argv[2],"mirror")&&!strcmp(argv[3],"stream")){printf("NOVA MIRROR READY V2\n");return 0;}
 if(argc==5&&!strcmp(argv[2],"mirror")&&!strcmp(argv[3],"stream")){
  const char *b=argv[4];if(!strcmp(b,"full"))return nt_mirror_frame(true,false,0);
  if(strlen(b)==8){uint32_t val=0;bool ok=true;for(unsigned i=0;i<8;i++){char c=b[i];unsigned d;if(c>='0'&&c<='9')d=c-'0';else if(c>='a'&&c<='f')d=c-'a'+10;else{ok=false;break;}val=(val<<4)|d;}if(ok)return nt_mirror_frame(true,true,val);}
 }
 if(argc==3&&!strcmp(argv[2],"status")){printf("NOVA TOUCH READY V1\n");return 0;}
 if(argc==4&&!strcmp(argv[2],"poll")&&(!strcmp(argv[3],"0")||!strcmp(argv[3],"1"))){unsigned event;pthread_mutex_lock(&nova_stats_lock);nt_remote_mic=argv[3][0]=='1';event=nt_poll(&nt_mail,vis_clock_ms());pthread_mutex_unlock(&nova_stats_lock);printf("NOVA TOUCH EVENT %u\n",event);return 0;}
 bad:printf("NOVA ERROR: invalid touch command\n");return 1;
}
