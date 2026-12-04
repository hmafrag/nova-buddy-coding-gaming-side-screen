#include <stdio.h>
#include "../nova_codestats.h"

static int fails;
#define CHECK(c, ...) do { if(!(c)) { printf("FAIL %s:%d ", __FILE__, __LINE__); printf(__VA_ARGS__); printf("\n"); fails++; } } while(0)

int main(void)
{
  struct nova_codestats c = {0};
  CHECK(nova_parse_codestats("5,3,1,0,1,134,2,80", &c), "valid");
  CHECK(c.done == 5 && c.approved == 3 && c.waiting == 1 && c.errors == 0 && c.state == NCS_WORKING &&
        c.secs == 134 && c.agent == NCS_CLAUDE && c.work_min == 80, "fields");
  const char *bad[] = {"", "1,2,3", "5,3,1,0,1,134,2,80,9", "5,3,1,0,5,0,0,0", "5,3,10,0,0,0,0,0",
                       "-1,0,0,0,0,0,0,0", "0,0,0,0,0,86400,0,0", "0,0,0,0,0,0,3,0", "0,0,0,0,0,0,0,1441",
                       "0,0,0,0,0,0,0,0x", "0, 0,0,0,0,0,0,0", "+1,0,0,0,0,0,0,0", NULL};
  for(int i = 0; i < 13; i++) CHECK(!nova_parse_codestats(bad[i], &c), "reject %s", bad[i] ? bad[i] : "NULL");

  char t[16];
  nova_duration_text(42, true, t, sizeof t);   CHECK(!strcmp(t, "0:42"), "%s", t);
  nova_duration_text(725, true, t, sizeof t);  CHECK(!strcmp(t, "12:05"), "%s", t);
  nova_duration_text(3900, true, t, sizeof t); CHECK(!strcmp(t, "1t 05m"), "%s", t);
  nova_duration_text(3900, false, t, sizeof t);CHECK(!strcmp(t, "1h 05m"), "%s", t);

  CHECK(!strcmp(nova_codestate_text(NCS_WAITING, true), "VENTER P\xc3\x85 DIG"), "da waiting");
  CHECK(!strcmp(nova_codestate_text(NCS_DONE, false), "DONE"), "en done");
  CHECK(!strcmp(nova_codestate_text(9, false), "READY"), "out of range");
  CHECK(!strcmp(nova_codestat_caption(0, true), "f\xc3\xa6rdige") && !strcmp(nova_codestat_caption(1, false), "approved"), "captions");

  struct nova_codestats w = {0, 0, 1, 0, NCS_WAITING, 10, NCS_CLAUDE, 0};
  CHECK(nova_codestats_secs(&w, 5500) == 15, "waiting timer counts");
  w.state = NCS_DONE;
  CHECK(nova_codestats_secs(&w, 5500) == 10, "done duration is fixed");

  /* Typing animation: some keys lit in every step, never all seven. */
  for(unsigned s = 0; s < 500; s++)
    {
      int lit = 0;
      for(unsigned i = 0; i < 7; i++) lit += nova_typing_key_lit(i, s);
      CHECK(lit >= 1 && lit <= 2, "step %u lit %d", s, lit);
    }
  printf(fails ? "codestats: %d FAILED\n" : "codestats: all tests passed\n", fails);
  return fails != 0;
}
