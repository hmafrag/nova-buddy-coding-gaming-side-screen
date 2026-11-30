#ifndef NOVA_AGENT_FACE_H
#define NOVA_AGENT_FACE_H

#include <stdint.h>
#include <string.h>

/* Agent identity is deliberately separate from NOVA's emotional state.
 * The agent selects a visual language; success, warning, error, sleep and
 * speech still select the expression and animation. */
enum nova_agent_e
{
  NA_NONE = 0,
  NA_CODEX,
  NA_CLAUDE,
  NA_LOCAL
};

struct nova_agent_face_style
{
  uint32_t color;
  uint8_t eye_w;
  uint8_t eye_h;
  uint8_t eye_radius;
  uint8_t pupil_w;
  uint8_t pupil_h;
  uint8_t pupil_radius;
  uint8_t mouth_w;
  int8_t mouth_curve;
  uint8_t brow_w;
};

static const struct nova_agent_face_style nova_codex_face =
{
  0x85d9b1u, 86, 56, 10, 20, 30, 3, 54, 0, 62
};

static const struct nova_agent_face_style nova_claude_face =
{
  0xe1ad87u, 70, 76, 36, 26, 26, 13, 60, 13, 46
};

/* v0.9.8: gaming is a face of its own: warm ember, wide determined eyes. */
static const struct nova_agent_face_style nova_gaming_face =
{
  0xffb078u, 86, 50, 22, 24, 24, 12, 34, 0, 66
};

static inline int nova_agent_from_source(const char *source)
{
  if (!source)
    return NA_NONE;

  if (strcmp(source, "codex") == 0)
    return NA_CODEX;

  if (strcmp(source, "claude") == 0)
    return NA_CLAUDE;

  if (strcmp(source, "local") == 0)
    return NA_LOCAL;

  return NA_NONE;
}

static inline const struct nova_agent_face_style *
nova_agent_face_style(int agent)
{
  if (agent == NA_CODEX)
    return &nova_codex_face;

  if (agent == NA_CLAUDE)
    return &nova_claude_face;

  return NULL;
}

#endif
