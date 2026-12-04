/* Host test: gcc -I.. test_idlepanel.c -o /tmp/ti && /tmp/ti */
#include "../nova_idlepanel.h"

static int fails;
#define CHECK(c) do { if(!(c)) { printf("FAIL %s:%d %s\n", __FILE__, __LINE__, #c); fails++; } } while(0)

int main(void)
{
  struct nova_daysum d = {1, 2, 3, 4};
  CHECK(nova_parse_daysum("5,80,31700,160", &d));
  CHECK(d.done == 5 && d.work_min == 80 && d.tok_k == 31700ul && d.play_min == 160);
  CHECK(nova_parse_daysum("0,0,0,0", &d) && d.done == 0 && d.tok_k == 0);
  CHECK(nova_parse_daysum("9999,1440,999999999,1440", &d));
  CHECK(!nova_parse_daysum("10000,0,0,0", &d));
  CHECK(!nova_parse_daysum("0,1441,0,0", &d));
  CHECK(!nova_parse_daysum("0,0,1000000000,0", &d));
  CHECK(!nova_parse_daysum("0,0,0,1441", &d));
  CHECK(!nova_parse_daysum("0,0,0", &d));
  CHECK(!nova_parse_daysum("0,0,0,0,0", &d));
  CHECK(!nova_parse_daysum("0,-1,0,0", &d));
  CHECK(!nova_parse_daysum("0,,0,0", &d));
  CHECK(!nova_parse_daysum("0,0,0,0,", &d));
  CHECK(!nova_parse_daysum(NULL, &d));
  CHECK(d.done == 9999);   /* failed parses leave the data alone */
  for(int i = 0; i < 4; i++) CHECK(nova_daysum_caption(i, true)[0] && nova_daysum_caption(i, false)[0]);
  if(fails) { printf("%d failures\n", fails); return 1; }
  printf("idlepanel: all tests passed\n");
  return 0;
}
