#ifndef NOVA_IDLEPANEL_H
#define NOVA_IDLEPANEL_H
/* NOVA v1.2.2 idle screen: today's summary, sent by the Bridge in every mode:
 *   home visual daysum D,W,K,G
 *   D coding jobs finished today     W minutes coded today
 *   K tokens used today (thousands)  G minutes played today
 * Pure C (no LVGL) so it is host-tested. */
#include <stdbool.h>
#include <stdio.h>
#include <string.h>

struct nova_daysum { int done, work_min, play_min; unsigned long tok_k; };

static inline bool nova_parse_daysum(const char *s, struct nova_daysum *d)
{
  unsigned long v[4];
  int n = 0, digits = 0;
  unsigned long cur = 0;
  if(!s || strlen(s) > 40) return false;
  for(const char *p = s;; p++)
    {
      if(*p >= '0' && *p <= '9')
        {
          if(++digits > 9) return false;
          cur = cur * 10ul + (unsigned long)(*p - '0');
        }
      else if(*p == ',' || *p == 0)
        {
          if(!digits || n >= 4) return false;
          v[n++] = cur; cur = 0; digits = 0;
          if(!*p) break;
        }
      else return false;
    }
  if(n != 4 || v[0] > 9999ul || v[1] > 1440ul || v[3] > 1440ul) return false;
  d->done = (int)v[0]; d->work_min = (int)v[1]; d->tok_k = v[2]; d->play_min = (int)v[3];
  return true;
}

/* Row captions, in display order: coded, jobs, tokens, played. */
static inline const char *nova_daysum_caption(int i, bool da)
{
  static const char *const dk[4] = {"Kodet", "Opgaver", "Tokens", "Spillet"};
  static const char *const en[4] = {"Coded", "Jobs done", "Tokens", "Played"};
  if(i < 0 || i > 3) return "";
  return da ? dk[i] : en[i];
}
#endif
