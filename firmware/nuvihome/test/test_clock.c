#include <stdio.h>
#include <stdlib.h>
#include <time.h>
#include "../nova_clock.h"

static int fails;
#define CHECK(c, ...) do { if(!(c)) { printf("FAIL %s:%d ", __FILE__, __LINE__); printf(__VA_ARGS__); printf("\n"); fails++; } } while(0)

int main(void)
{
  /* Civil conversion matches gmtime for 60 years of timestamps (every ~13 h). */
  for(int64_t s = 0; s < 4102444800LL; s += 46811)
    {
      time_t t = (time_t)s; struct tm g; gmtime_r(&t, &g);
      struct nova_civil c = nova_civil_from(s);
      if(c.year != g.tm_year + 1900 || c.month != g.tm_mon + 1 || c.day != g.tm_mday || c.wday != g.tm_wday || c.hour != g.tm_hour || c.min != g.tm_min)
        { CHECK(0, "civil %lld", (long long)s); break; }
    }
  /* 2026-11-29 22:31 local (UTC+1) is a Sunday. */
  struct nova_time_sync ts = {1795987860LL, 5000u, 60, true, true};   /* 21:31 UTC */
  struct nova_civil c = nova_civil_from(nova_local_now(&ts, 5000u));
  char clk[8], wd[16], dt[24];
  nova_clock_text(&c, clk, sizeof clk);
  nova_date_text(&c, true, wd, sizeof wd, dt, sizeof dt);
  printf("da: %s | %s | %s\n", clk, wd, dt);
  CHECK(!strcmp(clk, "22:31") && !strcmp(wd, "Søndag") && !strcmp(dt, "29. november"), "danish date");
  nova_date_text(&c, false, wd, sizeof wd, dt, sizeof dt);
  CHECK(!strcmp(wd, "Sunday") && !strcmp(dt, "November 29"), "english date");
  /* The clock keeps running from the uptime counter between syncs, across midnight. */
  c = nova_civil_from(nova_local_now(&ts, 5000u + 30u * 60u * 1000u));
  nova_clock_text(&c, clk, sizeof clk); nova_date_text(&c, true, wd, sizeof wd, dt, sizeof dt);
  CHECK(!strcmp(clk, "23:01"), "runs %s", clk);
  c = nova_civil_from(nova_local_now(&ts, 5000u + 90u * 60u * 1000u));
  nova_date_text(&c, true, wd, sizeof wd, dt, sizeof dt);
  CHECK(!strcmp(wd, "Mandag") && !strcmp(dt, "30. november"), "midnight %s %s", wd, dt);
  /* uptime wrap (49.7 days) still counts forward */
  struct nova_time_sync wrap = {1795901460LL, 0xFFFFF000u, 0, false, true};
  CHECK(nova_local_now(&wrap, 0x00001000u) == 1795901460LL + 8, "uptime wrap");
  /* Parsing rejects nonsense and accepts the Bridge format. */
  int64_t u; int o, l;
  CHECK(nova_parse_clock("1795901460,60,1", &u, &o, &l) && u == 1795901460LL && o == 60 && l == 1, "parse ok");
  CHECK(!nova_parse_clock("1795901460,60,1x", &u, &o, &l) && !nova_parse_clock("12,60,1", &u, &o, &l) && !nova_parse_clock("1795901460,900,1", &u, &o, &l) && !nova_parse_clock("1795901460,60,2", &u, &o, &l) && !nova_parse_clock("", &u, &o, &l), "parse rejects");
  struct nova_weather w = {0};
  CHECK(nova_parse_weather("5,7,9,3", &w) && w.kind == NW_RAIN && w.temp == 7 && w.high == 9 && w.low == 3, "weather ok");
  CHECK(nova_parse_weather("1,-12,-4,-15", &w) && w.temp == -12, "frost");
  struct nova_weather bad = {0};
  CHECK(!nova_parse_weather("9,7,9,3", &bad) && !nova_parse_weather("5,7,3,9", &bad) && !nova_parse_weather("5,99,9,3", &bad) && !nova_parse_weather("5,7,9", &bad) && !bad.valid, "weather rejects");
  w.at = 1000u;
  CHECK(nova_weather_fresh(&w, 1000u + 2u * 3600u * 1000u) && !nova_weather_fresh(&w, 1000u + 4u * 3600u * 1000u), "fresh");
  printf(fails ? "FAILED %d\n" : "ALL PASS\n", fails);
  return fails != 0;
}
