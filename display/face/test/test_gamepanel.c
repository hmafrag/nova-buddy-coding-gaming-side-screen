/* Host test: gcc -I.. test_gamepanel.c -o /tmp/tg && /tmp/tg */
#include "../nova_gamepanel.h"

static int fails;
#define CHECK(c) do { if(!(c)) { printf("FAIL %s:%d %s\n", __FILE__, __LINE__, #c); fails++; } } while(0)

int main(void)
{
  struct nova_gameinfo g;
  CHECK(nova_parse_gameinfo("4980,160,112,78,ARC_Raiders", &g));
  CHECK(g.secs == 4980 && g.today_min == 160 && g.avg_fps == 112 && g.max_gpu == 78 && !strcmp(g.name, "ARC Raiders"));
  CHECK(nova_parse_gameinfo("0,0,-1,-1,", &g) && g.avg_fps == -1 && g.max_gpu == -1 && g.name[0] == 0);
  CHECK(nova_parse_gameinfo("10,1,60,70,Counter-Strike_2", &g) && !strcmp(g.name, "Counter-Strike 2"));
  /* Rejected: shell-unsafe characters, spaces, too long names, bad numbers, missing fields. */
  CHECK(!nova_parse_gameinfo("10,1,60,70,Tom's", &g));
  CHECK(!nova_parse_gameinfo("10,1,60,70,A&B", &g));
  CHECK(!nova_parse_gameinfo("10,1,60,70,A B", &g));
  CHECK(!nova_parse_gameinfo("10,1,60,70,ABCDEFGHIJKLMNOPQRSTUVWXYZABC", &g));
  CHECK(!nova_parse_gameinfo("10,1,-2,70,X", &g));
  CHECK(!nova_parse_gameinfo("10,1,60,151,X", &g));
  CHECK(!nova_parse_gameinfo("360000,1,60,70,X", &g));
  CHECK(!nova_parse_gameinfo("10,1441,60,70,X", &g));
  CHECK(!nova_parse_gameinfo("10,1,60,X", &g));
  CHECK(!nova_parse_gameinfo("10,,60,70,X", &g));
  CHECK(!nova_parse_gameinfo(NULL, &g));
  /* A rejected update leaves the old data untouched. */
  CHECK(!strcmp(g.name, "Counter-Strike 2"));
  char b[24];
  nova_play_text(42, true, b, sizeof b); CHECK(!strcmp(b, "0:42"));
  nova_play_text(3600 + 300, true, b, sizeof b); CHECK(!strcmp(b, "1t 05m"));
  nova_play_text(3600 + 300, false, b, sizeof b); CHECK(!strcmp(b, "1h 05m"));
  nova_minutes_text(45, true, b, sizeof b); CHECK(!strcmp(b, "45 min"));
  nova_minutes_text(160, true, b, sizeof b); CHECK(!strcmp(b, "2t 40m"));
  CHECK(!nova_play_long(7199) && nova_play_long(7200));
  struct nova_fps_hist h = {{0}, 0};
  CHECK(nova_fps_peak(&h) == 60);
  for(int i = 0; i < 50; i++) nova_fps_push(&h, i * 4);
  CHECK(h.count == NOVA_FPS_HIST && h.v[NOVA_FPS_HIST - 1] == 196 && h.v[0] == 24 && nova_fps_peak(&h) == 196);
  if(fails) { printf("%d failures\n", fails); return 1; }
  printf("gamepanel: all tests passed\n");
  return 0;
}
