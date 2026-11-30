#ifndef NOVA_DUAL_H
#define NOVA_DUAL_H
#include <stdbool.h>
#include <stdint.h>
/* Depends on nova_visual.h activity constants. */
static inline int nova_dual_mode(bool online, unsigned activity)
{
  if(!online) return VA_DESKTOP;
  return activity==VA_CODING || activity==VA_GAMING ? (int)activity : VA_DESKTOP;
}
/* Four signed minute countdowns, -1 means unavailable. Max seven days. */
static inline bool nova_parse_resets(const char *p,int out[4])
{
  for(int i=0;i<4;i++)
    {
      int v=0,n=0;
      if(*p=='-'){if(p[1]!='1') return false;p+=2;v=-1;}
      else {
        while(*p>='0' && *p<='9'){if(++n>5)return false;v=v*10+(*p++-'0');}
        if(!n || v>10080)return false;
      }
      out[i]=v;
      if(i<3){if(*p!=',')return false;p++;}
      else if(*p)return false;
    }
  return true;
}
/* Drop stale or passed countdowns; do not infer a quota refill. */
static inline int nova_reset_remaining(int mins,uint32_t elapsed)
{
  if(mins<0 || elapsed>=90000u)return -1;
  int remain=mins-(int)(elapsed/60000u);
  return remain<0?-1:remain;
}
static inline bool nova_parse_gameextras(const char *p,int out[3]) {
 const int max[]={100,9999,9999};for(int i=0;i<3;i++){int v=0,n=0;if(*p=='-'){if(p[1]!='1')return false;p+=2;v=-1;}else{while(*p>='0'&&*p<='9'){if(++n>4)return false;v=v*10+(*p++-'0');}if(!n||v>max[i])return false;}out[i]=v;if(i<2){if(*p!=',')return false;p++;}else if(*p)return false;}return true;
}
#endif
