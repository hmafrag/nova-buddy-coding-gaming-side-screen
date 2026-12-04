#ifndef NOVA_GAMEPANEL_H
#define NOVA_GAMEPANEL_H
/* NOVA v1.2 gaming screen data (sent by the Bridge in gaming mode):
 *   home visual gameinfo S,T,A,M,NAME
 *   S  seconds since this game session started     T  minutes played today
 *   A  average FPS this session (-1 unknown)        M  highest GPU temperature this session (-1)
 *   NAME game name, '_' for spaces, only [A-Za-z0-9_.:+-] (safe for the NSH shell)
 * NOVA counts the session timer itself between updates and keeps its own FPS
 * history for the graph. Pure C (no LVGL) so it is host-tested. */
#include <stdbool.h>
#include <stdio.h>
#include <string.h>

#define NOVA_GAME_NAME_MAX 28
#define NOVA_FPS_HIST 44

struct nova_gameinfo
{
  int secs, today_min, avg_fps, max_gpu;
  char name[NOVA_GAME_NAME_MAX + 1];
};

static inline bool nova_game_name_char(char c)
{
  return (c >= 'A' && c <= 'Z') || (c >= 'a' && c <= 'z') || (c >= '0' && c <= '9') ||
         c == '_' || c == '.' || c == ':' || c == '+' || c == '-';
}

/* Reads one integer field (optionally "-1") ending at ','. */
static inline bool nova_game_int(const char **p, int lo, int hi, int *out)
{
  const char *s = *p;
  int v = 0, n = 0;
  bool neg = false;
  if(*s == '-') { neg = true; s++; }
  while(*s >= '0' && *s <= '9') { if(++n > 6) return false; v = v * 10 + (*s++ - '0'); }
  if(!n || *s != ',') return false;
  if(neg) v = -v;
  if(v < lo || v > hi || (neg && v != -1)) return false;
  *out = v; *p = s + 1;
  return true;
}

static inline bool nova_parse_gameinfo(const char *s, struct nova_gameinfo *g)
{
  struct nova_gameinfo t;
  if(!s || strlen(s) > 80) return false;
  if(!nova_game_int(&s, 0, 359999, &t.secs) || !nova_game_int(&s, 0, 1440, &t.today_min) ||
     !nova_game_int(&s, -1, 999, &t.avg_fps) || !nova_game_int(&s, -1, 150, &t.max_gpu))
    return false;
  size_t n = strlen(s);
  if(n > NOVA_GAME_NAME_MAX) return false;
  for(size_t i = 0; i < n; i++)
    {
      if(!nova_game_name_char(s[i])) return false;
      t.name[i] = s[i] == '_' ? ' ' : s[i];
    }
  t.name[n] = 0;
  *g = t;
  return true;
}

/* "0:42", "12:05", then "1t 05m" (da) / "1h 05m" (en). */
static inline void nova_play_text(int secs, bool da, char *out, size_t n)
{
  if(secs < 0) secs = 0;
  if(secs < 3600) snprintf(out, n, "%d:%02d", secs / 60, secs % 60);
  else snprintf(out, n, "%d%s %02dm", secs / 3600, da ? "t" : "h", secs % 3600 / 60);
}

/* Minutes as "45 min" / "2t 40m". */
static inline void nova_minutes_text(int min, bool da, char *out, size_t n)
{
  if(min < 0) min = 0;
  if(min < 60) snprintf(out, n, "%d min", min);
  else snprintf(out, n, "%d%s %02dm", min / 60, da ? "t" : "h", min % 60);
}

/* Session timer colour: normal, amber after 2 hours (time for a break). */
static inline bool nova_play_long(int secs) { return secs >= 2 * 3600; }

/* FPS history ring: newest last. */
struct nova_fps_hist { int v[NOVA_FPS_HIST]; int count; };
static inline void nova_fps_push(struct nova_fps_hist *h, int fps)
{
  if(h->count < NOVA_FPS_HIST) { h->v[h->count++] = fps; return; }
  memmove(h->v, h->v + 1, sizeof(int) * (NOVA_FPS_HIST - 1));
  h->v[NOVA_FPS_HIST - 1] = fps;
}
/* Scale of the graph: the highest value, at least 60 FPS. */
static inline int nova_fps_peak(const struct nova_fps_hist *h)
{
  int p = 60;
  for(int i = 0; i < h->count; i++) if(h->v[i] > p) p = h->v[i];
  return p;
}
#endif
