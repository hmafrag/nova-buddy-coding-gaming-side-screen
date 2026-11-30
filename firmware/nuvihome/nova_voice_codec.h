#ifndef NOVA_VOICE_CODEC_H
#define NOVA_VOICE_CODEC_H
#include <stdint.h>
struct nova_decoder { int predictor, index; };
static inline int16_t nova_decode(struct nova_decoder *d, unsigned c)
{
  static const int steps[89]={7,8,9,10,11,12,13,14,16,17,19,21,23,25,28,31,34,37,41,45,50,55,60,66,73,80,88,97,107,118,130,143,157,173,190,209,230,253,279,307,337,371,408,449,494,544,598,658,724,796,876,963,1060,1166,1282,1411,1552,1707,1878,2066,2272,2499,2749,3024,3327,3660,4026,4428,4871,5358,5894,6484,7132,7845,8630,9493,10442,11487,12635,13899,15289,16818,18500,20350,22385,24623,27086,29794,32767};
  static const int adj[8]={-1,-1,-1,-1,2,4,6,8};
  int s=steps[d->index], v=s>>3;
  if(c&4) v+=s;
  if(c&2) v+=s>>1;
  if(c&1) v+=s>>2;
  d->predictor+=(c&8)?-v:v;
  if(d->predictor>32767) d->predictor=32767;
  if(d->predictor< -32768) d->predictor=-32768;
  d->index+=adj[c&7];
  if(d->index<0) d->index=0;
  if(d->index>88) d->index=88;
  return (int16_t)d->predictor;
}
struct nova_taps { unsigned count; uint32_t first, last; };
static inline unsigned nova_tap(struct nova_taps *t,uint32_t now)
{
  if(!t->count || now-t->first>=10000u || now-t->last>=10000u)
    { t->count=0; t->first=now; }
  t->last=now;
  return ++t->count;
}
#endif
