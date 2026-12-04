#ifndef NOVA_BATTERY_H
#define NOVA_BATTERY_H
/* NOVA v1.2.4 battery indicator: parses the /dev/power line of the
 * mt3351 power driver and decides what the pixel battery shows.
 *   ... bat_pct=42 ext=1 ... chg=fast ...
 * Pure C (no LVGL) so it is host-tested. */
#include <stdbool.h>
#include <stdint.h>
#include <stdlib.h>
#include <string.h>

enum { NB_OFF, NB_PRE, NB_PRE2, NB_FAST, NB_CV, NB_DONE, NB_WAIT, NB_FAULT, NB_N };
#define NB_SEGS 4

struct nb_status { int pct, ext, chg; };

static inline bool nb_charging(int chg) { return chg >= NB_PRE && chg <= NB_CV; }

/* Value of "key=" as an int; false if the key is missing or not a number. */
static inline bool nb_field(const char *s, const char *key, int *out)
{
  const char *p = s;
  size_t n = strlen(key);
  while((p = strstr(p, key)) != NULL) {
    if((p == s || p[-1] == ' ') && p[n] == '=') {
      char *end;
      long v = strtol(p + n + 1, &end, 10);
      if(end == p + n + 1) return false;
      *out = (int)v;
      return true;
    }
    p += n;
  }
  return false;
}

/* Parses one /dev/power line. A line from a driver without chg= (v1.2.3)
 * still gives pct/ext, with chg = NB_OFF. Leaves *st alone on failure. */
static inline bool nb_parse(const char *s, struct nb_status *st)
{
  static const char *const names[NB_N] = { "off", "pre", "pre2", "fast", "cv", "done", "wait", "fault" };
  struct nb_status t = { 0, 0, NB_OFF };
  const char *c;
  if(!s || !nb_field(s, "bat_pct", &t.pct) || !nb_field(s, "ext", &t.ext)) return false;
  if(t.pct < 0 || t.pct > 100) return false;
  t.ext = t.ext != 0;
  c = strstr(s, " chg=");
  if(c) {
    c += 5;
    size_t n = strcspn(c, " \r\n");
    for(int i = 0; i < NB_N; i++)
      if(strlen(names[i]) == n && !strncmp(c, names[i], n)) t.chg = i;
  }
  *st = t;
  return true;
}

/* Segments lit at time now (ms). Charging sweeps from the charge level up
 * to full; nearly full blinks the last segment. Very low on battery blinks. */
static inline int nb_lit(const struct nb_status *st, uint32_t now)
{
  int base = st->pct <= 0 ? 0 : (st->pct + 24) / 25;
  if(base > NB_SEGS) base = NB_SEGS;
  if(st->chg == NB_DONE) return NB_SEGS;
  if(nb_charging(st->chg)) {
    if(base >= NB_SEGS) return (now / 500u) % 2u ? NB_SEGS : NB_SEGS - 1;
    int steps = NB_SEGS - base + 2;          /* ... full, hold one step */
    int lit = base + (int)((now / 400u) % (uint32_t)steps);
    return lit > NB_SEGS ? NB_SEGS : lit;
  }
  if(!st->ext && st->pct <= 8 && (now / 500u) % 2u) return 0;
  return base;
}

enum { NB_C_OK, NB_C_CHARGE, NB_C_WARN, NB_C_LOW };

/* Colour class: green while charging/full, amber when low or when the
 * charger waits/faults, red when nearly empty on battery. */
static inline int nb_tone(const struct nb_status *st)
{
  if(st->chg == NB_DONE || nb_charging(st->chg)) return NB_C_CHARGE;
  if(st->ext && (st->chg == NB_WAIT || st->chg == NB_FAULT)) return NB_C_WARN;
  if(!st->ext && st->pct <= 15) return NB_C_LOW;
  if(!st->ext && st->pct <= 35) return NB_C_WARN;
  return NB_C_OK;
}

/* Short state word for the settings page ("" on battery). */
static inline const char *nb_word(int chg, bool da)
{
  switch(chg) {
  case NB_PRE: case NB_PRE2: case NB_FAST: case NB_CV: return da ? "lader" : "charging";
  case NB_DONE: return da ? "fuld" : "full";
  case NB_WAIT: return da ? "venter" : "waiting";
  case NB_FAULT: return da ? "fejl, s\xc3\xa6t i igen" : "fault, replug";
  default: return "";
  }
}
#endif
