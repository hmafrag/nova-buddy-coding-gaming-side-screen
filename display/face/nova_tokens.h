#ifndef NOVA_TOKENS_H
#define NOVA_TOKENS_H
/* NOVA v1.2 token meter (sent by the Bridge in coding mode):
 *   home visual tokens G,H,P,S,D,W,h0,...,h23
 *   G agent of the active session: 0 none, 1 Codex, 2 Claude
 *   H current local hour (0-23)
 *   P tokens of the current prompt   S tokens of the session
 *   D tokens today                   W tokens in the last 7 days
 *   h0..h23 tokens per hour today
 * All token counts are in thousands. Pure C (no LVGL) so it is host-tested. */
#include <stdbool.h>
#include <stdio.h>
#include <string.h>

#define NOVA_TOK_FIELDS 30
#define NOVA_TOK_MAX 999999999ul

struct nova_tokens
{
  int agent, hour;
  unsigned long prompt, session, today, week;
  unsigned long hourly[24];
};

static inline bool nova_parse_tokens(const char *s, struct nova_tokens *t)
{
  unsigned long v[NOVA_TOK_FIELDS];
  int n = 0, digits = 0;
  unsigned long cur = 0;
  if(!s || strlen(s) > 400) return false;
  for(const char *p = s;; p++)
    {
      if(*p >= '0' && *p <= '9')
        {
          if(++digits > 9) return false;
          cur = cur * 10ul + (unsigned long)(*p - '0');
        }
      else if(*p == ',' || *p == 0)
        {
          if(!digits || n >= NOVA_TOK_FIELDS) return false;
          v[n++] = cur; cur = 0; digits = 0;
          if(!*p) break;
        }
      else return false;
    }
  if(n != NOVA_TOK_FIELDS || v[0] > 2ul || v[1] > 23ul) return false;
  t->agent = (int)v[0]; t->hour = (int)v[1];
  t->prompt = v[2]; t->session = v[3]; t->today = v[4]; t->week = v[5];
  for(int i = 0; i < 24; i++) t->hourly[i] = v[6 + i];
  return true;
}

/* Thousands of tokens as short text: "0", "840k", "3.1M" / "3,1 mio", "12M", "1.2B" / "1,2 mia". */
static inline void nova_tok_text(unsigned long k, bool da, char *out, size_t n)
{
  char sep = da ? ',' : '.';
  if(k == 0) snprintf(out, n, "0");
  else if(k < 1000ul) snprintf(out, n, "%luk", k);
  else if(k < 10000ul) snprintf(out, n, "%lu%c%lu%s", k / 1000ul, sep, k % 1000ul / 100ul, da ? " mio" : "M");
  else if(k < 1000000ul) snprintf(out, n, "%lu%s", k / 1000ul, da ? " mio" : "M");
  else if(k < 10000000ul) snprintf(out, n, "%lu%c%lu%s", k / 1000000ul, sep, k % 1000000ul / 100000ul, da ? " mia" : "B");
  else snprintf(out, n, "%lu%s", k / 1000000ul, da ? " mia" : "B");
}

/* Row captions, in display order: prompt, session, today, 7 days. */
static inline const char *nova_tok_caption(int i, bool da)
{
  static const char *const dk[4] = {"Prompt", "Session", "I dag", "7 dage"};
  static const char *const en[4] = {"Prompt", "Session", "Today", "7 days"};
  if(i < 0 || i > 3) return "";
  return da ? dk[i] : en[i];
}

/* Bar height (0..max_h) for the hourly chart; a used hour is at least 2 px. */
static inline int nova_tok_bar(unsigned long v, unsigned long peak, int max_h)
{
  if(!v || !peak || max_h <= 0) return 0;
  unsigned long h = v * (unsigned long)max_h / peak;
  if(h < 2ul) h = 2ul;
  if(h > (unsigned long)max_h) h = (unsigned long)max_h;
  return (int)h;
}

/* Pixel style: snap a box (left/top/size) to a 4 px grid, at least one 4 px cell. */
static inline void nova_pixel_snap(int *l, int *t, int *w, int *h)
{
  *w = (*w + 2) & ~3; if(*w < 4) *w = 4;
  *h = (*h + 2) & ~3; if(*h < 4) *h = 4;
  *l = (*l + 2) & ~3;
  *t = (*t + 2) & ~3;
}
#endif
