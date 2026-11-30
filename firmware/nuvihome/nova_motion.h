#ifndef NOVA_MOTION_H
#define NOVA_MOTION_H
/* NOVA v0.9.8 motion: critically-tuned springs and short reaction timelines.
 * Pure integer code (no LVGL, no floats) so it is host-tested and cheap on the
 * ARM926: a spring step is two multiplies; a reaction is a small table lookup. */
#include <stdint.h>
#include <stdbool.h>

/* Spring: position in 1/16 px. Per 40 ms frame: v += k*(t-x); v *= d; x += v.
 * k = 51/256 and d = 158/256 match omega ~11 rad/s, zeta ~0.55: about 10-13 %
 * overshoot and settled in ~0.5 s, the "weight" the design mockups use. */
struct nova_spring { int32_t x, v; };
#define NOVA_SPRING_K 51
#define NOVA_SPRING_D 158
static inline void nova_spring_set(struct nova_spring *s, int value)
{ s->x = (int32_t)value * 16; s->v = 0; }
static inline int nova_spring_step(struct nova_spring *s, int target, unsigned steps)
{
  int32_t t = (int32_t)target * 16;
  if(steps > 4u) steps = 4u;               /* a stalled frame must not explode */
  for(unsigned i = 0; i < steps; i++)
    {
      s->v += ((t - s->x) * NOVA_SPRING_K) / 256;
      s->v = (s->v * NOVA_SPRING_D) / 256;
      s->x += s->v;
      if(s->v > -3 && s->v < 3 && s->x - t > -4 && s->x - t < 4) { s->x = t; s->v = 0; }
    }
  return (int)((s->x >= 0 ? s->x + 8 : s->x - 8) / 16);
}

/* Reactions: keyframed offsets layered on top of the current face. */
enum { NR_NONE, NR_JUMP, NR_SHAKE, NR_STOP, NR_WINCE, NR_LOVE, NR_DANCE, NR_COUNT };
struct nova_pose { int dx, dy, sx, sy; };   /* px, px, % width, % height */
struct nova_key { uint16_t t; int8_t dx, dy; uint8_t sx, sy; };

/* Success: anticipation squash, stretched take-off, squash on landing, settle. */
static const struct nova_key nova_jump_keys[] = {
  {0,0,0,100,100},{140,0,7,111,85},{300,0,-26,93,112},{430,0,-30,97,104},
  {560,0,3,113,83},{680,0,-5,97,105},{800,0,1,102,98},{960,0,0,100,100}};
/* Error: head shake that loses energy each swing. */
static const struct nova_key nova_shake_keys[] = {
  {0,0,0,100,100},{70,12,0,100,96},{160,-10,0,100,96},{250,8,0,100,97},
  {340,-6,0,100,98},{430,4,0,100,99},{520,-2,0,100,100},{680,0,0,100,100}};
/* Tap to stop: an acknowledging nod while the hand shows "stop". */
static const struct nova_key nova_stop_keys[] = {
  {0,0,0,100,100},{140,0,9,104,90},{320,0,-3,99,103},{520,0,0,100,100},{1100,0,0,100,100}};
/* FPS drop: a quick flinch and squint. */
static const struct nova_key nova_wince_keys[] = {
  {0,0,0,100,100},{60,-7,3,104,70},{150,6,1,103,72},{240,-4,0,102,76},
  {360,2,0,101,88},{560,0,0,100,100}};

/* Love: a gentle float while the heart eyes beat. */
static const struct nova_key nova_love_keys[] = {
  {0,0,0,100,100},{400,0,-5,100,100},{1300,0,-2,100,100},{2200,0,-5,100,100},{2600,0,0,100,100}};
/* Dance: only the length; the sway is procedural (nova_reaction_pose). */
static const struct nova_key nova_dance_keys[] = {{0,0,0,100,100},{3600,0,0,100,100}};

static inline const struct nova_key *nova_reaction_keys(int kind, unsigned *n)
{
  switch(kind)
    {
      case NR_LOVE:  *n = sizeof nova_love_keys / sizeof nova_love_keys[0];  return nova_love_keys;
      case NR_DANCE: *n = sizeof nova_dance_keys / sizeof nova_dance_keys[0]; return nova_dance_keys;
      case NR_JUMP:  *n = sizeof nova_jump_keys / sizeof nova_jump_keys[0];  return nova_jump_keys;
      case NR_SHAKE: *n = sizeof nova_shake_keys / sizeof nova_shake_keys[0]; return nova_shake_keys;
      case NR_STOP:  *n = sizeof nova_stop_keys / sizeof nova_stop_keys[0];  return nova_stop_keys;
      case NR_WINCE: *n = sizeof nova_wince_keys / sizeof nova_wince_keys[0]; return nova_wince_keys;
    }
  *n = 0; return 0;
}
static inline unsigned nova_reaction_length(int kind)
{ unsigned n; const struct nova_key *k = nova_reaction_keys(kind, &n); return n ? k[n-1].t : 0u; }

/* Smoothstep between keyframes (in 1/1024): no sudden velocity changes. */
static inline int nova_mix(int a, int b, int f) { return a + ((b - a) * f + (b >= a ? 512 : -512)) / 1024; }
static inline struct nova_pose nova_reaction_pose(int kind, uint32_t elapsed, unsigned amount)
{
  struct nova_pose p = {0, 0, 100, 100};
  unsigned n; const struct nova_key *k = nova_reaction_keys(kind, &n);
  if(!n || elapsed >= k[n-1].t || amount == 0u) return p;
  if(kind == NR_DANCE)
    {
      /* Sway left/right every 900 ms, bounce twice per sway, squash at the bottom. */
      int env = elapsed < 300u ? (int)(elapsed * 1024u / 300u) : elapsed + 300u > k[n-1].t ? (int)((k[n-1].t - elapsed) * 1024u / 300u) : 1024;
      uint32_t a = elapsed % 900u, b = elapsed % 450u;
      int sway = a < 450u ? (int)(a * 2048u / 450u) - 1024 : 1024 - (int)((a - 450u) * 2048u / 450u);
      int up = b < 225u ? (int)(b * 1024u / 225u) : 1024 - (int)((b - 225u) * 1024u / 225u);
      p.dx = 14 * sway / 1024 * env / 1024;
      p.dy = -(10 * up / 1024) * env / 1024;
      p.sy = 100 - (6 * (1024 - up) / 1024) * env / 1024;
      p.sx = 100 + (4 * (1024 - up) / 1024) * env / 1024;
      if(amount < 100u) { p.dx = p.dx * (int)amount / 100; p.dy = p.dy * (int)amount / 100; }
      return p;
    }
  unsigned i = 1; while(i < n - 1 && elapsed >= k[i].t) i++;
  int span = k[i].t - k[i-1].t, at = (int)elapsed - k[i-1].t;
  int f = span > 0 ? at * 1024 / span : 1024;
  f = f * f / 1024 * (3072 - 2 * f) / 1024;          /* smoothstep */
  p.dx = nova_mix(k[i-1].dx, k[i].dx, f);
  p.dy = nova_mix(k[i-1].dy, k[i].dy, f);
  p.sx = nova_mix(k[i-1].sx, k[i].sx, f);
  p.sy = nova_mix(k[i-1].sy, k[i].sy, f);
  if(amount < 100u)
    { p.dx = p.dx * (int)amount / 100; p.dy = p.dy * (int)amount / 100;
      p.sx = 100 + (p.sx - 100) * (int)amount / 100; p.sy = 100 + (p.sy - 100) * (int)amount / 100; }
  return p;
}

/* Hand gestures: pop in with overshoot, hold, shrink away. Scale in %. */
enum { NG_NONE, NG_STOP, NG_WAIT, NG_NO, NG_OK, NG_COUNT };
static inline unsigned nova_gesture_length(int g)
{
  switch(g) { case NG_STOP: return 1060u; case NG_WAIT: return 1800u; case NG_NO: return 1700u; case NG_OK: return 1800u; }
  return 0u;
}
static inline int nova_gesture_scale(uint32_t e, unsigned len)
{
  if(e >= len) return 0;
  if(e < 160u) return (int)(e * 112u / 160u);
  if(e < 280u) return 112 - (int)((e - 160u) * 12u / 120u);
  if(e + 240u < len) return 100;
  return (int)((len - e) * 100u / 240u);
}
static inline int nova_hand_scale(uint32_t elapsed) { return nova_gesture_scale(elapsed, 1060u); }
/* Finger heights (index..pinky) before scaling; OK curls the index into a ring. */
struct nova_hand_shape { int scale, wag, finger[4]; bool ring, thumb_side; };
static inline struct nova_hand_shape nova_gesture_shape(int g, uint32_t e)
{
  struct nova_hand_shape s = {0, 0, {0, 0, 0, 0}, false, true};
  static const int up[4] = {30, 35, 32, 25}, point[4] = {38, 10, 9, 8}, ok[4] = {8, 35, 32, 25};
  const int *f = g == NG_OK ? ok : (g == NG_WAIT || g == NG_NO) ? point : up;
  s.scale = nova_gesture_scale(e, nova_gesture_length(g));
  for(int i = 0; i < 4; i++) s.finger[i] = f[i];
  s.ring = g == NG_OK; s.thumb_side = g != NG_OK;
  if(g == NG_NO) { uint32_t p = e % 400u; s.wag = p < 200u ? (int)(p * 14u / 200u) - 7 : 7 - (int)((p - 200u) * 14u / 200u); }
  return s;
}

/* Love: heart eyes that beat "lub-dub" once a second (size in %). */
static inline int nova_heart_size(uint32_t e, unsigned len)
{
  int pop = e < 250u ? (int)(e * 100u / 250u) : e + 250u > len ? (e >= len ? 0 : (int)((len - e) * 100u / 250u)) : 100;
  uint32_t p = e % 1000u; int beat;
  if(p < 120u) beat = 100 + (int)(p * 18u / 120u);
  else if(p < 240u) beat = 118 - (int)((p - 120u) * 22u / 120u);
  else if(p < 360u) beat = 96 + (int)((p - 240u) * 14u / 120u);
  else if(p < 520u) beat = 110 - (int)((p - 360u) * 10u / 160u);
  else beat = 100;
  return beat * pop / 100;
}

/* Arena (gaming). FPS-drop detector fed about once a second with the frame
 * rate the Bridge reports. A drop is a fall of at least 35 % below the recent
 * average while that average is 60 FPS or more; 8 s cooldown. */
struct nova_fps_watch { int32_t avg16; uint32_t last_drop; bool primed; };
static inline bool nova_fps_sample(struct nova_fps_watch *w, int fps, uint32_t now)
{
  if(fps <= 0) return false;
  if(!w->primed) { w->avg16 = fps * 16; w->primed = true; return false; }
  int avg = (int)(w->avg16 / 16);
  bool drop = avg >= 60 && fps * 100 < avg * 65 && (w->last_drop == 0 || now - w->last_drop >= 8000u);
  if(drop) w->last_drop = now ? now : 1u;
  w->avg16 += (fps * 16 - w->avg16) / 6;
  return drop;
}
/* Victory confetti: golden-angle spiral bursting from the face, falling with
 * gravity and fading (1.6 s). Returns false once the piece is gone. */
static inline bool nova_confetti(unsigned i, uint32_t e, int *x, int *y)
{
  static const int16_t c[16] = {1024,-755,90,623,-1008,864,-266,-472,962,-947,434,306,-886,1000,-589,-132};
  static const int16_t s[16] = {0,692,-1020,813,-178,-550,989,-909,351,391,-927,977,-513,-220,838,-1016};
  if(e >= 1600u) return false;
  int r = 14 + (int)(e * 120u / 1600u);
  *x = 240 + c[i & 15] * r / 1024;
  *y = 86 + s[i & 15] * r / 2 / 1024 + (int)(e * e / 80000u);
  return true;
}
/* Sweat drop while the GPU runs hot: slides down from the brow, 1.3 s loop. */
static inline unsigned nova_sweat(uint32_t t, int *dy)
{
  uint32_t p = t % 1300u;
  *dy = (int)(p * p / 22000u);
  return p < 160u ? p * 255u / 160u : p > 1000u ? (1300u - p) * 255u / 300u : 255u;
}

/* Zzz while asleep: three letters rising and fading, staggered by 800 ms. */
static inline void nova_zzz(uint32_t t, unsigned i, int *dy, unsigned *opa)
{
  uint32_t p = (t + i * 800u) % 2400u;
  *dy = -(int)(p * 34u / 2400u);
  *opa = p < 300u ? p * 255u / 300u : p > 1800u ? (2400u - p) * 255u / 600u : 255u;
}
#endif
