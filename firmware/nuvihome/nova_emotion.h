#ifndef NOVA_EMOTION_H
#define NOVA_EMOTION_H
#include <stdint.h>
#include <string.h>
enum nova_mood_e { NM_HAPPY, NM_EXCITED, NM_PLAYFUL, NM_SAD, NM_TIRED, NM_BORED, NM_ANNOYED, NM_FOCUSED, NM_CONCERNED, NM_COUNT };
struct nova_expression { int h,w,curve,mw,lift; uint32_t color; };
static const char *const nova_mood_names[NM_COUNT]={"happy","excited","playful","sad","tired","bored","annoyed","focused","concerned"};
static const struct nova_expression nova_expressions[NM_COUNT]={
 {64,76,15,66,-2,0xf5f7fa}, {86,83,22,78,-7,0x85e7c8}, {55,83,18,70,-4,0xc8afff},
 {52,70,-13,46,3,0x91b3e8}, {12,76,2,30,3,0x9caab5}, {23,82,2,38,2,0x9caab5},
 {48,76,-14,42,0,0xff9990}, {67,72,5,40,-2,0x8dd7f1}, {69,75,-10,42,0,0xffcc88}
};
static int nova_parse_mood(const char *s) { for(int i=0;i<NM_COUNT;i++) if(strcmp(s,nova_mood_names[i])==0) return i; return -1; }
/* Local ambient behavior, deterministic cycle, no autonomous speech or synthetic events. */
static int nova_local_mood(uint32_t elapsed) {
 if(elapsed<120000u) return elapsed%24000u>=21000u?NM_PLAYFUL:NM_HAPPY;
 if(elapsed<300000u) return elapsed%30000u>=27000u?NM_HAPPY:NM_BORED;
 return elapsed%45000u>=42000u?NM_HAPPY:NM_TIRED;
}
#endif
