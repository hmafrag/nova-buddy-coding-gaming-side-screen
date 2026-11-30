#include <assert.h>
#include <stdio.h>

#include "../nova_agent_face.h"

int main(void)
{
  const struct nova_agent_face_style *codex;
  const struct nova_agent_face_style *claude;

  assert(nova_agent_from_source("codex") == NA_CODEX);
  assert(nova_agent_from_source("claude") == NA_CLAUDE);
  assert(nova_agent_from_source("local") == NA_LOCAL);
  assert(nova_agent_from_source("Codex") == NA_NONE);
  assert(nova_agent_from_source(NULL) == NA_NONE);

  codex = nova_agent_face_style(NA_CODEX);
  claude = nova_agent_face_style(NA_CLAUDE);
  assert(codex != NULL && claude != NULL);
  assert(nova_agent_face_style(NA_LOCAL) == NULL);
  assert(codex->color != claude->color);
  assert(codex->eye_radius < claude->eye_radius);
  assert(codex->pupil_radius < claude->pupil_radius);
  assert(codex->eye_w > claude->eye_w);
  assert(codex->mouth_curve == 0);
  assert(claude->mouth_curve > 0);

  puts("agent face styles: PASS");
  return 0;
}
