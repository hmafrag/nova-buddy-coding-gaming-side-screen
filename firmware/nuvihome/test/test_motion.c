#include <stdio.h>
#include <stdlib.h>
#include <math.h>
#include "../nova_motion.h"

static int fails;
#define CHECK(c, ...) do { if(!(c)) { printf("FAIL %s:%d ", __FILE__, __LINE__); printf(__VA_ARGS__); printf("\n"); fails++; } } while(0)

int main(void)
{
  /* Spring 12 -> 76 (closed eye to open): overshoot and settle time. */
  struct nova_spring s; nova_spring_set(&s, 12);
  int peak = 12, settled = -1;
  for(int f = 1; f <= 60; f++)
    {
      int v = nova_spring_step(&s, 76, 1);
      if(v > peak) peak = v;
      if(settled < 0 && v == 76 && s.v == 0) settled = f;
    }
  double over = (peak - 76) * 100.0 / (76 - 12);
  printf("spring: peak %d overshoot %.1f%% settled after %d frames (%d ms)\n", peak, over, settled, settled * 40);
  CHECK(over >= 5.0 && over <= 18.0, "overshoot %.1f", over);
  CHECK(settled > 0 && settled <= 20, "settle %d", settled);
  /* Negative values (mouth curve) and stalled frames stay bounded. */
  nova_spring_set(&s, 18);
  for(int f = 0; f < 40; f++) { int v = nova_spring_step(&s, -14, 9); CHECK(v >= -22 && v <= 18, "bounded %d", v); }
  CHECK(nova_spring_step(&s, -14, 1) == -14, "negative target");
  /* Reactions: neutral at start and end, within screen limits throughout. */
  for(int k = NR_JUMP; k < NR_COUNT; k++)
    {
      unsigned len = nova_reaction_length(k);
      struct nova_pose a = nova_reaction_pose(k, 0, 100), z = nova_reaction_pose(k, len, 100);
      CHECK(a.dx == 0 && a.dy == 0 && a.sx == 100 && a.sy == 100, "start %d", k);
      CHECK(z.dx == 0 && z.dy == 0 && z.sx == 100 && z.sy == 100, "end %d", k);
      int mindy = 0, maxdx = 0;
      for(unsigned t = 0; t <= len; t += 10)
        {
          struct nova_pose p = nova_reaction_pose(k, t, 100);
          CHECK(p.dy >= -32 && p.dy <= 12 && abs(p.dx) <= 14 && p.sx >= 80 && p.sx <= 120 && p.sy >= 60 && p.sy <= 120, "range k=%d t=%u", k, t);
          if(p.dy < mindy) mindy = p.dy;
          if(abs(p.dx) > maxdx) maxdx = abs(p.dx);
        }
      printf("reaction %d: %u ms, min dy %d, max |dx| %d\n", k, len, mindy, maxdx);
      struct nova_pose half = nova_reaction_pose(k, len / 3, 50), full = nova_reaction_pose(k, len / 3, 100);
      CHECK(abs(half.dy) <= abs(full.dy) && abs(half.dx) <= abs(full.dx), "reduced motion k=%d", k);
      struct nova_pose off = nova_reaction_pose(k, len / 3, 0);
      CHECK(off.dx == 0 && off.dy == 0 && off.sy == 100, "motion off k=%d", k);
    }
  CHECK(nova_reaction_pose(NR_JUMP, 300, 100).dy < -20, "jump goes up");
  CHECK(nova_reaction_pose(NR_JUMP, 560, 100).sy < 90, "landing squash");
  /* Hand pops in with overshoot and disappears. */
  CHECK(nova_hand_scale(0) == 0 && nova_hand_scale(160) == 112 && nova_hand_scale(500) == 100 && nova_hand_scale(1100) == 0, "hand");
  /* Gestures: every one ends invisible, OK has the ring, NO wags within 7 px. */
  for(int g = NG_STOP; g < NG_COUNT; g++)
    {
      unsigned len = nova_gesture_length(g);
      struct nova_hand_shape s = nova_gesture_shape(g, len);
      CHECK(len >= 1000u && s.scale == 0, "gesture %d ends", g);
      for(uint32_t t = 0; t < len; t += 20)
        {
          s = nova_gesture_shape(g, t);
          CHECK(s.scale >= 0 && s.scale <= 112 && s.wag >= -7 && s.wag <= 7, "gesture %d t=%u", g, t);
          for(int f = 0; f < 4; f++) CHECK(s.finger[f] >= 8 && s.finger[f] <= 38, "finger");
        }
    }
  CHECK(nova_gesture_shape(NG_OK, 500).ring && !nova_gesture_shape(NG_STOP, 500).ring, "ok ring");
  CHECK(nova_gesture_shape(NG_WAIT, 500).finger[0] > nova_gesture_shape(NG_WAIT, 500).finger[1], "wait points");
  /* Heart eyes beat and disappear at the end. */
  int hmax = 0;
  for(uint32_t t = 0; t <= 2600; t += 10) { int h = nova_heart_size(t, 2600); if(h > hmax) hmax = h; CHECK(h >= 0 && h <= 118, "heart %u", t); }
  CHECK(hmax >= 110 && nova_heart_size(2600, 2600) == 0 && nova_heart_size(0, 2600) == 0, "heart beat %d", hmax);
  /* Dance stays bounded and returns to rest. */
  for(uint32_t t = 0; t <= 3600; t += 10)
    { struct nova_pose p = nova_reaction_pose(NR_DANCE, t, 100); CHECK(abs(p.dx) <= 14 && p.dy <= 0 && p.dy >= -10 && p.sy >= 94 && p.sx <= 104, "dance %u", t); }
  { struct nova_pose p = nova_reaction_pose(NR_DANCE, 3600, 100); CHECK(p.dx == 0 && p.dy == 0, "dance end"); }
  { struct nova_pose p = nova_reaction_pose(NR_DANCE, 1200, 100); CHECK(p.dx != 0 || p.dy != 0, "dance moves"); }
  /* FPS drop: steady 144 -> no drop; 144 -> 60 drop once; cooldown; low games never "drop". */
  {
    struct nova_fps_watch w = {0, 0, false}; uint32_t t = 1000; int drops = 0;
    for(int i = 0; i < 20; i++, t += 1000) drops += nova_fps_sample(&w, 144, t);
    CHECK(drops == 0, "steady fps dropped");
    CHECK(nova_fps_sample(&w, 60, t), "144->60 must be a drop"); t += 1000;
    CHECK(!nova_fps_sample(&w, 50, t), "cooldown"); t += 1000;
    struct nova_fps_watch lw = {0, 0, false}; drops = 0;
    for(int i = 0; i < 20; i++, t += 1000) drops += nova_fps_sample(&lw, i % 2 ? 45 : 30, t);
    CHECK(drops == 0, "low-fps game flagged");
    CHECK(!nova_fps_sample(&lw, 0, t), "no reading");
  }
  /* Confetti: golden-angle table matches cos/sin(i*2.39996) and stays on screen. */
  for(unsigned i = 0; i < 16; i++)
    {
      int x0, y0; nova_confetti(i, 1599, &x0, &y0);
      double a = i * 2.39996323;
      int cx = (int)(1024 * cos(a)), sy = (int)(1024 * sin(a));
      int x1, y1; nova_confetti(i, 0, &x1, &y1);
      CHECK(abs((x1 - 240) * 1024 / 14 - cx) <= 80 && abs((y1 - 86) * 1024 * 2 / 14 - sy) <= 160, "angle %u", i);
      CHECK(x0 >= 0 && x0 <= 480 && y0 >= 0 && y0 <= 199, "confetti %u on screen (%d,%d)", i, x0, y0);
    }
  { int x, y; CHECK(!nova_confetti(3, 1600, &x, &y), "confetti ends"); }
  for(uint32_t t = 0; t < 2600; t += 10) { int dy; unsigned o = nova_sweat(t, &dy); CHECK(dy >= 0 && dy <= 77 && o <= 255, "sweat"); }
  /* Zzz stays within 34 px and fades in and out. */
  for(uint32_t t = 0; t < 5000; t += 20)
    for(unsigned i = 0; i < 3; i++) { int dy; unsigned o; nova_zzz(t, i, &dy, &o); CHECK(dy <= 0 && dy >= -34 && o <= 255, "zzz"); }
  printf(fails ? "FAILED %d\n" : "ALL PASS\n", fails);
  return fails != 0;
}
