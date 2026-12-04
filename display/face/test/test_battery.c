/* Host test: gcc -I.. test_battery.c -o /tmp/tb && /tmp/tb */
#include <stdio.h>
#include "../nova_battery.h"

static int fails;
#define CHECK(c) do { if(!(c)) { printf("FAIL %s:%d %s\n", __FILE__, __LINE__, #c); fails++; } } while(0)

int main(void)
{
  struct nb_status s = { 7, 0, NB_OFF };
  const char *v124 = "bat_mv=3502 bat_pct=42 ext=1 chg_ma=255 key=0 presses=0 longs=0 raw_mv=3544 "
                     "current_ma=255 sense_mv=3595 chg=pre2 vbus_mv=4605 ntc_mv=736 pstat=4d89 chg_s=111\n";
  CHECK(nb_parse(v124, &s) && s.pct == 42 && s.ext == 1 && s.chg == NB_PRE2);
  CHECK(nb_parse("bat_mv=3502 bat_pct=42 ext=1 chg=pre chg_s=1", &s) && s.chg == NB_PRE);
  CHECK(nb_parse("bat_mv=4100 bat_pct=100 ext=1 chg=done", &s) && s.chg == NB_DONE && s.pct == 100);
  CHECK(nb_parse("bat_mv=4100 bat_pct=92 ext=0 chg_ma=30 key=0", &s) && s.chg == NB_OFF && !s.ext);
  CHECK(nb_parse("bat_pct=50 ext=1 chg=bogus", &s) && s.chg == NB_OFF);
  /* truncated to 127 bytes like the old reader: still pct/ext */
  char cut[128]; memcpy(cut, v124, 127); cut[127] = 0;
  CHECK(nb_parse(cut, &s) && s.pct == 42);
  s.pct = 9;
  CHECK(!nb_parse("bat_mv=1 ext=1", &s) && s.pct == 9);
  CHECK(!nb_parse("bat_pct=x ext=1", &s));
  CHECK(!nb_parse("bat_pct=101 ext=1", &s));
  CHECK(!nb_parse(NULL, &s) && s.pct == 9);
  /* chg_ma must not match chg, raw_mv must not match bat_mv-like keys */
  CHECK(nb_parse("chg_ma=5 bat_pct=10 ext=0", &s) && s.chg == NB_OFF && s.pct == 10);

  struct nb_status b = { 60, 0, NB_OFF };
  CHECK(nb_lit(&b, 0) == 3 && nb_lit(&b, 12345) == 3);
  b.pct = 1; CHECK(nb_lit(&b, 0) == 1);
  b.pct = 0; CHECK(nb_lit(&b, 0) == 0);
  b.pct = 100; CHECK(nb_lit(&b, 0) == 4);
  b.pct = 5; CHECK(nb_lit(&b, 0) == 1 && nb_lit(&b, 500) == 0);       /* blinks when nearly empty */
  b.ext = 1; b.chg = NB_FAST; b.pct = 30;                              /* base 2: 2,3,4,4 */
  CHECK(nb_lit(&b, 0) == 2 && nb_lit(&b, 400) == 3 && nb_lit(&b, 800) == 4 && nb_lit(&b, 1200) == 4 && nb_lit(&b, 1600) == 2);
  b.pct = 0; CHECK(nb_lit(&b, 0) == 0 && nb_lit(&b, 1600) == 4 && nb_lit(&b, 2400) == 0);
  b.pct = 90; CHECK(nb_lit(&b, 0) == 3 && nb_lit(&b, 500) == 4);
  b.chg = NB_DONE; CHECK(nb_lit(&b, 0) == 4 && nb_lit(&b, 500) == 4);
  b.chg = NB_WAIT; b.pct = 30; CHECK(nb_lit(&b, 0) == 2 && nb_lit(&b, 400) == 2);

  struct nb_status t = { 50, 1, NB_FAST };
  CHECK(nb_tone(&t) == NB_C_CHARGE);
  t.chg = NB_DONE; CHECK(nb_tone(&t) == NB_C_CHARGE);
  t.chg = NB_FAULT; CHECK(nb_tone(&t) == NB_C_WARN);
  t.chg = NB_OFF; t.ext = 0; CHECK(nb_tone(&t) == NB_C_OK);
  t.pct = 30; CHECK(nb_tone(&t) == NB_C_WARN);
  t.pct = 10; CHECK(nb_tone(&t) == NB_C_LOW);
  for(int i = 0; i < NB_N; i++) CHECK(nb_word(i, true) && nb_word(i, false));
  CHECK(!strcmp(nb_word(NB_FAST, true), "lader") && nb_word(NB_OFF, false)[0] == 0);
  if(fails) { printf("%d failures\n", fails); return 1; }
  printf("battery: all tests passed\n");
  return 0;
}
