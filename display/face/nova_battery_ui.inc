/* v1.2.4 battery indicator, UI thread only (called from nt_create/nt_tick).
 * Small pixel battery top-left (x 3..33, y 34..64): clear of the top status
 * line and of the compact NOVA in every mode. While charging the segments
 * fill up in a loop. When the cable goes in, or the battery is tapped, a big
 * pixel battery shows the charge for 3 s. Data: /dev/power, once a second. */
#include "nova_battery.h"
#define NB_BIG_SEGS 5
static lv_obj_t *nb_body,*nb_nub,*nb_seg[NB_SEGS],*nb_pct,*nb_tap;
static lv_obj_t *nb_big,*nb_big_body,*nb_big_nub,*nb_big_seg[NB_BIG_SEGS],*nb_big_label,*nb_menu_label;
static struct nb_status nb_st={0,0,NB_OFF};
static bool nb_valid,nb_known;
static uint32_t nb_read_at,nb_big_until;
static uint32_t nb_seg_c[NB_SEGS],nb_big_c[NB_BIG_SEGS],nb_frame_c,nb_text_c,nb_big_frame_c,nb_nub_c,nb_big_nub_c;
static const uint32_t nb_colors[4]={0xe4e7e9,0x6fd6a0,0xf0b040,0xff5a50};
#define NB_DIM 0x2a2f33
static lv_obj_t *nb_box(lv_obj_t *p,int x,int y,int w,int h,uint32_t c){
 lv_obj_t *o=nova_shape(p,c);lv_obj_set_style_radius(o,0,0);lv_obj_set_pos(o,x,y);lv_obj_set_size(o,w,h);return o;
}
static lv_obj_t *nb_frame(lv_obj_t *p,int x,int y,int w,int h,int bw){
 lv_obj_t *o=nb_box(p,x,y,w,h,0);lv_obj_set_style_bg_opa(o,LV_OPA_TRANSP,0);lv_obj_set_style_border_width(o,bw,0);return o;
}
static void nb_bg(lv_obj_t *o,uint32_t *cache,uint32_t c){if(*cache!=c){*cache=c;nova_paint(o,c);}}
static void nb_border(lv_obj_t *o,uint32_t *cache,uint32_t c){if(*cache!=c){*cache=c;lv_obj_set_style_border_color(o,lv_color_hex(c),0);}}
static void nb_tap_cb(lv_event_t *e){(void)e;nb_big_until=lv_tick_get()+3000u;}
static void nb_create(void){
 nb_body=nb_frame(nova_face,3,34,27,14,2);
 nb_nub=nb_box(nova_face,30,38,3,6,0x9ca5ab);
 for(int i=0;i<NB_SEGS;i++)nb_seg[i]=nb_box(nova_face,7+i*5,38,4,6,NB_DIM);
 nb_pct=nova_bar_label(nova_face,&nova_font_da14,0x9ca5ab,0,50);
 lv_obj_set_width(nb_pct,36);lv_obj_set_style_text_align(nb_pct,LV_TEXT_ALIGN_CENTER,0);
 nb_tap=lv_obj_create(nova_face);lv_obj_set_pos(nb_tap,0,30);lv_obj_set_size(nb_tap,40,40);
 lv_obj_set_style_bg_opa(nb_tap,LV_OPA_TRANSP,0);lv_obj_set_style_border_width(nb_tap,0,0);
 lv_obj_set_style_pad_all(nb_tap,0,0);lv_obj_set_style_shadow_width(nb_tap,0,0);
 lv_obj_remove_flag(nb_tap,LV_OBJ_FLAG_SCROLLABLE);lv_obj_add_flag(nb_tap,LV_OBJ_FLAG_CLICKABLE);
 lv_obj_add_event_cb(nb_tap,nb_tap_cb,LV_EVENT_CLICKED,NULL);
 memset(nb_seg_c,0xff,sizeof nb_seg_c);nb_frame_c=nb_text_c=nb_nub_c=0xffffffffu;
}
/* After the settings page, so it draws on top of everything on the face. */
static void nb_create_big(void){
 nb_big=nb_box(nova_face,130,56,220,124,0x0b0d0f);
 lv_obj_set_style_border_width(nb_big,2,0);lv_obj_set_style_border_color(nb_big,lv_color_hex(0x2a2f33),0);
 nb_big_body=nb_frame(nb_big,38,14,132,56,4);
 nb_big_nub=nb_box(nb_big,170,32,8,20,0x6fd6a0);
 for(int i=0;i<NB_BIG_SEGS;i++)nb_big_seg[i]=nb_box(nb_big,46+i*24,22,20,40,NB_DIM);
 nb_big_label=nova_bar_label(nb_big,&nova_font_da16,0xe4e7e9,0,84);
 lv_obj_set_width(nb_big_label,216);lv_obj_set_style_text_align(nb_big_label,LV_TEXT_ALIGN_CENTER,0);
 memset(nb_big_c,0xff,sizeof nb_big_c);nb_big_frame_c=nb_big_nub_c=0xffffffffu;
 nova_show(nb_big,false);
}
static void nb_read(uint32_t now){
 char buf[256]={0};struct nb_status st;
 int fd=open("/dev/power",O_RDONLY);
 if(fd<0)return;
 ssize_t n=read(fd,buf,sizeof buf-1);close(fd);
 if(n<=0||!nb_parse(buf,&st))return;
 if(nb_known&&!nb_st.ext&&st.ext)nb_big_until=now+3000u;   /* cable plugged in */
 nb_st=st;nb_valid=nb_known=true;
}
static void nb_big_text(char *b,size_t n){
 bool da=nt_da();const char *w;
 switch(nb_st.chg){
 case NB_DONE: w=da?"FULD":"FULL";break;
 case NB_WAIT: w=da?"VENTER":"WAITING";break;
 case NB_FAULT: w=da?"FEJL":"FAULT";break;
 case NB_OFF: w=da?"BATTERI":"BATTERY";break;
 default: w=da?"LADER":"CHARGING";break;
 }
 snprintf(b,n,"%s  %d%%",w,nb_st.pct);
}
static void nb_tick(uint32_t now){
 if(now-nb_read_at>=1000u||!nb_read_at){nb_read_at=now?now:1;nb_read(now);}
 nova_show(nb_body,nb_valid);nova_show(nb_nub,nb_valid);nova_show(nb_pct,nb_valid);
 for(int i=0;i<NB_SEGS;i++)nova_show(nb_seg[i],nb_valid);
 if(!nb_valid){nova_show(nb_big,false);return;}
 int tone=nb_tone(&nb_st),lit=nb_lit(&nb_st,now);
 uint32_t c=nb_colors[tone],fc=tone==NB_C_OK?0x9ca5ab:c;
 nb_border(nb_body,&nb_frame_c,fc);nb_bg(nb_nub,&nb_nub_c,fc);
 for(int i=0;i<NB_SEGS;i++)nb_bg(nb_seg[i],&nb_seg_c[i],i<lit?c:NB_DIM);
 char t[8];snprintf(t,sizeof t,"%d%%",nb_st.pct);nova_label_set(nb_pct,t);
 if(nb_text_c!=fc){nb_text_c=fc;lv_obj_set_style_text_color(nb_pct,lv_color_hex(fc),0);}
 bool big=nt_menu_id==0&&(int32_t)(nb_big_until-now)>0;
 nova_show(nb_big,big);
 if(!big)return;
 int base=nb_st.pct<=0?0:(nb_st.pct+19)/20,blit=base;
 if(base>NB_BIG_SEGS)base=NB_BIG_SEGS;
 if(nb_st.chg==NB_DONE)blit=NB_BIG_SEGS;
 else if(nb_charging(nb_st.chg)){int steps=NB_BIG_SEGS-base+2;blit=base+(int)((now/250u)%(uint32_t)steps);if(blit>NB_BIG_SEGS)blit=NB_BIG_SEGS;}
 else blit=base;
 nb_border(nb_big_body,&nb_big_frame_c,fc);nb_bg(nb_big_nub,&nb_big_nub_c,fc);
 for(int i=0;i<NB_BIG_SEGS;i++)nb_bg(nb_big_seg[i],&nb_big_c[i],i<blit?c:NB_DIM);
 char b[32];nb_big_text(b,sizeof b);nova_label_set(nb_big_label,b);
}
/* Settings page: "Batteri 42% lader". */
static void nb_menu_text(void){
 if(!nb_menu_label)return;
 char b[64];bool da=nt_da();const char *w=nb_word(nb_st.chg,da);
 if(!nb_valid)snprintf(b,sizeof b,"%s --",da?"Batteri":"Battery");
 else snprintf(b,sizeof b,"%s %d%%%s%s",da?"Batteri":"Battery",nb_st.pct,w[0]?"  ":"",w);
 nova_label_set(nb_menu_label,b);
}
