/* Host test: gcc -I.. test_tokens.c -o /tmp/tt && /tmp/tt */
#include "../nova_tokens.h"
#include <assert.h>

static int fails;
#define CHECK(c) do { if(!(c)) { printf("FAIL %s:%d %s\n", __FILE__, __LINE__, #c); fails++; } } while(0)

static void text(unsigned long k, bool da, const char *want)
{
  char b[24];
  nova_tok_text(k, da, b, sizeof b);
  if(strcmp(b, want)) { printf("FAIL text %lu -> %s (want %s)\n", k, b, want); fails++; }
}

int main(void)
{
  struct nova_tokens t;
  const char *ok = "2,19,840,3100,12400,80000,0,0,0,0,0,0,0,0,10,20,30,40,50,60,70,80,90,100,0,1,0,0,0,999999999";
  CHECK(nova_parse_tokens(ok, &t));
  CHECK(t.agent == 2 && t.hour == 19 && t.prompt == 840 && t.session == 3100 && t.today == 12400 && t.week == 80000);
  CHECK(t.hourly[8] == 10 && t.hourly[17] == 100 && t.hourly[19] == 1 && t.hourly[23] == 999999999ul);
  /* Rejected: wrong count, empty fields, signs, spaces, too many digits, bad agent/hour. */
  CHECK(!nova_parse_tokens("2,19,840", &t));
  CHECK(!nova_parse_tokens("2,19,840,3100,12400,80000,0,0,0,0,0,0,0,0,10,20,30,40,50,60,70,80,90,100,0,1,0,0,0,9,1", &t));
  CHECK(!nova_parse_tokens("2,19,,3100,12400,80000,0,0,0,0,0,0,0,0,10,20,30,40,50,60,70,80,90,100,0,1,0,0,0,9", &t));
  CHECK(!nova_parse_tokens("2,19,-1,3100,12400,80000,0,0,0,0,0,0,0,0,10,20,30,40,50,60,70,80,90,100,0,1,0,0,0,9", &t));
  CHECK(!nova_parse_tokens("2,19, 1,3100,12400,80000,0,0,0,0,0,0,0,0,10,20,30,40,50,60,70,80,90,100,0,1,0,0,0,9", &t));
  CHECK(!nova_parse_tokens("2,19,1234567890,3100,12400,80000,0,0,0,0,0,0,0,0,10,20,30,40,50,60,70,80,90,100,0,1,0,0,0,9", &t));
  CHECK(!nova_parse_tokens("3,19,1,3100,12400,80000,0,0,0,0,0,0,0,0,10,20,30,40,50,60,70,80,90,100,0,1,0,0,0,9", &t));
  CHECK(!nova_parse_tokens("2,24,1,3100,12400,80000,0,0,0,0,0,0,0,0,10,20,30,40,50,60,70,80,90,100,0,1,0,0,0,9", &t));
  CHECK(!nova_parse_tokens("2,19,1,3100,12400,80000,0,0,0,0,0,0,0,0,10,20,30,40,50,60,70,80,90,100,0,1,0,0,0,9,", &t));
  CHECK(!nova_parse_tokens(NULL, &t));
  text(0, false, "0"); text(840, false, "840k"); text(999, true, "999k");
  text(1000, false, "1.0M"); text(3149, false, "3.1M"); text(3149, true, "3,1 mio");
  text(12400, false, "12M"); text(12400, true, "12 mio"); text(999999, false, "999M");
  text(1200000, false, "1.2B"); text(1200000, true, "1,2 mia"); text(45000000, false, "45B");
  CHECK(nova_tok_bar(0, 100, 60) == 0 && nova_tok_bar(100, 100, 60) == 60 && nova_tok_bar(1, 1000, 60) == 2 && nova_tok_bar(50, 100, 60) == 30);
  CHECK(nova_tok_bar(5, 0, 60) == 0);
  /* Pixel grid: everything lands on multiples of 4, never smaller than one cell. */
  for(int l = -9; l < 300; l += 7)
    for(int w = 0; w < 90; w += 3)
      {
        int L = l, T = l + 1, W = w, H = w + 1;
        nova_pixel_snap(&L, &T, &W, &H);
        CHECK(L % 4 == 0 && T % 4 == 0 && W % 4 == 0 && H % 4 == 0 && W >= 4 && H >= 4);
        CHECK(L - l <= 2 && l - L <= 1 && W - w <= 4 && w - W <= 1);
      }
  for(int i = 0; i < 4; i++) CHECK(nova_tok_caption(i, true)[0] && nova_tok_caption(i, false)[0]);
  if(fails) { printf("%d failures\n", fails); return 1; }
  printf("tokens: all tests passed\n");
  return 0;
}
