#ifndef NOVA_VISUAL_H
#define NOVA_VISUAL_H
#include <stdint.h>
#include <stdbool.h>
#include <string.h>
/* Versioned, fixed-size mailbox; no heap or UI calls in parser. */
enum { V_THEME,V_MOTION,V_LIGHT,V_NIGHT,V_TOUCH,V_OVERLAY,V_IDLE,V_BLINK,V_SPEECH,V_EFFECTS,V_BACKLIGHT,V_FIELDS };
enum { VA_DESKTOP,VA_GAMING,VA_CODING,VA_MUSIC,VA_COUNT };
enum { VE_NONE,VE_CONNECT,VE_DISCONNECT,VE_GAME,VE_CODE,VE_SUCCESS,VE_WARN,VE_HEART,VE_ACHIEVE,VE_SECRET,VE_HOLIDAY,VE_BIRTHDAY,VE_NEWYEAR,VE_FPS,VE_COUNT };
struct nova_visual_config { unsigned v[V_FIELDS]; };
static const struct nova_visual_config nova_visual_default={{0,100,100,0,1,1,100,1,100,100,0}};
static const unsigned nova_visual_max[V_FIELDS]={8,100,100,1,1,1,100,2,100,100,1};
static bool nova_visual_numbers(const char *p,unsigned *out,const unsigned *max,unsigned n){
 for(unsigned i=0;i<n;i++){unsigned v=0,d=0;while(*p>='0'&&*p<='9'){if(++d>3)return false;v=v*10u+(unsigned)(*p++-'0');}if(!d||v>max[i])return false;out[i]=v;if(i+1<n){if(*p++!=',')return false;}else if(*p)return false;}return true;
}
static bool nova_visual_parse(const char *p,struct nova_visual_config *c){return nova_visual_numbers(p,c->v,nova_visual_max,V_FIELDS)&&c->v[V_LIGHT]>=20;}
static uint32_t nova_visual_dim(uint32_t c,unsigned light){return (((c>>16)&255u)*light/100u<<16)|(((c>>8)&255u)*light/100u<<8)|((c&255u)*light/100u);}
static uint32_t nova_visual_color(unsigned theme,uint32_t mood,unsigned light,bool urgent){
 static const uint32_t palette[]={0,0xdddddd,0x9b8cff,0xffd4a2,0xaabdcf,0x59e5a0,0x7ddcff,0xff994f,0xefd68d};
 return nova_visual_dim(urgent||theme==0?mood:palette[theme<9?theme:0],light);
}
static unsigned nova_visual_light(const struct nova_visual_config *c){return c->v[V_NIGHT]&&c->v[V_LIGHT]>40?40:c->v[V_LIGHT];}
static unsigned nova_visual_motion(const struct nova_visual_config *c){return c->v[V_NIGHT]?c->v[V_MOTION]/3:c->v[V_MOTION];}
static unsigned nova_visual_interval(const struct nova_visual_config *c){return 8000u+(100u-c->v[V_EFFECTS])*550u+(c->v[V_NIGHT]?30000u:0u);}
static inline unsigned nova_visual_envelope_value(uint32_t total,unsigned n){return n?((total/n)>7000?100u:(total/n)*100u/7000u):0u;}
static inline unsigned nova_visual_envelope(const int16_t *s,unsigned n){uint32_t total=0;for(unsigned i=0;i<n;i++){int v=s[i];total+=(unsigned)(v<0?-v:v);}return nova_visual_envelope_value(total,n);}
static unsigned nova_visual_face_radius(unsigned theme){return theme==8?0u:theme==2?7u:theme==3?24u:255u;}
static bool nova_visual_effect_allowed(const struct nova_visual_config *c,bool urgent,bool speaking,bool sleep){return c->v[V_OVERLAY]&&!urgent&&!speaking&&!sleep;}
#endif
