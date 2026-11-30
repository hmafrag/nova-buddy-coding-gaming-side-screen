/* All objects created once, UI thread only. Hardware bar below y=199 untouched. */
#include "nova_touch.h"
static struct nt_mailbox nt_mail;
static lv_obj_t *nt_buttons[5],*nt_menu[3],*nt_mute_label,*nt_status,*nt_values;
static lv_obj_t *nt_mic_label;
static bool nt_auto_hide=true,nt_sleep,nt_mic_on,nt_long,nt_face_valid;
static uint32_t nt_last,nt_tap_at;
static int nt_x,nt_y,nt_menu_id,nt_mood=-1,nt_mode=-1,nt_theme=-1;
static int nt_theme_from=-1,nt_vol_saved=50;
static bool nt_remote_mic;
static void nt_post_ui(unsigned event){pthread_mutex_lock(&nova_stats_lock);nt_post(&nt_mail,event,vis_clock_ms());pthread_mutex_unlock(&nova_stats_lock);}
static void nt_menu_show(int n){nt_menu_id=n;nt_last=lv_tick_get();for(int i=0;i<3;i++)nova_show(nt_menu[i],i+1==n);for(int i=0;i<5;i++)nova_show(nt_buttons[i],n==0);}
static void nt_theme_next(void){nt_theme=(int)(vis_cfg.v[V_THEME]+1u)%9;vis_cfg.v[V_THEME]=(unsigned)nt_theme;}
static void nt_volume(int d){int v=nova_limit(g_volume+d,0,100);snd_setvol(v);if(v>0)nt_vol_saved=v;}
static void nt_mute(void){if(g_volume>0){nt_vol_saved=g_volume;snd_setvol(0);}else snd_setvol(nt_vol_saved>0?nt_vol_saved:50);}
static void nt_brightness(int d){int old=vis_backlight_saved>0?vis_backlight_saved:backlight_get();int v=nova_limit(old+d,10,100);if(vis_backlight_saved>0)vis_backlight_saved=v;else vis_set_backlight(v);}
static void nt_effect(unsigned fx){vis_trigger(fx,lv_tick_get());nt_menu_show(0);}
static void nt_action(int id,bool hold){
 nt_last=lv_tick_get();
 switch(id){
 case 1: nt_sleep=false;nt_post_ui(hold?NT_WAKE_TOGGLE:NT_LISTEN);break;
 case 2: if(hold)nt_menu_show(2);else nt_mute();break;
 case 3: if(hold)nt_post_ui(NT_TALK);else nt_menu_show(1);break;
 case 4: if(hold){nt_menu_show(0);screen_off_animated();}else nt_sleep=!nt_sleep;break;
 case 5: nt_menu_show(hold?3:2);break;
 case 10: nt_effect(VE_HEART);break;
 case 11: nt_post_ui(NT_JOKE);nt_menu_show(0);break;
 case 12: nt_mode=VA_MUSIC;nt_effect(VE_SECRET);break;
 case 13: nt_effect(VE_SUCCESS);break;
 case 14: nt_post_ui(NT_TALK);nt_menu_show(0);break;
 case 15: nt_mode=VA_GAMING;nt_effect(VE_GAME);break;
 case 16: nt_mode=VA_CODING;nt_effect(VE_CODE);break;
 case 17: nt_mode=VA_DESKTOP;nt_mood=NM_HAPPY;nt_menu_show(0);break;
 case 18: nt_effect(1+nova_random()%(VE_COUNT-1));break;
 case 20: nt_brightness(-10);break;
 case 21: nt_brightness(10);break;
 case 22: nt_volume(-10);break;
 case 23: nt_volume(10);break;
 case 24: nt_auto_hide=!nt_auto_hide;break;
 case 25: nt_theme_next();break;
 case 26: nt_mode=-1;nt_mood=-1;nt_theme=-1;if(nt_theme_from>=0)vis_cfg.v[V_THEME]=(unsigned)nt_theme_from;else vis_cfg.v[V_THEME]=0;nt_menu_show(0);break;
 case 30: nt_menu_show(0);break;
 }
}
static void nt_button_cb(lv_event_t *e){lv_event_code_t c=lv_event_get_code(e);int id=(int)(intptr_t)lv_event_get_user_data(e);
 if(c==LV_EVENT_PRESSED){nt_long=false;nt_last=lv_tick_get();}
 else if(c==LV_EVENT_LONG_PRESSED&&id<=5){nt_long=true;nt_action(id,true);}
 else if(c==LV_EVENT_CLICKED&&!nt_long)nt_action(id,false);
}
static lv_obj_t *nt_button(lv_obj_t *parent,int id,int x,int y,int w,int h,const char *label,lv_obj_t **out){
 lv_obj_t *b=lv_button_create(parent);lv_obj_set_pos(b,x,y);lv_obj_set_size(b,w,h);lv_obj_set_style_pad_all(b,0,0);lv_obj_set_style_radius(b,10,0);lv_obj_set_style_border_width(b,0,0);lv_obj_set_style_shadow_width(b,0,0);lv_obj_set_style_bg_color(b,lv_color_hex(0x202428),0);lv_obj_set_style_bg_color(b,lv_color_hex(0x50565c),LV_STATE_PRESSED);lv_obj_remove_flag(b,LV_OBJ_FLAG_SCROLLABLE);lv_obj_add_event_cb(b,nt_button_cb,LV_EVENT_ALL,(void *)(intptr_t)id);
 lv_obj_t *l=lv_label_create(b);lv_label_set_text(l,label);lv_obj_set_style_text_color(l,lv_color_hex(0xe4e7e9),0);lv_obj_center(l);if(out)*out=l;return b;
}
static void nt_create(void){
 nt_buttons[0]=nt_button(nova_face,1,7,76,45,43,"MIC",&nt_mic_label);
 nt_buttons[1]=nt_button(nova_face,2,7,148,45,43,LV_SYMBOL_VOLUME_MAX,&nt_mute_label);
 nt_buttons[2]=nt_button(nova_face,3,428,148,45,43,"+",NULL);
 nt_buttons[3]=nt_button(nova_face,4,7,5,45,43,"Zz",NULL);
 nt_buttons[4]=nt_button(nova_face,5,428,5,45,43,LV_SYMBOL_SETTINGS,NULL);
 for(int i=0;i<3;i++){lv_obj_t *p=nova_shape(nova_face,0x101316);nt_menu[i]=p;lv_obj_set_style_radius(p,0,0);lv_obj_set_size(p,480,199);lv_obj_set_pos(p,0,0);lv_obj_add_flag(p,LV_OBJ_FLAG_CLICKABLE);nt_button(p,30,430,4,43,34,LV_SYMBOL_CLOSE,NULL);}
 const char *names[]={"Love","Joke","Dance","Celebrate","Talk","Gaming","Coding","Relax","Surprise"};
 nova_hw_label(nt_menu[0],"INTERACTION",10,10,400,false,0xd8dce0);
 for(int i=0;i<9;i++)nt_button(nt_menu[0],10+i,10+(i%3)*155,44+(i/3)*49,150,44,names[i],NULL);
 nova_hw_label(nt_menu[1],"QUICK SETTINGS",10,10,400,false,0xd8dce0);
 nt_values=nova_hw_label(nt_menu[1],"",10,43,460,false,0xd8dce0);
 nt_button(nt_menu[1],20,10,70,110,44,"Light -",NULL);nt_button(nt_menu[1],21,125,70,110,44,"Light +",NULL);
 nt_button(nt_menu[1],22,245,70,110,44,"Vol -",NULL);nt_button(nt_menu[1],23,360,70,110,44,"Vol +",NULL);
 nt_button(nt_menu[1],24,10,125,150,49,"Auto hide",NULL);nt_button(nt_menu[1],25,165,125,150,49,"Theme",NULL);nt_button(nt_menu[1],26,320,125,150,49,"Auto mode",NULL);
 nova_hw_label(nt_menu[2],"CONNECTION",10,10,400,false,0xd8dce0);
 nt_status=nova_hw_label(nt_menu[2],"",10,65,460,false,0xd8dce0);
 nova_hw_label(nt_menu[2],"MIC: hold to toggle Hey Nova",10,110,460,false,0x9ca5ab);
 nt_last=lv_tick_get();nt_menu_show(0);
}
static void nt_tick(uint32_t now){
 bool linked;pthread_mutex_lock(&nova_stats_lock);linked=nt_linked(&nt_mail,vis_clock_ms());nt_mic_on=linked&&nt_remote_mic;pthread_mutex_unlock(&nova_stats_lock);
 bool show=nt_visible(nt_auto_hide,nova_touching,now,nt_last);
 if(nt_menu_id==0)for(int i=0;i<5;i++)nova_show(nt_buttons[i],show);
 static int old_mic=-1,old_mute=-1;int mic=nt_mic_on?2:linked?1:0,muted=g_volume==0;
 if(mic!=old_mic){lv_label_set_text(nt_mic_label,mic==2?"MIC*":mic==1?"MIC":"--");old_mic=mic;}
 if(muted!=old_mute){lv_label_set_text(nt_mute_label,muted?LV_SYMBOL_MUTE:LV_SYMBOL_VOLUME_MAX);old_mute=muted;}
 static uint32_t refreshed;static bool once;
 if(nt_menu_id&&(now-refreshed>=500u||!once)){once=true;refreshed=now;char b[96];if(nt_menu_id==2){snprintf(b,sizeof(b),"Light %d%%  |  Volume %d%%  |  Hide %s",vis_backlight_saved>0?vis_backlight_saved:backlight_get(),g_volume,nt_auto_hide?"ON":"OFF");lv_label_set_text(nt_values,b);}if(nt_menu_id==3){snprintf(b,sizeof(b),"Bridge %s  |  Microphone %s",linked?"online":"offline",nt_mic_on?"active":"off");lv_label_set_text(nt_status,b);}}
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
