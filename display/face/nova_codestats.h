#ifndef NOVA_CODESTATS_H
#define NOVA_CODESTATS_H
/* NOVA v1.1 coding statistics (sent by the Bridge in coding mode):
 *   home visual codestats D,A,P,E,S,T,G,W
 *   D  jobs finished today          A  approvals/answers you gave today
 *   P  agents waiting for you now   E  failed jobs today
 *   S  live state: 0 ready, 1 working, 2 waiting for you, 3 done, 4 failed
 *   T  seconds in that state (for "done": how long the job took)
 *   G  agent: 0 none, 1 Codex, 2 Claude     W  minutes worked today
 * Pure C (no LVGL) so it is host-tested. */
#include <stdbool.h>
#include <stdio.h>
#include <string.h>

enum { NCS_READY, NCS_WORKING, NCS_WAITING, NCS_DONE, NCS_ERROR, NCS_COUNT };
enum { NCS_NONE, NCS_CODEX, NCS_CLAUDE };

struct nova_codestats { int done, approved, waiting, errors, state, secs, agent, work_min; };

static inline bool nova_parse_codestats(const char *s, struct nova_codestats *c)
{
  int v[8]; char tail;
  if(!s || strlen(s) > 64 || strchr(s, ' ') || strchr(s, '+') || strchr(s, '-')) return false;
  if(sscanf(s, "%d,%d,%d,%d,%d,%d,%d,%d%c", &v[0], &v[1], &v[2], &v[3], &v[4], &v[5], &v[6], &v[7], &tail) != 8)
    return false;
  if(v[0] > 9999 || v[1] > 9999 || v[2] > 9 || v[3] > 9999 || v[4] >= NCS_COUNT ||
     v[5] > 86399 || v[6] > NCS_CLAUDE || v[7] > 1440)
    return false;
  c->done = v[0]; c->approved = v[1]; c->waiting = v[2]; c->errors = v[3];
  c->state = v[4]; c->secs = v[5]; c->agent = v[6]; c->work_min = v[7];
  return true;
}

/* "0:42", "12:05" under an hour; "1t 05m" (da) / "1h 05m" (en) above. */
static inline void nova_duration_text(int secs, bool da, char *out, size_t n)
{
  if(secs < 0) secs = 0;
  if(secs < 3600) snprintf(out, n, "%d:%02d", secs / 60, secs % 60);
  else snprintf(out, n, "%d%s %02dm", secs / 3600, da ? "t" : "h", secs % 3600 / 60);
}

/* Upper-case state words; the Danish font has Æ Ø Å. */
static inline const char *nova_codestate_text(int state, bool da)
{
  static const char *const dk[NCS_COUNT] = {"KLAR", "ARBEJDER", "VENTER P\xc3\x85 DIG", "F\xc3\x86RDIG", "FEJL"};
  static const char *const en[NCS_COUNT] = {"READY", "WORKING", "NEEDS YOU", "DONE", "FAILED"};
  if(state < 0 || state >= NCS_COUNT) state = NCS_READY;
  return da ? dk[state] : en[state];
}

/* Counter captions, in display order: done, approved, waiting, errors. */
static inline const char *nova_codestat_caption(int i, bool da)
{
  static const char *const dk[4] = {"f\xc3\xa6rdige", "godkendt", "venter", "fejl"};
  static const char *const en[4] = {"done", "approved", "waiting", "errors"};
  if(i < 0 || i > 3) return "";
  return da ? dk[i] : en[i];
}

/* Colours: state dot / text and the four counter dots. */
static inline unsigned nova_codestate_color(int state)
{
  static const unsigned c[NCS_COUNT] = {0x9caab5u, 0x8dd7f1u, 0xf4d477u, 0x85e7c8u, 0xff8a80u};
  return (state >= 0 && state < NCS_COUNT) ? c[state] : c[0];
}
static inline unsigned nova_codestat_color(int i)
{
  static const unsigned c[4] = {0x85e7c8u, 0x8dd7f1u, 0xf4d477u, 0xff8a80u};
  return (i >= 0 && i < 4) ? c[i] : 0x9caab5u;
}

/* The live timer keeps counting between Bridge updates (working / waiting). */
static inline int nova_codestats_secs(const struct nova_codestats *c, unsigned elapsed_ms)
{
  int s = c->secs;
  if(c->state == NCS_WORKING || c->state == NCS_WAITING) s += (int)(elapsed_ms / 1000u);
  return s > 86399 ? 86399 : s;
}

/* Typing keys while an agent works: key i is lit in step t (deterministic). */
static inline bool nova_typing_key_lit(unsigned i, unsigned step)
{
  unsigned h = step * 2654435761u;
  h ^= h >> 15;
  return (h % 7u) == i || ((h >> 8) % 7u) == i;   /* one or two keys per step */
}
#endif
