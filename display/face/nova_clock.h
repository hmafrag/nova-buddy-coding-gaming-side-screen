#ifndef NOVA_CLOCK_H
#define NOVA_CLOCK_H
/* NOVA v1.0 idle clock: time, date (Danish/English) and weather from the Bridge.
 * Pure C (no LVGL) so it is host-tested. The Garmin RTC is not trusted: the Bridge
 * sends Unix time + UTC offset; the Garmin keeps counting with its uptime clock. */
#include <stdint.h>
#include <stdbool.h>
#include <stdio.h>
#include <string.h>

struct nova_civil { int year, month, day, wday, hour, min; };

/* Days since 1970-01-01 -> civil date (Howard Hinnant's algorithm). */
static inline struct nova_civil nova_civil_from(int64_t local_seconds)
{
  struct nova_civil c;
  int64_t days = local_seconds >= 0 ? local_seconds / 86400 : -((-local_seconds + 86399) / 86400);
  int64_t secs = local_seconds - days * 86400;
  c.hour = (int)(secs / 3600); c.min = (int)(secs % 3600 / 60);
  c.wday = (int)((days % 7 + 11) % 7);                 /* 1970-01-01 was a Thursday; 0 = Sunday */
  int64_t z = days + 719468, era = (z >= 0 ? z : z - 146096) / 146097;
  int64_t doe = z - era * 146097;
  int64_t yoe = (doe - doe / 1460 + doe / 36524 - doe / 146096) / 365;
  int64_t doy = doe - (365 * yoe + yoe / 4 - yoe / 100);
  int64_t mp = (5 * doy + 2) / 153;
  c.day = (int)(doy - (153 * mp + 2) / 5 + 1);
  c.month = (int)(mp < 10 ? mp + 3 : mp - 9);
  c.year = (int)(yoe + era * 400 + (c.month <= 2));
  return c;
}

static const char *const nova_wday_da[7] = {"Søndag","Mandag","Tirsdag","Onsdag","Torsdag","Fredag","Lørdag"};
static const char *const nova_wday_en[7] = {"Sunday","Monday","Tuesday","Wednesday","Thursday","Friday","Saturday"};
static const char *const nova_month_da[12] = {"januar","februar","marts","april","maj","juni","juli","august","september","oktober","november","december"};
static const char *const nova_month_en[12] = {"January","February","March","April","May","June","July","August","September","October","November","December"};

static inline void nova_clock_text(const struct nova_civil *c, char *out, size_t n)
{ snprintf(out, n, "%02d:%02d", c->hour, c->min); }
/* Two lines: weekday, then "29. november" (da) / "November 29" (en). */
static inline void nova_date_text(const struct nova_civil *c, bool da, char *wday, size_t wn, char *date, size_t dn)
{
  snprintf(wday, wn, "%s", da ? nova_wday_da[c->wday] : nova_wday_en[c->wday]);
  if(da) snprintf(date, dn, "%d. %s", c->day, nova_month_da[c->month - 1]);
  else snprintf(date, dn, "%s %d", nova_month_en[c->month - 1], c->day);
}

/* Time sync from the Bridge: "home visual clock <unix>,<offset_min>,<lang>". */
struct nova_time_sync { int64_t unix_at_sync; uint32_t uptime_ms_at_sync; int offset_min; bool da, valid; };
static inline bool nova_parse_clock(const char *s, int64_t *unix_s, int *off, int *lang)
{
  long long u; int o, l; char tail;
  if(!s || strlen(s) > 40 || sscanf(s, "%lld,%d,%d%c", &u, &o, &l, &tail) != 3) return false;
  if(u < 1700000000LL || u > 4102444800LL || o < -840 || o > 840 || (l != 0 && l != 1)) return false;
  *unix_s = u; *off = o; *lang = l; return true;
}
static inline int64_t nova_local_now(const struct nova_time_sync *t, uint32_t uptime_ms)
{ return t->unix_at_sync + (int64_t)((uptime_ms - t->uptime_ms_at_sync) / 1000u) + (int64_t)t->offset_min * 60; }

/* Weather from the Bridge: "home visual weather <kind>,<temp>,<high>,<low>".
 * kind: 1 clear, 2 partly cloudy, 3 cloudy, 4 fog, 5 rain, 6 snow, 7 thunder. */
enum { NW_NONE, NW_CLEAR, NW_PARTLY, NW_CLOUDY, NW_FOG, NW_RAIN, NW_SNOW, NW_THUNDER, NW_COUNT };
struct nova_weather { int kind, temp, high, low; uint32_t at; bool valid; };
static inline bool nova_parse_weather(const char *s, struct nova_weather *w)
{
  int k, t, h, l; char tail;
  if(!s || strlen(s) > 32 || sscanf(s, "%d,%d,%d,%d%c", &k, &t, &h, &l, &tail) != 4) return false;
  if(k < 1 || k >= NW_COUNT || t < -60 || t > 60 || h < -60 || h > 60 || l < -60 || l > 60 || l > h) return false;
  w->kind = k; w->temp = t; w->high = h; w->low = l; w->valid = true; return true;
}
/* Weather older than 3 hours is hidden rather than shown as current. */
static inline bool nova_weather_fresh(const struct nova_weather *w, uint32_t now_ms)
{ return w->valid && now_ms - w->at < 3u * 3600u * 1000u; }
#endif
