/* NOVA framebuffer snapshot helpers. Fixed RGB565, 480x272 -> 120x68. */
#ifndef NOVA_MIRROR_H
#define NOVA_MIRROR_H
#include <stdint.h>
#include <stddef.h>
#include <stdbool.h>
#define NMIR_W 120u
#define NMIR_H 68u
#define NMIR_ROW (NMIR_W*2u)
#define NMIR_FRAME (NMIR_ROW*NMIR_H)
static bool nmir_geometry(size_t stride,size_t len,unsigned x,unsigned y)
{
  /* Only the known visible framebuffer configuration is supported. */
  return x==0 && y==0 && stride>=960u && stride<=4096u && len>=stride*272u;
}
static void nmir_sample(const uint8_t *row,uint8_t *out)
{
  for(unsigned x=0;x<NMIR_W;x++){out[2*x]=row[8*x];out[2*x+1]=row[8*x+1];}
}
static uint32_t nmir_hash(uint32_t h,const uint8_t *data,size_t n)
{ for(size_t i=0;i<n;i++)h=(h^data[i])*16777619u;return h; }
static void nmir_hex(const uint8_t *row,char *out)
{
  static const char digits[]="0123456789abcdef";
  for(unsigned i=0;i<NMIR_ROW;i++){out[2*i]=digits[row[i]>>4];out[2*i+1]=digits[row[i]&15u];}
  out[NMIR_ROW*2]=0;
}
/* RLE encodes count (1..120) followed by the two RGB565 bytes. */
static size_t nmir_rle(const uint8_t *row,char *out,size_t cap)
{
  static const char digits[]="0123456789abcdef";
  size_t used=0;
  for(unsigned x=0;x<NMIR_W;){
    unsigned n=1;while(x+n<NMIR_W && row[2*x]==row[2*(x+n)] && row[2*x+1]==row[2*(x+n)+1])n++;
    if(used+6>=cap)return 0;
    uint8_t v[3]={(uint8_t)n,row[2*x],row[2*x+1]};
    for(unsigned i=0;i<3;i++){out[used++]=digits[v[i]>>4];out[used++]=digits[v[i]&15u];}
    x+=n;
  }
  out[used]=0;return used;
}
#endif
