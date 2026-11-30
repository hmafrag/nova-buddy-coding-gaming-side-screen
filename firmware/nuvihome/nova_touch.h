#ifndef NOVA_TOUCH_H
#define NOVA_TOUCH_H
#include <stdint.h>
#include <stdbool.h>
/* v0.9.8: NT_STOP = the user tapped NOVA while she was speaking; the Garmin already
 * stopped locally, the Bridge drops the rest of that message. */
enum { NT_NONE, NT_LISTEN, NT_WAKE_TOGGLE, NT_JOKE, NT_TALK, NT_STOP, NT_COUNT };
enum { NT_TAP, NT_DOUBLE, NT_LEFT, NT_RIGHT, NT_UP, NT_DOWN };
struct nt_mailbox { unsigned event; uint32_t at, poll; bool linked; };
static inline bool nt_linked(const struct nt_mailbox *m, uint32_t now) { return m->linked && now-m->poll<=6000u; }
static inline bool nt_post(struct nt_mailbox *m,unsigned event,uint32_t now) {
 if(!nt_linked(m,now)||event==0||event>=NT_COUNT)return false;
 m->event=event;m->at=now;return true;
}
static inline unsigned nt_poll(struct nt_mailbox *m,uint32_t now) {
 unsigned e=nt_linked(m,now)&&now-m->at<=5000u?m->event:0;
 m->event=0;m->linked=true;m->poll=now;return e;
}
static inline int nt_gesture(int dx,int dy,bool twice) {
 int ax=dx<0?-dx:dx,ay=dy<0?-dy:dy;
 if(ax>=65&&ax>ay*2)return dx<0?NT_LEFT:NT_RIGHT;
 if(ay>=55&&ay>ax*2)return dy<0?NT_UP:NT_DOWN;
 return ax<20&&ay<20&&twice?NT_DOUBLE:NT_TAP;
}
static inline bool nt_visible(bool auto_hide,bool pressed,uint32_t now,uint32_t last) {return !auto_hide||pressed||now-last<5000u;}
#endif
