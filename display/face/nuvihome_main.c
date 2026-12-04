/****************************************************************************
 * apps/examples/nuvihome/nuvihome_main.c
 *
 * SPDX-License-Identifier: Apache-2.0
 *
 * nuvi52 home screen: a status bar plus big tiles that open "apps" which
 * live inside this one LVGL program (Paint, Widgets demo, Touch test,
 * System info).  A Home button on LVGL's top layer returns from any app;
 * the app's screen is deleted on the way back (and with it any timers that
 * were tied to it).
 ****************************************************************************/

#include <nuttx/config.h>

#include <malloc.h>
#include <sys/stat.h>
#include <stdlib.h>
#include <dirent.h>
#include <nuttx/input/touchscreen.h>
#include <sys/ioctl.h>
#include <math.h>
#include <errno.h>
#include <fcntl.h>
#include <stdio.h>
#include <string.h>
#include <strings.h>
#include <time.h>
#include <unistd.h>
#include <sys/utsname.h>
#include <sys/boardctl.h>
#include <pthread.h>
#include <nuttx/fs/ioctl.h>
#include <nuttx/video/fb.h>

#include <lvgl/lvgl.h>
#ifdef CONFIG_EXAMPLES_NUVIGPS
#  include "nuvigps.h"
#  include "globe.h"
#endif
#include <lvgl/demos/lv_demos.h>
#include <lvgl/src/libs/tjpgd/tjpgd.h>
#include <lvgl/src/draw/lv_image_decoder_private.h>

#define SCR_W     480
#define SCR_H     272
#define BAR_H     32
#define PAINT_TB  40                    /* paint toolbar height */
#define CANVAS_H  (SCR_H - PAINT_TB)

static lv_obj_t *g_home;                /* home screen (kept alive) */
static lv_obj_t *g_homebtn;             /* top-layer "back to home" button */
static lv_obj_t *g_clock;               /* status bar uptime label */

#define PCMIOC_SETRATE  _AUDIOIOC(0x70)
#define PCMIOC_SETVOL   _AUDIOIOC(0x71)
#define PCMIOC_DRAIN    _AUDIOIOC(0x72)

static void snd_click(void);
static bool power_read(int *pct, int *ext, unsigned long *presses,
                       unsigned long *longs, int *mv);
static void snd_melody(void);
static void snd_setvol(int v);
static int g_volume_init = 50;          /* from the settings file */
static volatile bool g_home_running;      /* one launcher instance */
static char g_home_req[32];                /* tile requested by a 2nd "home X" */
static volatile bool g_playing;          /* WAV player owns the audio */
static int g_volume = 50;

/****************************************************************************
 * Helpers
 ****************************************************************************/

static uint32_t uptime_s(void)
{
  struct timespec ts;

  clock_gettime(CLOCK_MONOTONIC, &ts);
  return (uint32_t)ts.tv_sec;
}

static void delete_timer_cb(lv_event_t *e)
{
  lv_timer_delete((lv_timer_t *)lv_event_get_user_data(e));
}

/* Create a timer whose lifetime is bound to obj. */

static lv_timer_t *owned_timer(lv_obj_t *obj, lv_timer_cb_t cb,
                               uint32_t period, void *user)
{
  lv_timer_t *t = lv_timer_create(cb, period, user);

  lv_obj_add_event_cb(obj, delete_timer_cb, LV_EVENT_DELETE, t);
  return t;
}

/* New, empty, non-scrolling app screen; shows the Home button. */

static lv_obj_t *app_screen(lv_color_t bg)
{
  lv_obj_t *scr = lv_obj_create(NULL);

  lv_obj_remove_flag(scr, LV_OBJ_FLAG_SCROLLABLE);
  lv_obj_set_style_bg_color(scr, bg, 0);
  lv_screen_load(scr);
  lv_obj_remove_flag(g_homebtn, LV_OBJ_FLAG_HIDDEN);
  lv_obj_move_foreground(g_homebtn);
  return scr;
}

static void go_home_cb(lv_event_t *e)
{
  lv_obj_add_flag(g_homebtn, LV_OBJ_FLAG_HIDDEN);
  lv_screen_load_anim(g_home, LV_SCR_LOAD_ANIM_NONE, 0, 0, true);
}

/****************************************************************************
 * Paint
 ****************************************************************************/

static uint16_t g_canvas_buf[SCR_W * CANVAS_H] __attribute__((aligned(4)));
static lv_obj_t *g_canvas;
static uint16_t g_pen = 0xffff;
static int g_lastx = -1;
static int g_lasty = -1;

static void stamp(int cx, int cy)
{
  for (int y = cy - 3; y <= cy + 3; y++)
    {
      if (y < 0 || y >= CANVAS_H)
        {
          continue;
        }

      for (int x = cx - 3; x <= cx + 3; x++)
        {
          if (x >= 0 && x < SCR_W && (x - cx) * (x - cx) +
              (y - cy) * (y - cy) <= 10)
            {
              g_canvas_buf[y * SCR_W + x] = g_pen;
            }
        }
    }
}

static void paint_line(int x0, int y0, int x1, int y1)
{
  int dx = x1 > x0 ? x1 - x0 : x0 - x1;
  int dy = y1 > y0 ? y1 - y0 : y0 - y1;
  int n = dx > dy ? dx : dy;

  if (n == 0)
    {
      stamp(x0, y0);
      return;
    }

  for (int i = 0; i <= n; i++)
    {
      stamp(x0 + (x1 - x0) * i / n, y0 + (y1 - y0) * i / n);
    }
}

static void canvas_cb(lv_event_t *e)
{
  lv_event_code_t code = lv_event_get_code(e);
  lv_point_t p;

  if (code == LV_EVENT_RELEASED || code == LV_EVENT_PRESS_LOST)
    {
      g_lastx = -1;
      return;
    }

  lv_indev_get_point(lv_indev_active(), &p);
  p.y -= PAINT_TB;

  if (g_lastx < 0)
    {
      paint_line(p.x, p.y, p.x, p.y);
    }
  else
    {
      paint_line(g_lastx, g_lasty, p.x, p.y);
    }

  g_lastx = p.x;
  g_lasty = p.y;
  lv_obj_invalidate(g_canvas);
}

static void swatch_cb(lv_event_t *e)
{
  g_pen = (uint16_t)(uintptr_t)lv_event_get_user_data(e);
}

static void clear_cb(lv_event_t *e)
{
  memset(g_canvas_buf, 0, sizeof(g_canvas_buf));
  lv_obj_invalidate(g_canvas);
}

static void open_paint(void)
{
  static const uint16_t colors[] =
  {
    0xffff, 0xf800, 0xfd20, 0xffe0, 0x07e0, 0x07ff, 0x001f, 0xf81f
  };

  lv_obj_t *scr = app_screen(lv_color_black());

  memset(g_canvas_buf, 0, sizeof(g_canvas_buf));
  g_canvas = lv_canvas_create(scr);
  lv_canvas_set_buffer(g_canvas, g_canvas_buf, SCR_W, CANVAS_H,
                       LV_COLOR_FORMAT_RGB565);
  lv_obj_set_pos(g_canvas, 0, PAINT_TB);
  lv_obj_add_flag(g_canvas, LV_OBJ_FLAG_CLICKABLE);
  lv_obj_add_event_cb(g_canvas, canvas_cb, LV_EVENT_PRESSED, NULL);
  lv_obj_add_event_cb(g_canvas, canvas_cb, LV_EVENT_PRESSING, NULL);
  lv_obj_add_event_cb(g_canvas, canvas_cb, LV_EVENT_RELEASED, NULL);
  lv_obj_add_event_cb(g_canvas, canvas_cb, LV_EVENT_PRESS_LOST, NULL);

  for (int i = 0; i < 8; i++)
    {
      lv_obj_t *sw = lv_button_create(scr);

      lv_obj_set_size(sw, 36, 32);
      lv_obj_set_pos(sw, 4 + i * 40, 4);
      lv_obj_set_style_bg_color(sw, lv_color_make((colors[i] >> 11) << 3,
                                ((colors[i] >> 5) & 0x3f) << 2,
                                (colors[i] & 0x1f) << 3), 0);
      lv_obj_set_style_radius(sw, 4, 0);
      lv_obj_add_event_cb(sw, swatch_cb, LV_EVENT_CLICKED,
                          (void *)(uintptr_t)colors[i]);
    }

  lv_obj_t *clr = lv_button_create(scr);
  lv_obj_set_size(clr, 70, 32);
  lv_obj_set_pos(clr, 330, 4);
  lv_obj_add_event_cb(clr, clear_cb, LV_EVENT_CLICKED, NULL);
  lv_obj_t *l = lv_label_create(clr);
  lv_label_set_text(l, LV_SYMBOL_TRASH " Clear");
  lv_obj_center(l);
}

/****************************************************************************
 * Touch test
 ****************************************************************************/

struct touchtest_s
{
  lv_obj_t *hline;
  lv_obj_t *vline;
  lv_obj_t *label;
  uint32_t  events;
  uint32_t  presses;
};

static struct touchtest_s g_tt;

static void touch_area_cb(lv_event_t *e)
{
  lv_event_code_t code = lv_event_get_code(e);
  lv_point_t p;

  lv_indev_get_point(lv_indev_active(), &p);

  if (code == LV_EVENT_PRESSED)
    {
      g_tt.presses++;
    }

  g_tt.events++;
  lv_obj_set_pos(g_tt.hline, 0, p.y);
  lv_obj_set_pos(g_tt.vline, p.x, 0);
  lv_label_set_text_fmt(g_tt.label, "x %3d  y %3d   %s\npresses %lu  samples %lu",
                        (int)p.x, (int)p.y,
                        code == LV_EVENT_RELEASED ? "up" : "DOWN",
                        (unsigned long)g_tt.presses,
                        (unsigned long)g_tt.events);
}

static void open_touchtest(void)
{
  lv_obj_t *scr = app_screen(lv_color_hex(0x102030));

  memset(&g_tt, 0, sizeof(g_tt));
  lv_obj_add_flag(scr, LV_OBJ_FLAG_CLICKABLE);
  lv_obj_add_event_cb(scr, touch_area_cb, LV_EVENT_PRESSED, NULL);
  lv_obj_add_event_cb(scr, touch_area_cb, LV_EVENT_PRESSING, NULL);
  lv_obj_add_event_cb(scr, touch_area_cb, LV_EVENT_RELEASED, NULL);

  g_tt.hline = lv_obj_create(scr);
  lv_obj_set_size(g_tt.hline, SCR_W, 1);
  g_tt.vline = lv_obj_create(scr);
  lv_obj_set_size(g_tt.vline, 1, SCR_H);

  lv_obj_t *lines[2] = { g_tt.hline, g_tt.vline };
  for (int i = 0; i < 2; i++)
    {
      lv_obj_set_style_border_width(lines[i], 0, 0);
      lv_obj_set_style_radius(lines[i], 0, 0);
      lv_obj_set_style_bg_color(lines[i], lv_palette_main(LV_PALETTE_RED), 0);
      lv_obj_remove_flag(lines[i], LV_OBJ_FLAG_CLICKABLE);
      lv_obj_set_pos(lines[i], -10, -10);
    }

  g_tt.label = lv_label_create(scr);
  lv_obj_set_style_text_color(g_tt.label, lv_color_white(), 0);
  lv_obj_set_style_text_font(g_tt.label, &lv_font_montserrat_20, 0);
  lv_label_set_text(g_tt.label, "Touch anywhere\n(finger or stylus)");
  lv_obj_align(g_tt.label, LV_ALIGN_BOTTOM_LEFT, 10, -10);
}

/****************************************************************************
 * Settings on the microSD card (/mnt/sd/nuvi52.cfg), plain text:
 *   brightness N
 *   calib a b c d e f
 ****************************************************************************/

#define SETTINGS_FILE "/mnt/sd/nuvi52.cfg"

static void settings_save(void)
{
  int32_t cal[6];
  char buf[8] = { 0 };
  FILE *f;
  int fd;

  fd = open("/dev/backlight", O_RDONLY);
  if (fd >= 0)
    {
      read(fd, buf, sizeof(buf) - 1);
      close(fd);
    }

  f = fopen(SETTINGS_FILE, "w");
  if (f == NULL)
    {
      return;                                /* no card: not persisted */
    }

  fprintf(f, "brightness %d\n", atoi(buf));
  fprintf(f, "volume %d\n", g_volume_init);
  fd = open("/dev/input0", O_RDONLY);
  if (fd >= 0)
    {
      if (ioctl(fd, TSIOC_GETCALIB, (unsigned long)cal) >= 0)
        {
          fprintf(f, "calib %ld %ld %ld %ld %ld %ld\n", (long)cal[0],
                  (long)cal[1], (long)cal[2], (long)cal[3], (long)cal[4],
                  (long)cal[5]);
        }

      close(fd);
    }

  fclose(f);
}

static void settings_load(void)
{
  char line[128];
  FILE *f = fopen(SETTINGS_FILE, "r");

  if (f == NULL)
    {
      return;
    }

  while (fgets(line, sizeof(line), f) != NULL)
    {
      long c[6];
      int v;

      if (sscanf(line, "volume %d", &v) == 1)
        {
          g_volume_init = v;
        }
      else if (sscanf(line, "brightness %d", &v) == 1)
        {
          int fd = open("/dev/backlight", O_WRONLY);

          if (fd >= 0)
            {
              char b[8];

              write(fd, b, snprintf(b, sizeof(b), "%d", v));
              close(fd);
            }
        }
      else if (sscanf(line, "calib %ld %ld %ld %ld %ld %ld", &c[0], &c[1],
                      &c[2], &c[3], &c[4], &c[5]) == 6)
        {
          int32_t cal[6];
          int fd = open("/dev/input0", O_RDONLY);

          for (int i = 0; i < 6; i++)
            {
              cal[i] = (int32_t)c[i];
            }

          if (fd >= 0)
            {
              ioctl(fd, TSIOC_SETCALIB, (unsigned long)cal);
              close(fd);
            }
        }
    }

  fclose(f);
  printf("home: settings loaded from " SETTINGS_FILE "\n");
}

/****************************************************************************
 * Touch calibration
 *
 * Five targets.  The driver's current (screen-space) output for each tap is
 * averaged, a least-squares affine correction screen -> screen is fitted and
 * composed with the driver's matrix (raw ADC -> screen, >> 16), and the
 * result is installed with TSIOC_SETCALIB.  It is also printed to the
 * console so it can be made the built-in default.
 ****************************************************************************/

#define CAL_N 5

static const int16_t g_cal_tx[CAL_N] = { 40, 440, 440,  40, 240 };
static const int16_t g_cal_ty[CAL_N] = { 40,  40, 232, 232, 136 };

struct calib_s
{
  lv_obj_t *scr;
  lv_obj_t *target;
  lv_obj_t *label;
  int       step;
  int       nsamp;
  int32_t   sx;
  int32_t   sy;
  double    mx[CAL_N];
  double    my[CAL_N];
};

static struct calib_s g_cb;

static void calib_show_target(void)
{
  lv_obj_set_pos(g_cb.target, g_cal_tx[g_cb.step] - 20,
                 g_cal_ty[g_cb.step] - 20);
  lv_label_set_text_fmt(g_cb.label,
                        "Tap and hold the centre of the target\n"
                        "with the stylus, then lift.   (%d of %d)",
                        g_cb.step + 1, CAL_N);
}

/* Solve the 3x3 normal equations for v = A*x + B*y + C. */

static bool fit3(const double *x, const double *y, const int16_t *v,
                 double out[3])
{
  double m[3][3] = { { 0 } };
  double r[3] = { 0 };

  for (int i = 0; i < CAL_N; i++)
    {
      double row[3] = { x[i], y[i], 1.0 };

      for (int j = 0; j < 3; j++)
        {
          for (int k = 0; k < 3; k++)
            {
              m[j][k] += row[j] * row[k];
            }

          r[j] += row[j] * v[i];
        }
    }

  double d = m[0][0] * (m[1][1] * m[2][2] - m[1][2] * m[2][1]) -
             m[0][1] * (m[1][0] * m[2][2] - m[1][2] * m[2][0]) +
             m[0][2] * (m[1][0] * m[2][1] - m[1][1] * m[2][0]);

  if (d > -1e-9 && d < 1e-9)
    {
      return false;
    }

  for (int c = 0; c < 3; c++)
    {
      double t[3][3];

      memcpy(t, m, sizeof(t));
      for (int j = 0; j < 3; j++)
        {
          t[j][c] = r[j];
        }

      out[c] = (t[0][0] * (t[1][1] * t[2][2] - t[1][2] * t[2][1]) -
                t[0][1] * (t[1][0] * t[2][2] - t[1][2] * t[2][0]) +
                t[0][2] * (t[1][0] * t[2][1] - t[1][1] * t[2][0])) / d;
    }

  return true;
}

static void calib_finish(void)
{
  double cx[3];
  double cy[3];
  int32_t old[6];
  int32_t nw[6];
  double err = 0;
  int fd;

  lv_obj_add_flag(g_cb.target, LV_OBJ_FLAG_HIDDEN);
  lv_obj_remove_flag(g_cb.scr, LV_OBJ_FLAG_CLICKABLE);
  lv_obj_remove_flag(g_homebtn, LV_OBJ_FLAG_HIDDEN);

  if (!fit3(g_cb.mx, g_cb.my, g_cal_tx, cx) ||
      !fit3(g_cb.mx, g_cb.my, g_cal_ty, cy) ||
      cx[0] < 0.5 || cx[0] > 2.0 || cy[1] < 0.5 || cy[1] > 2.0)
    {
      lv_label_set_text(g_cb.label, "Calibration failed (taps too far off).\n"
                                    "Press Home and try again.");
      return;
    }

  for (int i = 0; i < CAL_N; i++)
    {
      double ex = cx[0] * g_cb.mx[i] + cx[1] * g_cb.my[i] + cx[2] - g_cal_tx[i];
      double ey = cy[0] * g_cb.mx[i] + cy[1] * g_cb.my[i] + cy[2] - g_cal_ty[i];

      err += ex * ex + ey * ey;
    }

  err = sqrt(err / CAL_N);

  fd = open("/dev/input0", O_RDONLY | O_NONBLOCK);
  if (fd < 0 || ioctl(fd, TSIOC_GETCALIB, (unsigned long)old) < 0)
    {
      lv_label_set_text(g_cb.label, "Cannot read the driver calibration.");
      if (fd >= 0)
        {
          close(fd);
        }

      return;
    }

  nw[0] = (int32_t)lround(cx[0] * old[0] + cx[1] * old[3]);
  nw[1] = (int32_t)lround(cx[0] * old[1] + cx[1] * old[4]);
  nw[2] = (int32_t)lround(cx[0] * old[2] + cx[1] * old[5] + cx[2] * 65536.0);
  nw[3] = (int32_t)lround(cy[0] * old[0] + cy[1] * old[3]);
  nw[4] = (int32_t)lround(cy[0] * old[1] + cy[1] * old[4]);
  nw[5] = (int32_t)lround(cy[0] * old[2] + cy[1] * old[5] + cy[2] * 65536.0);

  ioctl(fd, TSIOC_SETCALIB, (unsigned long)nw);
  close(fd);
  settings_save();

  printf("home: calib %ld, %ld, %ld, %ld, %ld, %ld  (fit error %d px)\n",
         (long)nw[0], (long)nw[1], (long)nw[2], (long)nw[3], (long)nw[4],
         (long)nw[5], (int)(err + 0.5));

  lv_label_set_text_fmt(g_cb.label,
                        LV_SYMBOL_OK " Calibrated (fit error %d.%d px).\n"
                        "Saved to the SD card; press Home, then try Touch test.",
                        (int)err, (int)(err * 10) % 10);
}

static void calib_cb(lv_event_t *e)
{
  lv_event_code_t code = lv_event_get_code(e);
  lv_point_t p;

  if (g_cb.step >= CAL_N)
    {
      return;
    }

  if (code == LV_EVENT_PRESSED)
    {
      g_cb.nsamp = 0;
      g_cb.sx = g_cb.sy = 0;
      lv_obj_set_style_border_color(g_cb.target,
                                    lv_palette_main(LV_PALETTE_YELLOW), 0);
      return;
    }

  if (code == LV_EVENT_PRESSING)
    {
      lv_indev_get_point(lv_indev_active(), &p);
      g_cb.nsamp++;
      if (g_cb.nsamp > 3)                       /* skip landing samples */
        {
          g_cb.sx += p.x;
          g_cb.sy += p.y;
        }

      return;
    }

  /* RELEASED */

  lv_obj_set_style_border_color(g_cb.target, lv_color_white(), 0);
  if (g_cb.nsamp < 6)
    {
      lv_label_set_text(g_cb.label, "Hold a little longer, then lift.");
      return;
    }

  g_cb.mx[g_cb.step] = (double)g_cb.sx / (g_cb.nsamp - 3);
  g_cb.my[g_cb.step] = (double)g_cb.sy / (g_cb.nsamp - 3);
  g_cb.step++;

  if (g_cb.step < CAL_N)
    {
      calib_show_target();
    }
  else
    {
      calib_finish();
    }
}

static void open_calibrate(void)
{
  memset(&g_cb, 0, sizeof(g_cb));
  g_cb.scr = app_screen(lv_color_black());
  lv_obj_add_flag(g_homebtn, LV_OBJ_FLAG_HIDDEN);   /* no stray taps */

  lv_obj_add_flag(g_cb.scr, LV_OBJ_FLAG_CLICKABLE);
  lv_obj_add_event_cb(g_cb.scr, calib_cb, LV_EVENT_PRESSED, NULL);
  lv_obj_add_event_cb(g_cb.scr, calib_cb, LV_EVENT_PRESSING, NULL);
  lv_obj_add_event_cb(g_cb.scr, calib_cb, LV_EVENT_RELEASED, NULL);

  /* Target: ring with a cross */

  g_cb.target = lv_obj_create(g_cb.scr);
  lv_obj_set_size(g_cb.target, 41, 41);
  lv_obj_set_style_radius(g_cb.target, LV_RADIUS_CIRCLE, 0);
  lv_obj_set_style_bg_opa(g_cb.target, LV_OPA_TRANSP, 0);
  lv_obj_set_style_border_color(g_cb.target, lv_color_white(), 0);
  lv_obj_set_style_border_width(g_cb.target, 2, 0);
  lv_obj_set_style_pad_all(g_cb.target, 0, 0);
  lv_obj_remove_flag(g_cb.target, LV_OBJ_FLAG_CLICKABLE);
  lv_obj_remove_flag(g_cb.target, LV_OBJ_FLAG_SCROLLABLE);

  for (int i = 0; i < 2; i++)
    {
      lv_obj_t *l = lv_obj_create(g_cb.target);

      lv_obj_set_size(l, i ? 1 : 41, i ? 41 : 1);
      lv_obj_set_style_border_width(l, 0, 0);
      lv_obj_set_style_radius(l, 0, 0);
      lv_obj_set_style_bg_color(l, lv_palette_main(LV_PALETTE_RED), 0);
      lv_obj_remove_flag(l, LV_OBJ_FLAG_CLICKABLE);
      lv_obj_center(l);
    }

  g_cb.label = lv_label_create(g_cb.scr);
  lv_obj_set_style_text_color(g_cb.label, lv_color_white(), 0);
  lv_obj_set_style_text_font(g_cb.label, &lv_font_montserrat_16, 0);
  lv_obj_set_style_text_align(g_cb.label, LV_TEXT_ALIGN_CENTER, 0);
  lv_obj_align(g_cb.label, LV_ALIGN_CENTER, 0, 50);

  calib_show_target();
}

/****************************************************************************
 * Files: read-only browser for the GARMIN volume (/mnt/garmin)
 ****************************************************************************/

#define FILES_ROOT   "/mnt"
#define FILES_MAX    200
#define FILES_NAMELEN 64
#define VIEW_MAX     6144

struct fentry_s
{
  char     name[FILES_NAMELEN];
  bool     dir;
  uint32_t size;
};

struct files_s
{
  lv_obj_t *scr;
  lv_obj_t *title;
  lv_obj_t *list;
  lv_obj_t *viewer;
  lv_obj_t *pic;                     /* picture viewer (full screen) */
  lv_obj_t *pic_img;
  lv_obj_t *pic_lbl;
  int       pic_idx;
  bool      pic_swiped;
  char      path[256];
  int       n;
  struct fentry_s e[FILES_MAX];
};

static struct files_s *g_fl;

static int fentry_cmp(const void *a, const void *b)
{
  const struct fentry_s *x = a;
  const struct fentry_s *y = b;

  if (x->dir != y->dir)
    {
      return x->dir ? -1 : 1;
    }

  return strcasecmp(x->name, y->name);
}

static void files_fill(void);

static void files_size_str(char *buf, size_t len, uint32_t size)
{
  if (size >= 1024 * 1024)
    {
      snprintf(buf, len, "%lu.%lu MB", (unsigned long)(size >> 20),
               (unsigned long)((size >> 10) % 1024 * 10 / 1024));
    }
  else if (size >= 1024)
    {
      snprintf(buf, len, "%lu KB", (unsigned long)(size >> 10));
    }
  else
    {
      snprintf(buf, len, "%lu B", (unsigned long)size);
    }
}

static bool files_is_text(const char *name)
{
  static const char *ext[] =
  {
    ".txt", ".xml", ".inf", ".ver", ".ini", ".gpx", ".csv", ".htm", ".html",
    ".log", ".cfg", ".json", ".md"
  };

  const char *dot = strrchr(name, '.');

  for (int i = 0; dot && i < (int)(sizeof(ext) / sizeof(ext[0])); i++)
    {
      if (strcasecmp(dot, ext[i]) == 0)
        {
          return true;
        }
    }

  return false;
}

static bool files_is_image(const char *name)
{
  static const char *ext[] =
  {
    ".png", ".bmp", ".jpg", ".jpeg"
  };

  const char *dot = strrchr(name, '.');

  for (int i = 0; dot && i < (int)(sizeof(ext) / sizeof(ext[0])); i++)
    {
      if (strcasecmp(dot, ext[i]) == 0)
        {
          return true;
        }
    }

  return false;
}

/* Never delete an object while it is still dispatching its own event. */

static void viewer_close_cb(lv_event_t *e)
{
  if (g_fl->viewer)
    {
      lv_obj_delete_async(g_fl->viewer);
      g_fl->viewer = NULL;
    }
}

/* ---- picture viewer ----------------------------------------------------- */

#define PIC_MAX_PIXELS  (1024 * 1024)        /* decoded ARGB8888 = 4 MB max */

static char g_pic_src[340];

/* JPEGs (camera photos are many megapixels) are decoded here with TJpgDec's
 * 1/2..1/8 descaling straight to RGB565, so a 12 MP photo needs < 1 MB.
 */

static lv_image_dsc_t g_jpg_dsc;
static uint16_t *g_jpg_buf;

struct jpg_dev_s
{
  int       fd;
  uint16_t *dst;
  uint32_t  w;
  uint32_t  h;
};

static size_t jpg_in(JDEC *jd, uint8_t *buf, size_t n)
{
  struct jpg_dev_s *d = jd->device;

  if (buf != NULL)
    {
      ssize_t r = read(d->fd, buf, n);
      return r > 0 ? (size_t)r : 0;
    }

  return lseek(d->fd, n, SEEK_CUR) >= 0 ? n : 0;
}

static int jpg_out(JDEC *jd, void *bitmap, JRECT *r)
{
  struct jpg_dev_s *d = jd->device;
  const uint8_t *p = bitmap;

  for (uint32_t y = r->top; y <= r->bottom; y++)
    {
      for (uint32_t x = r->left; x <= r->right; x++, p += 3)
        {
          if (x < d->w && y < d->h)
            {
              d->dst[y * d->w + x] = ((p[0] & 0xf8) << 8) |
                                     ((p[1] & 0xfc) << 3) | (p[2] >> 3);
            }
        }
    }

  return 1;
}

static void jpg_free(void)
{
  if (g_jpg_buf != NULL)
    {
      lv_image_cache_drop(&g_jpg_dsc);
      free(g_jpg_buf);
      g_jpg_buf = NULL;
    }
}

/* Returns 0 and fills g_jpg_dsc, or a negative value; ow, oh = original size. */

static int jpg_load(const char *path, uint32_t *ow, uint32_t *oh)
{
  struct jpg_dev_s dev;
  JDEC jd;
  void *work;
  uint8_t sc = 0;
  int ret = -1;

  dev.fd = open(path, O_RDONLY);
  if (dev.fd < 0)
    {
      return -1;
    }

  JRESULT rc = JDR_MEM1;

  work = malloc(16384);
  if (work != NULL)
    {
      rc = jd_prepare(&jd, jpg_in, work, 16384, &dev);
    }

  if (rc != JDR_OK)
    {
      printf("home: jpeg prepare %s: error %d\n", path, (int)rc);
    }
  else
    {
      *ow = jd.width;
      *oh = jd.height;
      while (sc < 3 && ((jd.width >> sc) > 2 * SCR_W ||
                        (jd.height >> sc) > 2 * SCR_H))
        {
          sc++;
        }

      dev.w = (jd.width + (1u << sc) - 1) >> sc;
      dev.h = (jd.height + (1u << sc) - 1) >> sc;
      g_jpg_buf = calloc(dev.w * dev.h, 2);
      dev.dst = g_jpg_buf;
      rc = g_jpg_buf != NULL ? jd_decomp(&jd, jpg_out, sc) : JDR_MEM1;
      printf("home: jpeg %ux%u scale 1/%d -> %lux%lu: %d\n", jd.width,
             jd.height, 1 << sc, (unsigned long)dev.w, (unsigned long)dev.h,
             (int)rc);
      if (rc == JDR_OK)
        {
          memset(&g_jpg_dsc, 0, sizeof(g_jpg_dsc));
          g_jpg_dsc.header.magic  = LV_IMAGE_HEADER_MAGIC;
          g_jpg_dsc.header.cf     = LV_COLOR_FORMAT_RGB565;
          g_jpg_dsc.header.w      = dev.w;
          g_jpg_dsc.header.h      = dev.h;
          g_jpg_dsc.header.stride = dev.w * 2;
          g_jpg_dsc.data_size     = dev.w * dev.h * 2;
          g_jpg_dsc.data          = (const uint8_t *)g_jpg_buf;
          ret = 0;
        }
      else
        {
          jpg_free();
        }
    }

  free(work);
  close(dev.fd);
  return ret;
}

static bool files_is_jpeg(const char *name)
{
  const char *dot = strrchr(name, '.');

  return dot != NULL && (strcasecmp(dot, ".jpg") == 0 ||
                         strcasecmp(dot, ".jpeg") == 0);
}

static void pic_show(int idx)
{
  lv_image_header_t hdr;
  const void *src = g_pic_src;
  uint32_t ow = 0;
  uint32_t oh = 0;
  int count = 0;
  int pos = 0;

  for (int i = 0; i < g_fl->n; i++)
    {
      if (!g_fl->e[i].dir && files_is_image(g_fl->e[i].name))
        {
          count++;
          if (i == idx)
            {
              pos = count;
            }
        }
    }

  g_fl->pic_idx = idx;
  lv_image_set_src(g_fl->pic_img, NULL);
  jpg_free();

  if (files_is_jpeg(g_fl->e[idx].name))
    {
      snprintf(g_pic_src, sizeof(g_pic_src), "%s/%s", g_fl->path,
               g_fl->e[idx].name);
      if (jpg_load(g_pic_src, &ow, &oh) < 0)
        {
          lv_label_set_text_fmt(g_fl->pic_lbl,
                                "%s   %d/%d   cannot decode (progressive?)",
                                g_fl->e[idx].name, pos, count);
          return;
        }

      hdr = g_jpg_dsc.header;
      src = &g_jpg_dsc;
    }
  else
    {
      snprintf(g_pic_src, sizeof(g_pic_src), "A:%s/%s", g_fl->path,
               g_fl->e[idx].name);
      uint32_t t0 = lv_tick_get();
      lv_result_t info_ok = lv_image_decoder_get_info(g_pic_src, &hdr);
      printf("home: info %s: %lu ms\n", g_pic_src,
             (unsigned long)lv_tick_elaps(t0));
      if (info_ok != LV_RESULT_OK ||
          hdr.w == 0 || hdr.h == 0)
        {
          lv_label_set_text_fmt(g_fl->pic_lbl, "%s   %d/%d   cannot decode",
                                g_fl->e[idx].name, pos, count);
          return;
        }

      if ((uint32_t)hdr.w * hdr.h > PIC_MAX_PIXELS)
        {
          lv_label_set_text_fmt(g_fl->pic_lbl,
                                "%s   %d/%d   %dx%d too large",
                                g_fl->e[idx].name, pos, count, hdr.w, hdr.h);
          return;
        }

      /* Decode once into our own RAM copy: displaying the file path made
       * LVGL re-read and re-decode it from the card on redraws (slow and
       * laggy from the microSD).
       */

      lv_image_decoder_dsc_t dd;

      t0 = lv_tick_get();
      lv_result_t open_ok = lv_image_decoder_open(&dd, g_pic_src, NULL);
      printf("home: decode %lu ms\n", (unsigned long)lv_tick_elaps(t0));
      if (open_ok != LV_RESULT_OK || dd.decoded == NULL)
        {
          lv_label_set_text_fmt(g_fl->pic_lbl, "%s   %d/%d   cannot decode",
                                g_fl->e[idx].name, pos, count);
          return;
        }

      g_jpg_buf = malloc(dd.decoded->data_size);
      if (g_jpg_buf != NULL)
        {
          memcpy(g_jpg_buf, dd.decoded->data, dd.decoded->data_size);
          memset(&g_jpg_dsc, 0, sizeof(g_jpg_dsc));
          g_jpg_dsc.header    = dd.decoded->header;
          g_jpg_dsc.data_size = dd.decoded->data_size;
          g_jpg_dsc.data      = (const uint8_t *)g_jpg_buf;
        }

      lv_image_decoder_close(&dd);
      lv_image_cache_drop(g_pic_src);
      if (g_jpg_buf == NULL)
        {
          lv_label_set_text_fmt(g_fl->pic_lbl, "%s   %d/%d   out of memory",
                                g_fl->e[idx].name, pos, count);
          return;
        }

      ow = hdr.w;
      oh = hdr.h;
      hdr = g_jpg_dsc.header;
      src = &g_jpg_dsc;
    }

  /* Fit to the screen; small pictures are enlarged by a whole factor
   * (max 4x) so icons stay crisp.
   */

  uint32_t sx = (uint32_t)SCR_W * 256 / hdr.w;
  uint32_t sy = (uint32_t)SCR_H * 256 / hdr.h;
  uint32_t scale = sx < sy ? sx : sy;

  if (scale > 256)
    {
      scale = (scale / 256) * 256;
      if (scale > 4 * 256)
        {
          scale = 4 * 256;
        }
    }

  lv_image_set_src(g_fl->pic_img, src);
  lv_image_set_pivot(g_fl->pic_img, 0, 0);
  lv_image_set_scale(g_fl->pic_img, scale);
  lv_obj_set_pos(g_fl->pic_img,
                 ((int32_t)SCR_W - (int32_t)(hdr.w * scale / 256)) / 2,
                 ((int32_t)SCR_H - (int32_t)(hdr.h * scale / 256)) / 2);

  lv_label_set_text_fmt(g_fl->pic_lbl, "%s   %d/%d   %lux%lu",
                        g_fl->e[idx].name, pos, count, (unsigned long)ow,
                        (unsigned long)oh);
}

static void pic_step(int dir)
{
  for (int k = 1; k <= g_fl->n; k++)
    {
      int i = ((g_fl->pic_idx + dir * k) % g_fl->n + g_fl->n) % g_fl->n;

      if (!g_fl->e[i].dir && files_is_image(g_fl->e[i].name))
        {
          pic_show(i);
          return;
        }
    }
}

static void pic_close(void)
{
  if (g_fl->pic != NULL)
    {
      lv_image_set_src(g_fl->pic_img, NULL);
      jpg_free();
      lv_obj_delete_async(g_fl->pic);
      g_fl->pic = NULL;
    }
}

static void pic_event_cb(lv_event_t *e)
{
  lv_event_code_t code = lv_event_get_code(e);

  if (code == LV_EVENT_PRESSED)
    {
      g_fl->pic_swiped = false;
    }
  else if (code == LV_EVENT_GESTURE)
    {
      lv_dir_t d = lv_indev_get_gesture_dir(lv_indev_active());

      if (d == LV_DIR_LEFT || d == LV_DIR_RIGHT)
        {
          g_fl->pic_swiped = true;
          lv_indev_wait_release(lv_indev_active());
          pic_step(d == LV_DIR_LEFT ? 1 : -1);
        }
    }
  else if (code == LV_EVENT_CLICKED && !g_fl->pic_swiped)
    {
      lv_point_t p;

      lv_indev_get_point(lv_indev_active(), &p);
      if (p.x < SCR_W / 4)
        {
          pic_step(-1);
        }
      else if (p.x >= SCR_W * 3 / 4)
        {
          pic_step(1);
        }
      else
        {
          pic_close();
        }
    }
}

static void pic_open(int idx)
{
  uint32_t t0 = lv_tick_get();

  g_fl->pic = lv_obj_create(g_fl->scr);
  lv_obj_remove_style_all(g_fl->pic);
  lv_obj_set_size(g_fl->pic, SCR_W, SCR_H);
  lv_obj_set_pos(g_fl->pic, 0, 0);
  lv_obj_set_style_bg_color(g_fl->pic, lv_color_black(), 0);
  lv_obj_set_style_bg_opa(g_fl->pic, LV_OPA_COVER, 0);
  lv_obj_remove_flag(g_fl->pic, LV_OBJ_FLAG_SCROLLABLE |
                                LV_OBJ_FLAG_GESTURE_BUBBLE);
  lv_obj_add_flag(g_fl->pic, LV_OBJ_FLAG_CLICKABLE);
  lv_obj_add_event_cb(g_fl->pic, pic_event_cb, LV_EVENT_ALL, NULL);

  g_fl->pic_img = lv_image_create(g_fl->pic);

  g_fl->pic_lbl = lv_label_create(g_fl->pic);
  lv_obj_set_width(g_fl->pic_lbl, SCR_W - 70);
  lv_label_set_long_mode(g_fl->pic_lbl, LV_LABEL_LONG_DOT);
  lv_obj_set_style_text_color(g_fl->pic_lbl, lv_color_white(), 0);
  lv_obj_set_style_text_font(g_fl->pic_lbl, &lv_font_montserrat_14, 0);
  lv_obj_set_style_bg_color(g_fl->pic_lbl, lv_color_black(), 0);
  lv_obj_set_style_bg_opa(g_fl->pic_lbl, LV_OPA_60, 0);
  lv_obj_set_style_pad_all(g_fl->pic_lbl, 4, 0);
  lv_obj_align(g_fl->pic_lbl, LV_ALIGN_BOTTOM_LEFT, 0, 0);

  pic_show(idx);
  printf("home: [%lu] pic_open total %lu ms\n", (unsigned long)lv_tick_get(), (unsigned long)lv_tick_elaps(t0));
}

static void files_view(const struct fentry_s *fe)
{
  char path[320];
  char sz[24];
  char *buf;
  int fd;
  ssize_t n = 0;

  snprintf(path, sizeof(path), "%s/%s", g_fl->path, fe->name);
  files_size_str(sz, sizeof(sz), fe->size);

  g_fl->viewer = lv_obj_create(g_fl->scr);
  lv_obj_set_size(g_fl->viewer, SCR_W, SCR_H - 44);
  lv_obj_set_pos(g_fl->viewer, 0, 44);
  lv_obj_set_style_radius(g_fl->viewer, 0, 0);
  lv_obj_set_style_bg_color(g_fl->viewer, lv_color_hex(0x0d1013), 0);
  lv_obj_set_style_border_width(g_fl->viewer, 0, 0);

  lv_obj_t *closebtn = lv_button_create(g_fl->viewer);
  lv_obj_set_size(closebtn, 90, 34);
  lv_obj_align(closebtn, LV_ALIGN_TOP_RIGHT, 0, 0);
  lv_obj_add_event_cb(closebtn, viewer_close_cb, LV_EVENT_CLICKED, NULL);
  lv_obj_t *cl = lv_label_create(closebtn);
  lv_label_set_text(cl, LV_SYMBOL_CLOSE " Close");
  lv_obj_center(cl);

  lv_obj_t *hdr = lv_label_create(g_fl->viewer);
  lv_obj_set_width(hdr, SCR_W - 140);
  lv_obj_set_style_text_color(hdr, lv_color_hex(0xffd060), 0);
  lv_label_set_long_mode(hdr, LV_LABEL_LONG_DOT);
  lv_label_set_text_fmt(hdr, "%s  (%s)", fe->name, sz);
  lv_obj_set_pos(hdr, 0, 8);

  lv_obj_t *body = lv_label_create(g_fl->viewer);
  lv_obj_set_width(body, SCR_W - 40);
  lv_obj_set_pos(body, 0, 44);
  lv_obj_set_style_text_color(body, lv_color_hex(0xd0d8e0), 0);
  lv_obj_set_style_text_font(body, &lv_font_montserrat_14, 0);

  if (!files_is_text(fe->name))
    {
      lv_label_set_text_fmt(body, "%s\n\nSize: %lu bytes\n"
                            "(no viewer for this file type)", path,
                            (unsigned long)fe->size);
      return;
    }

  buf = malloc(VIEW_MAX + 64);
  fd = open(path, O_RDONLY);
  if (buf != NULL && fd >= 0)
    {
      n = read(fd, buf, VIEW_MAX);
    }

  if (fd >= 0)
    {
      close(fd);
    }

  if (buf == NULL || n < 0)
    {
      lv_label_set_text(body, "Could not read the file.");
      free(buf);
      return;
    }

  for (ssize_t i = 0; i < n; i++)
    {
      unsigned char c = buf[i];

      if (c == '\r')
        {
          buf[i] = ' ';
        }
      else if ((c < 0x20 && c != '\n' && c != '\t') || c >= 0x80)
        {
          buf[i] = '.';
        }
    }

  if ((uint32_t)n < fe->size)
    {
      n += snprintf(buf + n, 64, "\n\n[... first %d bytes shown]", (int)n);
    }

  buf[n] = '\0';
  lv_label_set_text(body, buf);
  free(buf);
}

/* ---- WAV player ------------------------------------------------------- */

static bool files_is_wav(const char *name)
{
  const char *dot = strrchr(name, '.');

  return dot != NULL && strcasecmp(dot, ".wav") == 0;
}

struct wav_s
{
  char          path[340];
  volatile bool stop;
  volatile int  state;                   /* 0 playing, 1 done, <0 error */
  volatile uint32_t played_ms;
  uint32_t      total_ms;
  char          info[96];
  lv_obj_t     *box;
  lv_obj_t     *lbl;
  lv_obj_t     *btnlbl;
  lv_timer_t   *timer;
};

static struct wav_s g_wav;

static uint32_t rd32(const uint8_t *p)
{
  return p[0] | (p[1] << 8) | (p[2] << 16) | ((uint32_t)p[3] << 24);
}

static void *wav_thread(void *arg)
{
  struct wav_s *w = arg;
  uint8_t hdr[12];
  uint8_t ck[8];
  uint8_t fmt[16];
  uint32_t datalen = 0;
  int ch = 0;
  int bits = 0;
  uint32_t rate = 0;
  bool havefmt = false;
  static int16_t out[2048];
  static uint8_t in[8192];
  int fd = open(w->path, O_RDONLY);
  int au = open("/dev/audio0", O_WRONLY);

  if (fd < 0 || au < 0 || read(fd, hdr, 12) != 12 ||
      memcmp(hdr, "RIFF", 4) != 0 || memcmp(hdr + 8, "WAVE", 4) != 0)
    {
      w->state = -1;
      goto out;
    }

  while (read(fd, ck, 8) == 8)
    {
      uint32_t len = rd32(ck + 4);

      if (memcmp(ck, "fmt ", 4) == 0 && len >= 16)
        {
          read(fd, fmt, 16);
          lseek(fd, len - 16 + (len & 1), SEEK_CUR);
          ch   = fmt[2] | (fmt[3] << 8);
          rate = rd32(fmt + 4);
          bits = fmt[14] | (fmt[15] << 8);
          havefmt = (fmt[0] | (fmt[1] << 8)) == 1;   /* PCM */
        }
      else if (memcmp(ck, "data", 4) == 0)
        {
          datalen = len;
          break;
        }
      else
        {
          lseek(fd, len + (len & 1), SEEK_CUR);
        }
    }

  if (!havefmt || datalen == 0 || (ch != 1 && ch != 2) ||
      (bits != 8 && bits != 16) ||
      ioctl(au, PCMIOC_SETRATE, (unsigned long)rate) < 0)
    {
      snprintf(w->info, sizeof(w->info), "Unsupported: %s%d ch, %d bit, "
               "%lu Hz", havefmt ? "" : "not PCM, ", ch, bits,
               (unsigned long)rate);
      w->state = -2;
      goto out;
    }

  {
    int fsz = ch * bits / 8;              /* bytes per frame */
    uint32_t frames = datalen / fsz;
    uint32_t done = 0;

    w->total_ms = (uint32_t)((uint64_t)frames * 1000 / rate);
    snprintf(w->info, sizeof(w->info), "%lu Hz, %s, %d bit",
             (unsigned long)rate, ch == 2 ? "stereo -> mono" : "mono",
             bits);
    ioctl(au, PCMIOC_SETVOL, (unsigned long)g_volume);

    while (!w->stop && done < frames)
      {
        uint32_t want = frames - done;
        ssize_t n;

        if (want > sizeof(out) / 2)
          {
            want = sizeof(out) / 2;
          }

        n = read(fd, in, want * fsz);
        if (n <= 0)
          {
            break;
          }

        n /= fsz;
        for (ssize_t i = 0; i < n; i++)
          {
            int32_t a;
            int32_t b;

            if (bits == 16)
              {
                a = (int16_t)(in[i * fsz] | (in[i * fsz + 1] << 8));
                b = ch == 2 ? (int16_t)(in[i * fsz + 2] |
                                        (in[i * fsz + 3] << 8)) : a;
              }
            else
              {
                a = ((int32_t)in[i * fsz] - 128) << 8;
                b = ch == 2 ? ((int32_t)in[i * fsz + 1] - 128) << 8 : a;
              }

            out[i] = (int16_t)((a + b) / 2);
          }

        write(au, out, n * 2);
        done += n;
        w->played_ms = (uint32_t)((uint64_t)done * 1000 / rate);
      }

    if (!w->stop)
      {
        ioctl(au, PCMIOC_DRAIN, 0);
      }
  }

  w->state = 1;

out:
  if (fd >= 0)
    {
      close(fd);
    }

  if (au >= 0)
    {
      close(au);
    }

  g_playing = false;
  return NULL;
}

static void wav_ui_tick(lv_timer_t *t)
{
  struct wav_s *w = &g_wav;

  if (w->box == NULL)
    {
      return;
    }

  if (w->state == 0)
    {
      lv_label_set_text_fmt(w->lbl, LV_SYMBOL_PLAY " Playing\n%s\n\n"
                            "%lu:%02lu / %lu:%02lu", w->info,
                            (unsigned long)(w->played_ms / 60000),
                            (unsigned long)(w->played_ms / 1000 % 60),
                            (unsigned long)(w->total_ms / 60000),
                            (unsigned long)(w->total_ms / 1000 % 60));
    }
  else
    {
      lv_label_set_text_fmt(w->lbl, "%s\n%s",
                            w->state == 1 ? LV_SYMBOL_OK " Finished" :
                            LV_SYMBOL_WARNING " Cannot play this file",
                            w->info);
      lv_label_set_text(w->btnlbl, LV_SYMBOL_CLOSE " Close");
    }
}

static void wav_close_cb(lv_event_t *e)
{
  g_wav.stop = true;
  if (g_wav.timer != NULL)
    {
      lv_timer_delete(g_wav.timer);
      g_wav.timer = NULL;
    }

  if (g_wav.box != NULL)
    {
      lv_obj_delete_async(g_wav.box);
      g_wav.box = NULL;
    }
}

static void wav_open(const struct fentry_s *fe)
{
  pthread_attr_t attr;
  pthread_t th;

  if (g_playing)
    {
      return;                            /* previous one still stopping */
    }

  memset(&g_wav, 0, sizeof(g_wav));
  snprintf(g_wav.path, sizeof(g_wav.path), "%s/%s", g_fl->path, fe->name);
  strlcpy(g_wav.info, "", sizeof(g_wav.info));

  g_wav.box = lv_obj_create(g_fl->scr);
  lv_obj_set_size(g_wav.box, 360, 170);
  lv_obj_center(g_wav.box);
  lv_obj_remove_flag(g_wav.box, LV_OBJ_FLAG_SCROLLABLE);

  lv_obj_t *t = lv_label_create(g_wav.box);
  lv_label_set_long_mode(t, LV_LABEL_LONG_DOT);
  lv_obj_set_width(t, 320);
  lv_obj_set_style_text_font(t, &lv_font_montserrat_16, 0);
  lv_label_set_text_fmt(t, LV_SYMBOL_AUDIO " %s", fe->name);
  lv_obj_align(t, LV_ALIGN_TOP_LEFT, 0, 0);

  g_wav.lbl = lv_label_create(g_wav.box);
  lv_obj_align(g_wav.lbl, LV_ALIGN_TOP_LEFT, 0, 28);
  lv_label_set_text(g_wav.lbl, "Starting...");

  lv_obj_t *b = lv_button_create(g_wav.box);
  lv_obj_set_size(b, 110, 36);
  lv_obj_align(b, LV_ALIGN_BOTTOM_RIGHT, 0, 0);
  lv_obj_add_event_cb(b, wav_close_cb, LV_EVENT_CLICKED, NULL);
  g_wav.btnlbl = lv_label_create(b);
  lv_label_set_text(g_wav.btnlbl, LV_SYMBOL_STOP " Stop");
  lv_obj_center(g_wav.btnlbl);

  g_wav.timer = lv_timer_create(wav_ui_tick, 250, NULL);

  g_playing = true;
  pthread_attr_init(&attr);
  pthread_attr_setstacksize(&attr, 4096);
  if (pthread_create(&th, &attr, wav_thread, &g_wav) == 0)
    {
      pthread_detach(th);
    }
  else
    {
      g_playing = false;
      g_wav.state = -1;
    }
}

static void files_fill_async(void *arg)
{
  if (g_fl != NULL)
    {
      files_fill();
    }
}

/* The list is rebuilt after the click event has finished: deleting the
 * button that is still dispatching its own event is not safe.
 */

static void files_click_cb(lv_event_t *e)
{
  printf("home: [%lu] tap\n", (unsigned long)lv_tick_get());
  int idx = (int)(intptr_t)lv_event_get_user_data(e);

  if (idx < 0)                                   /* ".." */
    {
      char *slash = strrchr(g_fl->path, '/');

      if (slash != NULL && strcmp(g_fl->path, FILES_ROOT) != 0)
        {
          *slash = '\0';
        }

      lv_async_call(files_fill_async, NULL);
      return;
    }

  struct fentry_s *fe = &g_fl->e[idx];

  if (fe->dir)
    {
      size_t len = strlen(g_fl->path);

      if (len + 1 + strlen(fe->name) < sizeof(g_fl->path))
        {
          snprintf(g_fl->path + len, sizeof(g_fl->path) - len, "/%s",
                   fe->name);
          lv_async_call(files_fill_async, NULL);
        }
    }
  else if (files_is_image(fe->name))
    {
      pic_open(idx);
    }
  else if (files_is_wav(fe->name))
    {
      wav_open(fe);
    }
  else
    {
      files_view(fe);
    }
}

static void files_fill(void)
{
  printf("home: files_fill %s\n", g_fl->path);
  DIR *d;
  struct dirent *de;
  bool root = strcmp(g_fl->path, FILES_ROOT) == 0;

  lv_obj_clean(g_fl->list);
  lv_label_set_text_fmt(g_fl->title, LV_SYMBOL_DRIVE " %s", g_fl->path);

  if (!root)
    {
      lv_obj_t *b = lv_list_add_button(g_fl->list, LV_SYMBOL_UP, "..");
      lv_obj_add_event_cb(b, files_click_cb, LV_EVENT_CLICKED,
                          (void *)(intptr_t)-1);
    }

  g_fl->n = 0;
  d = opendir(g_fl->path);
  if (d == NULL)
    {
      lv_list_add_text(g_fl->list, root ?
                       "No drives mounted." : "Cannot open folder.");
      return;
    }

  while ((de = readdir(d)) != NULL && g_fl->n < FILES_MAX)
    {
      struct fentry_s *fe = &g_fl->e[g_fl->n];
      char full[320];
      struct stat st;

      if (strcmp(de->d_name, ".") == 0 || strcmp(de->d_name, "..") == 0)
        {
          continue;
        }

      strlcpy(fe->name, de->d_name, sizeof(fe->name));
      snprintf(full, sizeof(full), "%s/%s", g_fl->path, de->d_name);
      if (stat(full, &st) == 0)
        {
          fe->dir  = S_ISDIR(st.st_mode);
          fe->size = (uint32_t)st.st_size;
        }
      else
        {
          fe->dir  = de->d_type == DTYPE_DIRECTORY;
          fe->size = 0;
        }

      g_fl->n++;
    }

  closedir(d);
  qsort(g_fl->e, g_fl->n, sizeof(g_fl->e[0]), fentry_cmp);

  for (int i = 0; i < g_fl->n; i++)
    {
      struct fentry_s *fe = &g_fl->e[i];
      char txt[FILES_NAMELEN + 24];
      char sz[24];
      lv_obj_t *b;

      if (fe->dir)
        {
          b = lv_list_add_button(g_fl->list, LV_SYMBOL_DIRECTORY, fe->name);
        }
      else
        {
          files_size_str(sz, sizeof(sz), fe->size);
          snprintf(txt, sizeof(txt), "%s   (%s)", fe->name, sz);
          b = lv_list_add_button(g_fl->list,
                                 files_is_image(fe->name) ? LV_SYMBOL_IMAGE :
                                 files_is_wav(fe->name) ? LV_SYMBOL_AUDIO :
                                 files_is_text(fe->name) ? LV_SYMBOL_FILE :
                                 LV_SYMBOL_LIST, txt);
        }

      lv_obj_add_event_cb(b, files_click_cb, LV_EVENT_CLICKED,
                          (void *)(intptr_t)i);
    }
}

static void files_delete_cb(lv_event_t *e)
{
  jpg_free();
  g_wav.stop = true;
  if (g_wav.timer != NULL)
    {
      lv_timer_delete(g_wav.timer);
      g_wav.timer = NULL;
    }

  g_wav.box = NULL;
  free(g_fl);
  g_fl = NULL;
}

static void open_files(void)
{
  g_fl = calloc(1, sizeof(*g_fl));
  if (g_fl == NULL)
    {
      return;
    }

  strlcpy(g_fl->path, FILES_ROOT, sizeof(g_fl->path));
  g_fl->scr = app_screen(lv_color_hex(0x101415));
  lv_obj_add_event_cb(g_fl->scr, files_delete_cb, LV_EVENT_DELETE, NULL);

  g_fl->title = lv_label_create(g_fl->scr);
  lv_obj_set_width(g_fl->title, SCR_W - 90);
  lv_label_set_long_mode(g_fl->title, LV_LABEL_LONG_DOT);
  lv_obj_set_style_text_color(g_fl->title, lv_color_white(), 0);
  lv_obj_set_style_text_font(g_fl->title, &lv_font_montserrat_20, 0);
  lv_obj_set_pos(g_fl->title, 10, 10);

  g_fl->list = lv_list_create(g_fl->scr);
  lv_obj_set_size(g_fl->list, SCR_W, SCR_H - 44);
  lv_obj_set_pos(g_fl->list, 0, 44);
  lv_obj_set_style_radius(g_fl->list, 0, 0);
  lv_obj_set_style_text_font(g_fl->list, &lv_font_montserrat_16, 0);

  files_fill();
}

/****************************************************************************
 * System info
 ****************************************************************************/

static void sysinfo_tick(lv_timer_t *t)
{
  lv_obj_t *label = lv_timer_get_user_data(t);
  struct mallinfo mi = mallinfo();
  struct utsname u;
  uint32_t s = uptime_s();
  int pct = 0;
  int ext = 0;
  int mv = 0;
  unsigned long kp;
  unsigned long kl;

  power_read(&pct, &ext, &kp, &kl, &mv);
  uname(&u);
  lv_label_set_text_fmt(label,
    "%s %s  (%s)\n"
    "Arch: %s  -  nuvi 52, MediaTek MT3351, ARM1136 @ 468 MHz\n"
    "Uptime: %luh %02lum %02lus\n"
    "Heap: %lu KB used, %lu KB free of %lu KB\n"
    "LVGL %d.%d.%d  -  display 480x272 RGB565\n"
    "Battery: %d.%02d V (%d%%), %s",
    u.sysname, u.release, u.version, u.machine,
    (unsigned long)(s / 3600), (unsigned long)(s / 60 % 60),
    (unsigned long)(s % 60),
    (unsigned long)(mi.uordblks / 1024), (unsigned long)(mi.fordblks / 1024),
    (unsigned long)(mi.arena / 1024),
    LVGL_VERSION_MAJOR, LVGL_VERSION_MINOR, LVGL_VERSION_PATCH,
    mv / 1000, mv % 1000 / 10, pct, ext ? "USB power" : "on battery");
}

static int backlight_get(void)
{
  char buf[8] = { 0 };
  int fd = open("/dev/backlight", O_RDONLY);

  if (fd < 0)
    {
      return 30;
    }

  read(fd, buf, sizeof(buf) - 1);
  close(fd);
  return atoi(buf);
}

static void brightness_cb(lv_event_t *e)
{
  lv_obj_t *sl = lv_event_get_target(e);
  lv_obj_t *val = lv_event_get_user_data(e);
  int v = lv_slider_get_value(sl);
  char buf[8];
  int fd = open("/dev/backlight", O_WRONLY);

  if (fd >= 0)
    {
      write(fd, buf, snprintf(buf, sizeof(buf), "%d", v));
      close(fd);
    }

  lv_label_set_text_fmt(val, "%d%%", v);
}

static void volume_cb(lv_event_t *e)
{
  int v = lv_slider_get_value(lv_event_get_target(e)) * 10;

  g_volume_init = v;
  snd_setvol(v);
  lv_label_set_text_fmt(lv_event_get_user_data(e), "%d", v / 10);
}

static void volume_done_cb(lv_event_t *e)
{
  snd_click();
  settings_save();
}

static void testsound_cb(lv_event_t *e)
{
  snd_melody();
}

static void brightness_save_cb(lv_event_t *e)
{
  settings_save();
}

/****************************************************************************
 * USB drive mode: the microSD card goes to the PC (as the 2nd USB disk next
 * to the read-only GARMIN volume) while this screen is open.  NuttX
 * unmounts /mnt/sd first; leaving the screen mounts it again.
 ****************************************************************************/

static int usbdrive_set(int on)
{
  int fd = open("/dev/usbdrive", O_WRONLY);
  int ret;

  if (fd < 0)
    {
      return -errno;
    }

  ret = write(fd, on ? "1" : "0", 1) == 1 ? 0 : -errno;
  close(fd);
  return ret;
}

static void usbdrive_del_cb(lv_event_t *e)
{
  usbdrive_set(0);                               /* card back to NuttX */
}

static void open_usbdrive(void)
{
  lv_obj_t *scr = app_screen(lv_color_hex(0x182430));
  lv_obj_t *icon = lv_label_create(scr);
  lv_obj_t *msg = lv_label_create(scr);
  int ret = usbdrive_set(1);

  lv_obj_set_style_text_color(icon, lv_color_hex(0x60c0ff), 0);
  lv_obj_set_style_text_font(icon, &lv_font_montserrat_24, 0);
  lv_label_set_text(icon, LV_SYMBOL_USB);
  lv_obj_align(icon, LV_ALIGN_TOP_MID, 0, 30);

  lv_obj_set_width(msg, SCR_W - 40);
  lv_obj_set_style_text_align(msg, LV_TEXT_ALIGN_CENTER, 0);
  lv_obj_set_style_text_color(msg, lv_color_white(), 0);
  lv_obj_set_style_text_font(msg, &lv_font_montserrat_20, 0);
  lv_obj_align(msg, LV_ALIGN_TOP_MID, 0, 100);

  if (ret == 0)
    {
      lv_label_set_text(msg, "USB drive mode\n"
                        "The microSD card is now a drive on your computer.\n"
                        "Eject it there, then tap " LV_SYMBOL_HOME
                        " to get it back.");
      lv_obj_add_event_cb(scr, usbdrive_del_cb, LV_EVENT_DELETE, NULL);
    }
  else if (ret == -ENOENT)
    {
      lv_label_set_text(msg, "This NuttX build has no USB drive support.");
    }
  else
    {
      lv_label_set_text_fmt(msg, "Could not hand the card over (%d).\n"
                            "Is a file on it still open?", ret);
    }
}

static void usbdrive_btn_cb(lv_event_t *e)
{
  snd_click();
  open_usbdrive();
}

static void open_sysinfo(void)
{
  lv_obj_t *scr = app_screen(lv_color_hex(0x202428));
  lv_obj_t *title = lv_label_create(scr);
  lv_obj_t *label = lv_label_create(scr);

  lv_obj_set_style_text_color(title, lv_color_white(), 0);
  lv_obj_set_style_text_font(title, &lv_font_montserrat_24, 0);
  lv_label_set_text(title, LV_SYMBOL_SETTINGS " System info");
  lv_obj_set_pos(title, 12, 10);

  lv_obj_set_style_text_color(label, lv_color_hex(0xd0d8e0), 0);
  lv_obj_set_style_text_font(label, &lv_font_montserrat_14, 0);
  lv_obj_set_style_text_line_space(label, 2, 0);
  lv_obj_set_pos(label, 12, 50);

  lv_timer_t *t = owned_timer(scr, sysinfo_tick, 1000, label);
  sysinfo_tick(t);

  /* Brightness row */

  lv_obj_t *sun = lv_label_create(scr);
  lv_obj_set_style_text_color(sun, lv_color_hex(0xffd060), 0);
  lv_obj_set_style_text_font(sun, &lv_font_montserrat_16, 0);
  lv_label_set_text(sun, "Brightness");
  lv_obj_set_pos(sun, 12, 222);

  lv_obj_t *val = lv_label_create(scr);
  lv_obj_set_style_text_color(val, lv_color_hex(0xd0d8e0), 0);
  lv_obj_set_style_text_font(val, &lv_font_montserrat_16, 0);
  lv_obj_set_pos(val, 420, 222);

  lv_obj_t *sl = lv_slider_create(scr);
  lv_obj_set_size(sl, 260, 16);
  lv_obj_set_pos(sl, 136, 226);
  lv_obj_set_ext_click_area(sl, 16);
  lv_slider_set_range(sl, 0, 100);
  lv_slider_set_value(sl, backlight_get(), LV_ANIM_OFF);
  lv_obj_add_event_cb(sl, brightness_cb, LV_EVENT_VALUE_CHANGED, val);
  lv_obj_add_event_cb(sl, brightness_save_cb, LV_EVENT_RELEASED, NULL);
  lv_label_set_text_fmt(val, "%d%%", (int)lv_slider_get_value(sl));

  /* Volume row + test sound */

  lv_obj_t *vl = lv_label_create(scr);
  lv_obj_set_style_text_color(vl, lv_color_hex(0x80d0ff), 0);
  lv_obj_set_style_text_font(vl, &lv_font_montserrat_16, 0);
  lv_label_set_text(vl, "Volume");
  lv_obj_set_pos(vl, 12, 186);

  lv_obj_t *vv = lv_label_create(scr);
  lv_obj_set_style_text_color(vv, lv_color_hex(0xd0d8e0), 0);
  lv_obj_set_style_text_font(vv, &lv_font_montserrat_16, 0);
  lv_obj_set_pos(vv, 420, 186);

  lv_obj_t *vs = lv_slider_create(scr);
  lv_obj_set_size(vs, 180, 16);
  lv_obj_set_pos(vs, 136, 190);
  lv_obj_set_ext_click_area(vs, 12);
  lv_slider_set_range(vs, 0, 10);
  lv_slider_set_value(vs, g_volume_init / 10, LV_ANIM_OFF);
  lv_obj_add_event_cb(vs, volume_cb, LV_EVENT_VALUE_CHANGED, vv);
  lv_obj_add_event_cb(vs, volume_done_cb, LV_EVENT_RELEASED, NULL);
  lv_label_set_text_fmt(vv, "%d", (int)lv_slider_get_value(vs));

  lv_obj_t *tb = lv_button_create(scr);
  lv_obj_set_size(tb, 76, 30);
  lv_obj_set_pos(tb, 332, 182);
  lv_obj_add_event_cb(tb, testsound_cb, LV_EVENT_CLICKED, NULL);
  lv_obj_t *tl = lv_label_create(tb);
  lv_label_set_text(tl, LV_SYMBOL_AUDIO " Test");
  lv_obj_center(tl);

  lv_obj_t *ub = lv_button_create(scr);
  lv_obj_set_size(ub, 140, 34);
  lv_obj_set_pos(ub, 262, 4);
  lv_obj_add_event_cb(ub, usbdrive_btn_cb, LV_EVENT_CLICKED, NULL);
  lv_obj_t *ul = lv_label_create(ub);
  lv_label_set_text(ul, LV_SYMBOL_USB " USB drive");
  lv_obj_center(ul);
}

/****************************************************************************
 * GPS (apps/examples/nuvigps service): signal bars, sky plot, position
 ****************************************************************************/

#ifdef CONFIG_EXAMPLES_NUVIGPS

#define GPS_TOP     66                   /* content starts below the status */
#define GPS_NBAR    12
#define SKY_CX      116
#define SKY_CY      168
#define SKY_R       84

static int g_utcoff_min;                 /* defined with the status bar code */

static struct gnav g_gsnap;

static struct
{
  lv_obj_t *status;
  lv_obj_t *tab[5];
  lv_obj_t *view[5];
  lv_obj_t *zcanvas, *zcard, *zline1, *zline2, *zwait;
  struct globe_view zv;
  struct globe_out zo;
  uint32_t zt0;
  float zlon0, ztilt0;
  bool zstarted;
  bool tour;
  int tour_i;
  uint32_t tour_t0, tour_grace;
  lv_obj_t *tourbadge;
  lv_obj_t *canvas;
  lv_obj_t *globelbl[GNAV_NSAT];
  lv_obj_t *globeinfo;
  struct globe_view gv;
  struct globe_out go;
  bool spin;
  bool dragged;
  int lastx, lasty;
  uint32_t frames, render_us;
  lv_obj_t *bar[GPS_NBAR], *barprn[GPS_NBAR], *barval[GPS_NBAR];
  lv_obj_t *bar_hint;
  lv_obj_t *dot[GNAV_NSAT], *dotlbl[GNAV_NSAT];
  lv_obj_t *skyinfo;
  lv_obj_t *posbig, *posinfo;
  int cur;
} g_gu;

static const char *gps_phase_text(int ph)
{
  switch (ph)
    {
      case GPS_PHASE_BOOT:  return "Starting the GPS receiver...";
      case GPS_PHASE_DSP:   return "Loading the GPS receiver firmware...";
      case GPS_PHASE_SETUP: return "Setting up the GPS receiver...";
      case GPS_PHASE_ERROR: return "GPS receiver did not start (see console)";
      default:              return "GPS off";
    }
}

static lv_obj_t *gps_box(lv_obj_t *parent, int x, int y, int w, int h,
                         uint32_t color)
{
  lv_obj_t *o = lv_obj_create(parent);

  lv_obj_remove_style_all(o);
  lv_obj_remove_flag(o, LV_OBJ_FLAG_CLICKABLE | LV_OBJ_FLAG_SCROLLABLE);
  lv_obj_set_pos(o, x, y);
  lv_obj_set_size(o, w, h);
  lv_obj_set_style_bg_opa(o, LV_OPA_COVER, 0);
  lv_obj_set_style_bg_color(o, lv_color_hex(color), 0);
  return o;
}

static lv_obj_t *gps_label(lv_obj_t *parent, const lv_font_t *font,
                           uint32_t color)
{
  lv_obj_t *l = lv_label_create(parent);

  lv_obj_set_style_text_font(l, font, 0);
  lv_obj_set_style_text_color(l, lv_color_hex(color), 0);
  return l;
}

static uint32_t gps_satcolor(const struct gnav_sat *s)
{
  if (s->used)
    {
      return 0x30c060;                   /* in the fix */
    }

  if (s->tracked)
    {
      return 0xe0b020;                   /* locked, no orbit yet */
    }

  return 0x4a5868;                       /* searching */
}

static void zoom_start(void);

static void gps_show(int v)
{
  if (v == 1)
    {
      zoom_start();
    }

  for (int i = 0; i < 5; i++)
    {
      if (i == v)
        {
          lv_obj_remove_flag(g_gu.view[i], LV_OBJ_FLAG_HIDDEN);
          lv_obj_add_state(g_gu.tab[i], LV_STATE_CHECKED);
        }
      else
        {
          lv_obj_add_flag(g_gu.view[i], LV_OBJ_FLAG_HIDDEN);
          lv_obj_remove_state(g_gu.tab[i], LV_STATE_CHECKED);
        }
    }

  g_gu.cur = v;
}

static void tour_stop(void);

static void gps_tab_cb(lv_event_t *e)
{
  snd_click();
  tour_stop();
  gps_show((int)(intptr_t)lv_event_get_user_data(e));
}

static void gps_update_bars(const struct gnav *n)
{
  int idx[GNAV_NSAT], m = 0;

  for (int p = 1; p < GNAV_NSAT; p++)
    {
      const struct gnav_sat *s = &n->sat[p];
      if (s->ch != 0 && s->seen_epoch + 3 >= n->epochs)
        {
          idx[m++] = p;
        }
    }

  for (int i = 1; i < m; i++)            /* strongest first */
    {
      for (int j = i; j > 0 && n->sat[idx[j]].cn0 > n->sat[idx[j - 1]].cn0; j--)
        {
          int t = idx[j];
          idx[j] = idx[j - 1];
          idx[j - 1] = t;
        }
    }

  for (int i = 0; i < GPS_NBAR; i++)
    {
      if (i < m)
        {
          const struct gnav_sat *s = &n->sat[idx[i]];
          int h = s->cn0 * 3;            /* 50 dB-Hz = 150 px */

          if (h > 150)
            {
              h = 150;
            }

          if (h < 3)
            {
              h = 3;
            }

          lv_obj_set_pos(g_gu.bar[i], 14 + 38 * i, 246 - h);
          lv_obj_set_height(g_gu.bar[i], h);
          lv_obj_set_style_bg_color(g_gu.bar[i],
                                    lv_color_hex(gps_satcolor(s)), 0);
          lv_label_set_text_fmt(g_gu.barprn[i], "%d", idx[i]);
          lv_label_set_text_fmt(g_gu.barval[i], "%d", s->cn0);
          lv_obj_align_to(g_gu.barval[i], g_gu.bar[i], LV_ALIGN_OUT_TOP_MID,
                          0, -2);
          lv_obj_remove_flag(g_gu.bar[i], LV_OBJ_FLAG_HIDDEN);
          lv_obj_remove_flag(g_gu.barprn[i], LV_OBJ_FLAG_HIDDEN);
          lv_obj_remove_flag(g_gu.barval[i], LV_OBJ_FLAG_HIDDEN);
        }
      else
        {
          lv_obj_add_flag(g_gu.bar[i], LV_OBJ_FLAG_HIDDEN);
          lv_obj_add_flag(g_gu.barprn[i], LV_OBJ_FLAG_HIDDEN);
          lv_obj_add_flag(g_gu.barval[i], LV_OBJ_FLAG_HIDDEN);
        }
    }
}

static void gps_update_sky(const struct gnav *n)
{
  int shown = 0, used = 0;

  for (int p = 1; p < GNAV_NSAT; p++)
    {
      const struct gnav_sat *s = &n->sat[p];

      if (!s->el_valid || s->el < -2)
        {
          lv_obj_add_flag(g_gu.dot[p], LV_OBJ_FLAG_HIDDEN);
          continue;
        }

      float el = s->el < 0 ? 0 : s->el;
      float r = SKY_R * (90.0f - el) / 90.0f;
      float a = s->az * (float)M_PI / 180.0f;
      int x = SKY_CX + (int)(r * sinf(a)) - 12;
      int y = SKY_CY - (int)(r * cosf(a)) - 12;

      lv_obj_set_pos(g_gu.dot[p], x, y);
      lv_obj_set_style_bg_color(g_gu.dot[p], lv_color_hex(gps_satcolor(s)),
                                0);
      lv_obj_remove_flag(g_gu.dot[p], LV_OBJ_FLAG_HIDDEN);
      shown++;
      used += s->used;
    }

  if (shown == 0)
    {
      lv_label_set_text(g_gu.skyinfo,
                        "Satellites appear here\n"
                        "after the first fix.");
    }
  else
    {
      lv_label_set_text_fmt(g_gu.skyinfo,
                            "%d satellites with orbits\n%d used in the fix",
                            shown, used);
    }
}

static void gps_utc(const struct gnav *n, double tow, char *buf, size_t len)
{
  time_t t;
  struct tm tm;

  if (n->week < 0)
    {
      strlcpy(buf, "--", len);
      return;
    }

  t = (time_t)(315964800.0 + n->week * 604800.0 + tow - 18.0);  /* leap 18 s */
  t += g_utcoff_min * 60;
  gmtime_r(&t, &tm);
  snprintf(buf, len, "%04d-%02d-%02d %02d:%02d:%02d%s", tm.tm_year + 1900,
           tm.tm_mon + 1, tm.tm_mday, tm.tm_hour, tm.tm_min, tm.tm_sec,
           g_utcoff_min ? " local" : " UTC");
}

static void gps_update_pos(const struct gnav *n)
{
  const struct gnav_fix *f = &n->last_good;
  char tbuf[48];

  gps_utc(n, f->valid ? f->tow : n->tow, tbuf, sizeof(tbuf));
  if (!f->valid)
    {
      lv_label_set_text(g_gu.posbig, "No position yet");
      lv_label_set_text_fmt(g_gu.posinfo,
                            "Needs 4 satellites with orbit data.\n"
                            "Outdoors with a clear view of the sky the\n"
                            "first fix takes about a minute.\n\n"
                            "Satellite time: %s", tbuf);
      return;
    }

  lv_label_set_text_fmt(g_gu.posbig, "%.5f%s %c\n%.5f%s %c",
                        fabs(f->lat), "\xc2\xb0", f->lat >= 0 ? 'N' : 'S',
                        fabs(f->lon), "\xc2\xb0", f->lon >= 0 ? 'E' : 'W');
  lv_label_set_text_fmt(g_gu.posinfo,
                        "Altitude %.0f m   %s\n"
                        "Satellites %d   accuracy ~%.0f m (HDOP %.1f)\n"
                        "Time %s\n"
                        "First fix after %lu s   fixes %lu\n"
                        "Residuals %.1f m rms   PDOP %.1f VDOP %.1f",
                        f->alt, n->fix.valid ? "3D fix" : "(last fix)",
                        f->nsv, f->hdop * 6.0f, f->hdop, tbuf,
                        (unsigned long)n->first_fix_epoch,
                        (unsigned long)n->fixes, f->rms, f->pdop, f->vdop);
}

/* ---- Auto-tour (seat-back screen style) -------------------------------- */

static const struct
{
  uint8_t view;
  uint16_t secs;
} g_tour[] =
{
  { 0, 14 }, { 1, 10 }, { 3, 8 }, { 2, 8 }, { 4, 7 },
};

#define TOUR_IDLE_MS   60000
#define NTOUR          (int)(sizeof(g_tour) / sizeof(g_tour[0]))

static uint32_t now_ms(void);

static void tour_start(void)
{
  g_gu.tour = true;
  g_gu.tour_i = 0;
  g_gu.tour_t0 = now_ms();
  g_gu.tour_grace = g_gu.tour_t0 + 1500;     /* the tap that started it */
  g_gu.spin = true;
  gps_show(g_tour[0].view);
  lv_obj_remove_flag(g_gu.tourbadge, LV_OBJ_FLAG_HIDDEN);
}

static void tour_stop(void)
{
  if (g_gu.tour)
    {
      g_gu.tour = false;
      lv_obj_add_flag(g_gu.tourbadge, LV_OBJ_FLAG_HIDDEN);
    }
}

static void tour_chip_cb(lv_event_t *e)
{
  snd_click();
  tour_start();
}

static void tour_badge_cb(lv_event_t *e)
{
  tour_stop();
}

static void tour_tick(void)
{
  uint32_t idle = lv_display_get_inactive_time(NULL);
  uint32_t now = now_ms();

  if (!g_gu.tour)
    {
      if (idle > TOUR_IDLE_MS)
        {
          tour_start();
          g_gu.tour_grace = now;                 /* started by idling */
        }

      return;
    }

  if (idle < 1000 && (int32_t)(now - g_gu.tour_grace) > 0)
    {
      tour_stop();                               /* somebody touched it */
      return;
    }

  if (now - g_gu.tour_t0 > g_tour[g_gu.tour_i].secs * 1000u)
    {
      g_gu.tour_i = (g_gu.tour_i + 1) % NTOUR;
      g_gu.tour_t0 = now;
      if (g_tour[g_gu.tour_i].view == 1)
        {
          g_gu.gv.lon0 += 70.0f;                 /* dive from further away */
        }

      gps_show(g_tour[g_gu.tour_i].view);
    }
}

static void gps_sun(const struct gnav *n)
{
  double t;

  if (n->week >= 0 && n->tow > 0)
    {
      t = 315964800.0 + n->week * 604800.0 + n->tow - 18.0;
    }
  else
    {
      t = (double)time(NULL);
    }

  globe_sun(t, g_gu.gv.sun);
  memcpy(g_gu.zv.sun, g_gu.gv.sun, sizeof(g_gu.gv.sun));
  g_gu.gv.daynight = 1;
  g_gu.zv.daynight = 1;
}

static void gps_tick(lv_timer_t *t)
{
  struct gnav *n = &g_gsnap;
  int ph = gps_phase();
  int trk = 0, srch = 0;

  gps_snapshot(n);
  gps_sun(n);
  tour_tick();
  for (int p = 1; p < GNAV_NSAT; p++)
    {
      if (n->sat[p].seen_epoch + 3 >= n->epochs && n->sat[p].ch)
        {
          trk += n->sat[p].tracked;
          srch++;
        }
    }

  uint32_t col = 0xd0d8e0;

  if (ph != GPS_PHASE_RUN)
    {
      lv_label_set_text(g_gu.status, gps_phase_text(ph));
      col = ph == GPS_PHASE_ERROR ? 0xff6060 : col;
    }
  else if (n->fix.valid)
    {
      lv_label_set_text_fmt(g_gu.status, LV_SYMBOL_OK " 3D fix: %d satellites, "
                            "~%.0f m", n->fix.nsv, n->fix.hdop * 6.0f);
      col = 0x30c060;
    }
  else if (trk > 0)
    {
      lv_label_set_text_fmt(g_gu.status, "Tracking %d - a fix needs 4 with "
                            "orbit data", trk);
      col = 0xe0b020;
    }
  else
    {
      lv_label_set_text_fmt(g_gu.status, "Searching the sky (%d channels)...",
                            srch);
    }

  lv_obj_set_style_text_color(g_gu.status, lv_color_hex(col), 0);
  gps_update_bars(n);
  gps_update_sky(n);
  gps_update_pos(n);
  if (n->epochs > 0 && srch > 0)
    {
      lv_obj_add_flag(g_gu.bar_hint, LV_OBJ_FLAG_HIDDEN);
    }
}

/* ---- Globe view ------------------------------------------------------- */

#define GLOBE_W   480
#define GLOBE_H   206

static uint16_t g_globe_buf[GLOBE_W * GLOBE_H] __attribute__((aligned(4)));

static void globe_frame(lv_timer_t *t)
{
  struct timespec a, b;

  if (lv_obj_has_flag(g_gu.view[0], LV_OBJ_FLAG_HIDDEN))
    {
      return;
    }

  if (g_gu.spin)
    {
      g_gu.gv.lon0 -= 0.4f;                  /* the Earth turns eastward */
      if (g_gu.gv.lon0 < -180.0f)
        {
          g_gu.gv.lon0 += 360.0f;
        }
    }

  clock_gettime(CLOCK_MONOTONIC, &a);
  globe_render(g_globe_buf, &g_gu.gv, &g_gsnap, &g_gu.go);
  clock_gettime(CLOCK_MONOTONIC, &b);
  g_gu.render_us += (b.tv_sec - a.tv_sec) * 1000000 +
                    (b.tv_nsec - a.tv_nsec) / 1000;
  if (++g_gu.frames == 100)
    {
      printf("home: globe render %lu us/frame\n",
             (unsigned long)(g_gu.render_us / 100));
      g_gu.frames = 0;
      g_gu.render_us = 0;
    }

  for (int p = 1; p < GNAV_NSAT; p++)
    {
      if (g_gu.go.sat[p].vis)
        {
          lv_obj_set_pos(g_gu.globelbl[p], g_gu.go.sat[p].x + 6,
                         GPS_TOP + g_gu.go.sat[p].y - 16);
          lv_obj_remove_flag(g_gu.globelbl[p], LV_OBJ_FLAG_HIDDEN);
        }
      else
        {
          lv_obj_add_flag(g_gu.globelbl[p], LV_OBJ_FLAG_HIDDEN);
        }
    }

  lv_obj_invalidate(g_gu.canvas);
}

static void globe_touch_cb(lv_event_t *e)
{
  lv_event_code_t code = lv_event_get_code(e);
  lv_point_t p;

  lv_indev_get_point(lv_indev_active(), &p);
  if (code == LV_EVENT_PRESSED)
    {
      g_gu.lastx = p.x;
      g_gu.lasty = p.y;
      g_gu.dragged = false;
    }
  else if (code == LV_EVENT_PRESSING)
    {
      int dx = p.x - g_gu.lastx;

      if (dx > 3 || dx < -3)
        {
          g_gu.gv.lon0 -= dx * 0.6f;         /* drag the surface along */
          g_gu.lastx = p.x;
          g_gu.dragged = true;
          g_gu.spin = false;
        }
    }
  else if (code == LV_EVENT_RELEASED && !g_gu.dragged)
    {
      g_gu.spin = !g_gu.spin;                /* tap: spin on/off */
    }
}

/* ---- Zoom view: turn to the receiver, dive in, show a card ------------- */

#define ZOOM_TURN_MS   1600
#define ZOOM_DIVE_MS   2200
#define ZOOM_R0        64.0f
#define ZOOM_R1        640.0f

static uint32_t now_ms(void)
{
  struct timespec ts;
  clock_gettime(CLOCK_MONOTONIC, &ts);
  return (uint32_t)(ts.tv_sec * 1000 + ts.tv_nsec / 1000000);
}

static float ease(float t)                  /* smooth in-out, 0..1 */
{
  t = t < 0 ? 0 : t > 1 ? 1 : t;
  return t * t * (3 - 2 * t);
}

static void zoom_start(void)
{
  g_gu.zt0 = now_ms();
  g_gu.zlon0 = g_gu.gv.lon0;                /* continue from the globe */
  g_gu.ztilt0 = g_gu.gv.tilt;
  g_gu.zstarted = false;
  if (g_gu.zcard != NULL)
    {
      lv_obj_add_flag(g_gu.zcard, LV_OBJ_FLAG_HIDDEN);
    }
}

static void zoom_replay_cb(lv_event_t *e)
{
  snd_click();
  g_gu.gv.lon0 = g_gu.zv.lon0 + 100.0f;     /* start from somewhere else */
  g_gu.gv.tilt = 25.0f;
  zoom_start();
}

static void zoom_frame(lv_timer_t *tm)
{
  const struct gnav_fix *f = &g_gsnap.last_good;
  struct globe_view *v = &g_gu.zv;
  uint32_t t;

  if (lv_obj_has_flag(g_gu.view[1], LV_OBJ_FLAG_HIDDEN))
    {
      return;
    }

  if (!f->valid)                            /* no fix yet: idle spin */
    {
      v->r = (int)ZOOM_R0;
      v->tilt = 25.0f;
      v->lon0 -= 0.4f;
      v->pulse = 0;
      lv_obj_remove_flag(g_gu.zwait, LV_OBJ_FLAG_HIDDEN);
      g_gu.zt0 = now_ms();
      g_gu.zlon0 = v->lon0;
      g_gu.ztilt0 = v->tilt;
    }
  else
    {
      float lt = (float)f->lon, la = (float)f->lat, dl;

      lv_obj_add_flag(g_gu.zwait, LV_OBJ_FLAG_HIDDEN);
      la = la > 80 ? 80 : la < -80 ? -80 : la;
      dl = lt - g_gu.zlon0;                 /* shortest way round */
      while (dl > 180)
        {
          dl -= 360;
        }

      while (dl < -180)
        {
          dl += 360;
        }

      t = now_ms() - g_gu.zt0;
      if (t < ZOOM_TURN_MS)
        {
          float e = ease((float)t / ZOOM_TURN_MS);
          v->lon0 = g_gu.zlon0 + dl * e;
          v->tilt = g_gu.ztilt0 + (la - g_gu.ztilt0) * e;
          v->r = (int)ZOOM_R0;
          v->pulse = 0;
        }
      else if (t < ZOOM_TURN_MS + ZOOM_DIVE_MS)
        {
          float e = ease((float)(t - ZOOM_TURN_MS) / ZOOM_DIVE_MS);
          v->lon0 = lt;
          v->tilt = la;
          v->r = (int)(ZOOM_R0 * powf(ZOOM_R1 / ZOOM_R0, e));
          v->pulse = 0;
        }
      else
        {
          char tb[48];

          v->lon0 = lt;
          v->tilt = la;
          v->r = (int)ZOOM_R1;
          v->pulse = (uint8_t)((t / 8) & 0xff);
          gps_utc(&g_gsnap, f->tow, tb, sizeof(tb));
          lv_label_set_text_fmt(g_gu.zline1, "%.5f%s %c   %.5f%s %c",
                                fabs(f->lat), "\xc2\xb0", f->lat >= 0 ? 'N' : 'S',
                                fabs(f->lon), "\xc2\xb0", f->lon >= 0 ? 'E' : 'W');
          lv_label_set_text_fmt(g_gu.zline2, "%.0f m   %d satellites   ~%.0f m   %s",
                                f->alt, f->nsv, f->hdop * 6.0f, tb + 11);
          if (!g_gu.zstarted)
            {
              lv_obj_remove_flag(g_gu.zcard, LV_OBJ_FLAG_HIDDEN);
              g_gu.zstarted = true;
            }
        }
    }

  v->pixmode = 1;
  {
    static uint32_t us, nfr;
    struct timespec a, b;

    clock_gettime(CLOCK_MONOTONIC, &a);
    globe_render(g_globe_buf, v, &g_gsnap, &g_gu.zo);
    clock_gettime(CLOCK_MONOTONIC, &b);
    us += (b.tv_sec - a.tv_sec) * 1000000 + (b.tv_nsec - a.tv_nsec) / 1000;
    if (++nfr == 50)
      {
        printf("home: zoom render %lu us/frame (r %d)\n",
               (unsigned long)(us / 50), v->r);
        us = 0;
        nfr = 0;
      }
  }

  lv_obj_invalidate(g_gu.zcanvas);
}

static void zoom_build(lv_obj_t *zv)
{
  g_gu.zv = g_gu.gv;
  g_gu.zv.pixmode = 1;
  g_gu.zv.show_rings = 0;
  g_gu.zv.show_untracked = 0;

  g_gu.zcanvas = lv_canvas_create(zv);
  lv_canvas_set_buffer(g_gu.zcanvas, g_globe_buf, GLOBE_W, GLOBE_H,
                       LV_COLOR_FORMAT_RGB565);
  lv_obj_set_pos(g_gu.zcanvas, 0, GPS_TOP);

  g_gu.zwait = gps_label(zv, &lv_font_montserrat_16, 0xb0bcc8);
  lv_label_set_text(g_gu.zwait, "Waiting for a position fix...");
  lv_obj_set_pos(g_gu.zwait, 14, 240);

  g_gu.zcard = lv_obj_create(zv);
  lv_obj_remove_flag(g_gu.zcard, LV_OBJ_FLAG_SCROLLABLE);
  lv_obj_set_size(g_gu.zcard, 464, 58);
  lv_obj_set_pos(g_gu.zcard, 8, 208);
  lv_obj_set_style_bg_color(g_gu.zcard, lv_color_hex(0x0c1218), 0);
  lv_obj_set_style_bg_opa(g_gu.zcard, LV_OPA_80, 0);
  lv_obj_set_style_border_color(g_gu.zcard, lv_color_hex(0x2f7fd0), 0);
  lv_obj_set_style_border_width(g_gu.zcard, 1, 0);
  lv_obj_set_style_radius(g_gu.zcard, 8, 0);
  lv_obj_set_style_pad_all(g_gu.zcard, 6, 0);
  g_gu.zline1 = gps_label(g_gu.zcard, &lv_font_montserrat_20, 0xffffff);
  lv_obj_set_pos(g_gu.zline1, 2, 0);
  g_gu.zline2 = gps_label(g_gu.zcard, &lv_font_montserrat_14, 0xb0bcc8);
  lv_obj_set_pos(g_gu.zline2, 2, 26);

  lv_obj_t *rb = lv_button_create(g_gu.zcard);
  lv_obj_set_size(rb, 40, 40);
  lv_obj_align(rb, LV_ALIGN_RIGHT_MID, 0, 0);
  lv_obj_add_event_cb(rb, zoom_replay_cb, LV_EVENT_CLICKED, NULL);
  lv_obj_t *rl = lv_label_create(rb);
  lv_label_set_text(rl, LV_SYMBOL_REFRESH);
  lv_obj_center(rl);
  lv_obj_add_flag(g_gu.zcard, LV_OBJ_FLAG_HIDDEN);
}

static void globe_chip_cb(lv_event_t *e)
{
  lv_obj_t *b = lv_event_get_target(e);
  uint8_t *flag = lv_event_get_user_data(e);

  snd_click();
  *flag = lv_obj_has_state(b, LV_STATE_CHECKED) ? 1 : 0;
}

static void globe_chip(lv_obj_t *parent, const char *text, int x,
                       uint8_t *flag)
{
  lv_obj_t *b = lv_button_create(parent);

  lv_obj_set_size(b, 92, 26);
  lv_obj_set_pos(b, x, 242);
  lv_obj_add_flag(b, LV_OBJ_FLAG_CHECKABLE);
  lv_obj_set_style_bg_color(b, lv_color_hex(0x2a3440), 0);
  lv_obj_set_style_bg_color(b, lv_color_hex(0x2f7fd0), LV_STATE_CHECKED);
  lv_obj_set_style_pad_all(b, 0, 0);
  lv_obj_set_ext_click_area(b, 4);
  if (*flag)
    {
      lv_obj_add_state(b, LV_STATE_CHECKED);
    }

  lv_obj_add_event_cb(b, globe_chip_cb, LV_EVENT_VALUE_CHANGED, flag);
  lv_obj_t *l = lv_label_create(b);
  lv_obj_set_style_text_font(l, &lv_font_montserrat_14, 0);
  lv_label_set_text(l, text);
  lv_obj_center(l);
}

static void globe_build(lv_obj_t *gv)
{
  g_gu.gv.w = GLOBE_W;
  g_gu.gv.h = GLOBE_H;
  g_gu.gv.cx = GLOBE_W / 2;
  g_gu.gv.cy = GLOBE_H / 2;
  g_gu.gv.r = 64;
  g_gu.gv.lon0 = -100.0f;
  g_gu.gv.tilt = 25.0f;
  g_gu.gv.show_tracked = 1;
  g_gu.gv.show_untracked = 1;
  g_gu.gv.show_rings = 0;
  g_gu.spin = true;

  g_gu.canvas = lv_canvas_create(gv);
  lv_canvas_set_buffer(g_gu.canvas, g_globe_buf, GLOBE_W, GLOBE_H,
                       LV_COLOR_FORMAT_RGB565);
  lv_obj_set_pos(g_gu.canvas, 0, GPS_TOP);
  lv_obj_add_flag(g_gu.canvas, LV_OBJ_FLAG_CLICKABLE);
  lv_obj_add_event_cb(g_gu.canvas, globe_touch_cb, LV_EVENT_PRESSED, NULL);
  lv_obj_add_event_cb(g_gu.canvas, globe_touch_cb, LV_EVENT_PRESSING, NULL);
  lv_obj_add_event_cb(g_gu.canvas, globe_touch_cb, LV_EVENT_RELEASED, NULL);

  for (int p = 1; p < GNAV_NSAT; p++)
    {
      g_gu.globelbl[p] = gps_label(gv, &lv_font_montserrat_14, 0xc8d4e0);
      lv_label_set_text_fmt(g_gu.globelbl[p], "%d", p);
      lv_obj_add_flag(g_gu.globelbl[p], LV_OBJ_FLAG_HIDDEN);
    }

  g_gu.globeinfo = gps_label(gv, &lv_font_montserrat_14, 0x708090);
  lv_label_set_text(g_gu.globeinfo, "drag to turn, tap to pause");
  lv_obj_set_pos(g_gu.globeinfo, 8, 222);

  lv_obj_t *tb = lv_button_create(gv);
  lv_obj_set_size(tb, 80, 26);
  lv_obj_set_pos(tb, 8, 242);
  lv_obj_set_style_bg_color(tb, lv_color_hex(0x2a3440), 0);
  lv_obj_set_style_pad_all(tb, 0, 0);
  lv_obj_add_event_cb(tb, tour_chip_cb, LV_EVENT_CLICKED, NULL);
  lv_obj_t *tl = lv_label_create(tb);
  lv_obj_set_style_text_font(tl, &lv_font_montserrat_14, 0);
  lv_label_set_text(tl, LV_SYMBOL_PLAY " Tour");
  lv_obj_center(tl);

  globe_chip(gv, "Tracked", 184, &g_gu.gv.show_tracked);
  globe_chip(gv, "Untracked", 282, &g_gu.gv.show_untracked);
  globe_chip(gv, "Range rings", 380, &g_gu.gv.show_rings);
}

static void open_gps(void)
{
  lv_obj_t *scr = app_screen(lv_color_hex(0x10161c));
  static const char *tabs[5] =
  {
    "Globe", "Zoom", "Signal", "Sky", "Fix"
  };

  memset(&g_gu, 0, sizeof(g_gu));
  gps_start(NULL);                         /* keeps running in the background */

  lv_obj_t *title = gps_label(scr, &lv_font_montserrat_24, 0xffffff);
  lv_label_set_text(title, LV_SYMBOL_GPS " GPS");
  lv_obj_set_pos(title, 10, 8);

  if (gps_simulating())                    /* never mistake it for real data */
    {
      lv_obj_t *sim = gps_label(scr, &lv_font_montserrat_14, 0x101010);
      lv_label_set_text(sim, "SIMULATED");
      lv_obj_set_style_bg_opa(sim, LV_OPA_COVER, 0);
      lv_obj_set_style_bg_color(sim, lv_color_hex(0xffb030), 0);
      lv_obj_set_style_pad_hor(sim, 4, 0);
      lv_obj_set_style_radius(sim, 3, 0);
      lv_obj_align(sim, LV_ALIGN_TOP_RIGHT, -8, 46);
    }

  for (int i = 0; i < 5; i++)
    {
      lv_obj_t *b = lv_button_create(scr);
      lv_obj_set_size(b, 56, 34);
      lv_obj_set_pos(b, 106 + 60 * i, 3);
      lv_obj_set_style_pad_hor(b, 2, 0);
      lv_obj_add_flag(b, LV_OBJ_FLAG_CHECKABLE);
      lv_obj_set_style_bg_color(b, lv_color_hex(0x2a3440), 0);
      lv_obj_set_style_bg_color(b, lv_color_hex(0x2f7fd0), LV_STATE_CHECKED);
      lv_obj_add_event_cb(b, gps_tab_cb, LV_EVENT_CLICKED, (void *)(intptr_t)i);
      lv_obj_t *l = lv_label_create(b);
      lv_label_set_text(l, tabs[i]);
      lv_obj_center(l);
      g_gu.tab[i] = b;

      lv_obj_t *v = lv_obj_create(scr);
      lv_obj_remove_style_all(v);
      lv_obj_remove_flag(v, LV_OBJ_FLAG_SCROLLABLE | LV_OBJ_FLAG_CLICKABLE);
      lv_obj_set_size(v, SCR_W, 272);
      lv_obj_set_pos(v, 0, 0);
      g_gu.view[i] = v;
    }

  g_gu.status = gps_label(scr, &lv_font_montserrat_16, 0xd0d8e0);
  lv_obj_set_pos(g_gu.status, 12, 44);
  lv_label_set_text(g_gu.status, "");

  /* Signal view: bars (C/N0, 0-50 dB-Hz) */

  globe_build(g_gu.view[0]);
  zoom_build(g_gu.view[1]);

  lv_obj_t *sv = g_gu.view[2];
  gps_box(sv, 10, 247, 460, 1, 0x3a4450);
  for (int i = 0; i < GPS_NBAR; i++)
    {
      g_gu.bar[i] = gps_box(sv, 14 + 38 * i, 243, 30, 3, 0x4a5868);
      lv_obj_set_style_radius(g_gu.bar[i], 3, 0);
      g_gu.barprn[i] = gps_label(sv, &lv_font_montserrat_14, 0xd0d8e0);
      lv_obj_set_width(g_gu.barprn[i], 30);
      lv_obj_set_style_text_align(g_gu.barprn[i], LV_TEXT_ALIGN_CENTER, 0);
      lv_obj_set_pos(g_gu.barprn[i], 14 + 38 * i, 251);
      g_gu.barval[i] = gps_label(sv, &lv_font_montserrat_14, 0x90a0b0);
      lv_obj_add_flag(g_gu.bar[i], LV_OBJ_FLAG_HIDDEN);
      lv_obj_add_flag(g_gu.barprn[i], LV_OBJ_FLAG_HIDDEN);
      lv_obj_add_flag(g_gu.barval[i], LV_OBJ_FLAG_HIDDEN);
    }

  g_gu.bar_hint = gps_label(sv, &lv_font_montserrat_16, 0x90a0b0);
  lv_label_set_text(g_gu.bar_hint, "Signal strength per satellite appears "
                    "here (dB-Hz).");
  lv_obj_set_pos(g_gu.bar_hint, 12, 140);

  /* Sky view: rings at 0, 30 and 60 degrees elevation */

  lv_obj_t *kv = g_gu.view[3];
  for (int k = 0; k < 3; k++)
    {
      int r = SKY_R * (3 - k) / 3;
      lv_obj_t *c = gps_box(kv, SKY_CX - r, SKY_CY - r, 2 * r, 2 * r,
                            0x10161c);
      lv_obj_set_style_bg_opa(c, k == 0 ? LV_OPA_COVER : LV_OPA_TRANSP, 0);
      lv_obj_set_style_bg_color(c, lv_color_hex(0x16222c), 0);
      lv_obj_set_style_radius(c, LV_RADIUS_CIRCLE, 0);
      lv_obj_set_style_border_width(c, 1, 0);
      lv_obj_set_style_border_color(c, lv_color_hex(0x3a5060), 0);
    }

  gps_box(kv, SKY_CX - SKY_R, SKY_CY, 2 * SKY_R, 1, 0x2a3a48);
  gps_box(kv, SKY_CX, SKY_CY - SKY_R, 1, 2 * SKY_R, 0x2a3a48);
  {
    static const char *nesw = "NESW";
    static const int dx[4] = { 0, 1, 0, -1 }, dy[4] = { -1, 0, 1, 0 };
    for (int k = 0; k < 4; k++)
      {
        lv_obj_t *l = gps_label(kv, &lv_font_montserrat_14, 0x90a0b0);
        lv_label_set_text_fmt(l, "%c", nesw[k]);
        lv_obj_set_pos(l, SKY_CX + dx[k] * (SKY_R + 10) - 4,
                       SKY_CY + dy[k] * (SKY_R + 10) - 8);
      }
  }

  for (int p = 1; p < GNAV_NSAT; p++)
    {
      g_gu.dot[p] = gps_box(kv, 0, 0, 24, 24, 0x4a5868);
      lv_obj_set_style_radius(g_gu.dot[p], LV_RADIUS_CIRCLE, 0);
      g_gu.dotlbl[p] = gps_label(g_gu.dot[p], &lv_font_montserrat_14,
                                 0xffffff);
      lv_label_set_text_fmt(g_gu.dotlbl[p], "%d", p);
      lv_obj_center(g_gu.dotlbl[p]);
      lv_obj_add_flag(g_gu.dot[p], LV_OBJ_FLAG_HIDDEN);
    }

  g_gu.skyinfo = gps_label(kv, &lv_font_montserrat_14, 0xb0bcc8);
  lv_obj_set_pos(g_gu.skyinfo, 252, 84);
  {
    static const char *what[3] =
    {
      "used in the fix", "tracked", "not tracked"
    };

    static const uint32_t cols[3] =
    {
      0x30c060, 0xe0b020, 0x4a5868
    };

    for (int k = 0; k < 3; k++)
      {
        lv_obj_t *b = gps_box(kv, 252, 148 + 22 * k, 14, 14, cols[k]);
        lv_obj_set_style_radius(b, LV_RADIUS_CIRCLE, 0);
        lv_obj_t *l = gps_label(kv, &lv_font_montserrat_14, 0xb0bcc8);
        lv_label_set_text(l, what[k]);
        lv_obj_set_pos(l, 274, 146 + 22 * k);
      }

    lv_obj_t *l = gps_label(kv, &lv_font_montserrat_14, 0x708090);
    lv_label_set_text(l, "centre = overhead\nedge = horizon");
    lv_obj_set_pos(l, 252, 222);
  }

  /* Position view */

  lv_obj_t *pv = g_gu.view[4];
  g_gu.posbig = gps_label(pv, &lv_font_montserrat_24, 0xffffff);
  lv_obj_set_pos(g_gu.posbig, 14, 74);
  g_gu.posinfo = gps_label(pv, &lv_font_montserrat_16, 0xb0bcc8);
  lv_obj_set_style_text_line_space(g_gu.posinfo, 3, 0);
  lv_obj_set_pos(g_gu.posinfo, 14, 140);

  g_gu.tourbadge = lv_button_create(scr);
  lv_obj_set_size(g_gu.tourbadge, 96, 22);
  lv_obj_align(g_gu.tourbadge, LV_ALIGN_TOP_RIGHT, -104, 44);
  lv_obj_set_style_bg_color(g_gu.tourbadge, lv_color_hex(0x2f7fd0), 0);
  lv_obj_set_style_pad_all(g_gu.tourbadge, 0, 0);
  lv_obj_set_style_radius(g_gu.tourbadge, 3, 0);
  lv_obj_add_event_cb(g_gu.tourbadge, tour_badge_cb, LV_EVENT_CLICKED, NULL);
  {
    lv_obj_t *l = lv_label_create(g_gu.tourbadge);
    lv_obj_set_style_text_font(l, &lv_font_montserrat_14, 0);
    lv_label_set_text(l, "TOUR " LV_SYMBOL_STOP);
    lv_obj_center(l);
  }

  lv_obj_add_flag(g_gu.tourbadge, LV_OBJ_FLAG_HIDDEN);

  gps_show(0);
  lv_obj_move_foreground(g_homebtn);
  lv_timer_t *t = owned_timer(scr, gps_tick, 500, NULL);
  gps_tick(t);
  owned_timer(scr, globe_frame, 50, NULL);
  owned_timer(scr, zoom_frame, 50, NULL);
}

#endif /* CONFIG_EXAMPLES_NUVIGPS */

/****************************************************************************
 * Widgets demo
 ****************************************************************************/

static void open_widgets(void)
{
#if LV_USE_DEMO_WIDGETS
  app_screen(lv_color_white());
  lv_demo_widgets();
  lv_obj_move_foreground(g_homebtn);
#endif
}

/****************************************************************************
 * Home screen
 ****************************************************************************/

static lv_obj_t *g_toast;

static void toast_hide(lv_timer_t *t)
{
  lv_obj_add_flag(g_toast, LV_OBJ_FLAG_HIDDEN);
}

static void __attribute__((unused)) open_soon(void)
{
  lv_obj_remove_flag(g_toast, LV_OBJ_FLAG_HIDDEN);
  lv_timer_t *t = lv_timer_create(toast_hide, 1500, NULL);
  lv_timer_set_repeat_count(t, 1);
}

struct tile_s
{
  const char *icon;
  const char *name;
  uint32_t    color;
  void      (*open)(void);
};

static const struct tile_s g_tiles[] =
{
  { LV_SYMBOL_EDIT,      "Paint",       0xe0603a, open_paint },
  { LV_SYMBOL_IMAGE,     "Widgets",     0x3a7be0, open_widgets },
#ifdef CONFIG_EXAMPLES_NUVIGPS
  { LV_SYMBOL_GPS,       "GPS",         0x2fa66a, open_gps },
#else
  { LV_SYMBOL_GPS,       "Touch test",  0x2fa66a, open_touchtest },
#endif
  { LV_SYMBOL_SETTINGS,  "System",      0x7a5ad0, open_sysinfo },
  { LV_SYMBOL_DRIVE,     "Files",       0x2a8fa0, open_files },
  { LV_SYMBOL_PLUS,      "Calibrate",   0xc08a20, open_calibrate },
};

static void tile_cb(lv_event_t *e)
{
  const struct tile_s *t = lv_event_get_user_data(e);

  snd_click();
  t->open();
}

/****************************************************************************
 * Sound (/dev/audio0), status (/dev/power, RTC), power key
 ****************************************************************************/

static int g_audio = -1;
static int g_utcoff_min;                 /* from /mnt/sd/utcoff */
static lv_obj_t *g_bat;

static void snd_open(void)
{
  if (g_audio < 0)
    {
      g_audio = open("/dev/audio0", O_WRONLY);
    }
}

static void snd_setvol(int v)
{
  g_volume = v;
  snd_open();
  if (g_audio >= 0)
    {
      ioctl(g_audio, PCMIOC_SETVOL, (unsigned long)v);
    }
}

/* Synthesize n samples of a decaying sine (fixed point, no libm). */

static void snd_tone(int16_t *buf, int n, int hz, int amp)
{
  /* phase step in 1/65536 turns at 16 kHz; quarter-wave via parabola */

  uint32_t ph = 0;
  uint32_t step = (uint32_t)((uint64_t)hz * 65536 / 16000);

  for (int i = 0; i < n; i++)
    {
      int32_t x = (int32_t)(ph & 0xffff) - 32768;    /* -32768..32767 */
      int32_t y = (x * (32768 - (x < 0 ? -x : x))) >> 13;   /* ~sin */
      int32_t env = amp * (n - i) / n;

      buf[i] = (int16_t)(-(y * env) >> 15);
      ph += step;
    }
}

static void snd_play(const int16_t *buf, int n)
{
  if (g_playing || g_volume == 0)
    {
      return;
    }

  snd_open();
  if (g_audio >= 0)
    {
      ioctl(g_audio, PCMIOC_SETRATE, 16000);
      write(g_audio, buf, n * 2);
    }
}

static void snd_click(void)
{
  static int16_t click[240];               /* 15 ms */
  static bool made;

  if (!made)
    {
      snd_tone(click, 240, 1800, 9000);
      made = true;
    }

  snd_play(click, 240);
}

static void snd_melody(void)
{
  static const int notes[4] = { 523, 659, 784, 1047 };   /* C E G C */
  static int16_t mel[4 * 2400];                           /* 4 x 150 ms */

  for (int k = 0; k < 4; k++)
    {
      snd_tone(mel + k * 2400, 2400, notes[k], 12000);
    }

  snd_play(mel, 4 * 2400);
}

static bool power_read(int *pct, int *ext, unsigned long *presses,
                       unsigned long *longs, int *mv)
{
  char buf[128] = { 0 };
  int fd = open("/dev/power", O_RDONLY);
  bool ok = false;

  if (fd >= 0)
    {
      if (read(fd, buf, sizeof(buf) - 1) > 0)
        {
          int key;
          int chg;

          ok = sscanf(buf, "bat_mv=%d bat_pct=%d ext=%d chg_ma=%d key=%d "
                      "presses=%lu longs=%lu", mv, pct, ext, &chg, &key,
                      presses, longs) == 7;
        }

      close(fd);
    }

  return ok;
}

static void utcoff_load(void)
{
  char buf[16] = { 0 };
  int fd = open("/mnt/sd/utcoff", O_RDONLY);

  if (fd >= 0)
    {
      if (read(fd, buf, sizeof(buf) - 1) > 0)
        {
          g_utcoff_min = atoi(buf);
        }

      close(fd);
    }
}

/* Screen off/on with the power key; a tap on the dark screen wakes it. */

static lv_obj_t *g_blank;
static lv_obj_t *g_visual_fade;
static lv_timer_t *g_visual_fade_timer;
static uint32_t g_visual_fade_at;
static bool g_visual_wake_requested;
static void screen_fade_cancel(void)
{
  if(g_visual_fade_timer){lv_timer_delete(g_visual_fade_timer);g_visual_fade_timer=NULL;}
  if(g_visual_fade)lv_obj_add_flag(g_visual_fade,LV_OBJ_FLAG_HIDDEN);
}

static void screen_on(void)
{
  if(g_blank||g_visual_fade_timer)g_visual_wake_requested=true;
  screen_fade_cancel();
  int fd = open("/dev/backlight", O_WRONLY);

  if (fd >= 0)
    {
      write(fd, "on", 2);
      close(fd);
    }

  if (g_blank != NULL)
    {
      lv_obj_delete_async(g_blank);
      g_blank = NULL;
    }
}

static void blank_cb(lv_event_t *e)
{
  screen_on();
}

static void screen_off(void)
{
  screen_fade_cancel();
  int fd = open("/dev/backlight", O_WRONLY);

  if (fd >= 0)
    {
      write(fd, "off", 3);
      close(fd);
    }

  if (g_blank == NULL)
    {
      g_blank = lv_obj_create(lv_layer_top());
      lv_obj_remove_style_all(g_blank);
      lv_obj_set_size(g_blank, SCR_W, SCR_H);
      lv_obj_add_flag(g_blank, LV_OBJ_FLAG_CLICKABLE);
      lv_obj_add_event_cb(g_blank, blank_cb, LV_EVENT_CLICKED, NULL);
    }
}

/* Short, cancellable fade only for the ordinary screen-off action.
 * Hard power-off and restart behavior are unchanged. */
static void screen_fade_tick(lv_timer_t *t)
{
  (void)t;uint32_t elapsed=lv_tick_get()-g_visual_fade_at;
  if(elapsed>=360u){screen_off();return;}
  lv_obj_set_style_bg_opa(g_visual_fade,(lv_opa_t)(elapsed*255u/360u),0);
}
static void screen_off_animated(void)
{
  if(g_blank||g_visual_fade_timer)return;
  if(lv_screen_active()!=g_home){screen_off();return;}
  if(!g_visual_fade){g_visual_fade=lv_obj_create(lv_layer_top());lv_obj_remove_style_all(g_visual_fade);lv_obj_set_size(g_visual_fade,SCR_W,SCR_H);lv_obj_set_pos(g_visual_fade,0,0);lv_obj_set_style_bg_color(g_visual_fade,lv_color_hex(0),0);lv_obj_remove_flag(g_visual_fade,LV_OBJ_FLAG_CLICKABLE);lv_obj_remove_flag(g_visual_fade,LV_OBJ_FLAG_SCROLLABLE);}
  lv_obj_move_foreground(g_visual_fade);lv_obj_set_style_bg_opa(g_visual_fade,LV_OPA_TRANSP,0);lv_obj_remove_flag(g_visual_fade,LV_OBJ_FLAG_HIDDEN);
  g_visual_fade_at=lv_tick_get();g_visual_fade_timer=lv_timer_create(screen_fade_tick,40,NULL);
  if(!g_visual_fade_timer)screen_off();
}
static void power_cb(lv_event_t *e);

static void powerkey_tick(lv_timer_t *t)
{
  static unsigned long last_p;
  static unsigned long last_l;
  static bool init;
  unsigned long p;
  unsigned long l;
  int pct;
  int ext;
  int mv;

  if (!power_read(&pct, &ext, &p, &l, &mv))
    {
      return;
    }

  if (!init)
    {
      last_p = p;
      last_l = l;
      init = true;
      return;
    }

  if (l != last_l)                       /* long press: menu */
    {
      last_l = l;
      screen_on();
      power_cb(NULL);
    }
  else if (p != last_p)                  /* short press: screen off/on */
    {
      if (g_blank != NULL || g_visual_fade_timer)
        {
          screen_on();
        }
      else
        {
          screen_off_animated();
        }
    }

  last_p = p;
}

static void clock_tick(lv_timer_t *t)
{
  static int n;
  time_t now = time(NULL);
  int pct;
  int ext;
  int mv;
  unsigned long p;
  unsigned long l;

  if ((n++ % 60) == 0)
    {
      utcoff_load();
    }

  if (now > 1700000000)                  /* RTC set (after 2023) */
    {
      struct tm tm;
      time_t loc = now + g_utcoff_min * 60;

      gmtime_r(&loc, &tm);
      lv_label_set_text_fmt(g_clock, "%02d:%02d", tm.tm_hour, tm.tm_min);
    }
  else
    {
      uint32_t s = uptime_s();

      lv_label_set_text_fmt(g_clock, LV_SYMBOL_REFRESH " up %lu:%02lu:%02lu",
                            (unsigned long)(s / 3600),
                            (unsigned long)(s / 60 % 60),
                            (unsigned long)(s % 60));
    }

  if (g_bat != NULL && power_read(&pct, &ext, &p, &l, &mv))
    {
      const char *sym = pct > 85 ? LV_SYMBOL_BATTERY_FULL :
                        pct > 60 ? LV_SYMBOL_BATTERY_3 :
                        pct > 35 ? LV_SYMBOL_BATTERY_2 :
                        pct > 12 ? LV_SYMBOL_BATTERY_1 :
                                   LV_SYMBOL_BATTERY_EMPTY;

      lv_label_set_text_fmt(g_bat, "%s%s %d%%", ext ? LV_SYMBOL_CHARGE " " :
                            "", sym, pct);
      lv_obj_set_style_text_color(g_bat, pct <= 12 && !ext ?
                                  lv_color_hex(0xff5050) :
                                  lv_color_hex(0xa0a8b0), 0);
      lv_obj_align_to(g_bat, g_clock, LV_ALIGN_OUT_LEFT_MID, -14, 0);
    }
}

static void restart_cb(lv_event_t *e)
{
  printf("home: restarting (watchdog reset)\n");
  usleep(100000);
  boardctl(BOARDIOC_RESET, 0);
}

static void msgbox_close_cb(lv_event_t *e)
{
  lv_msgbox_close(lv_event_get_user_data(e));
}

static void screen_off_cb(lv_event_t *e)
{
  lv_msgbox_close(lv_event_get_user_data(e));
  screen_off_animated();
}

static void power_cb(lv_event_t *e)
{
  lv_obj_t *mb = lv_msgbox_create(NULL);
  lv_obj_t *b;

  lv_msgbox_add_title(mb, LV_SYMBOL_POWER " Power");
  lv_msgbox_add_text(mb, "Restart returns to the USB monitor.\n"
                         "(Hold the power button 15 s to switch off.)");
  b = lv_msgbox_add_footer_button(mb, "Cancel");
  lv_obj_add_event_cb(b, msgbox_close_cb, LV_EVENT_CLICKED, mb);
  b = lv_msgbox_add_footer_button(mb, "Screen off");
  lv_obj_add_event_cb(b, screen_off_cb, LV_EVENT_CLICKED, mb);
  b = lv_msgbox_add_footer_button(mb, "Restart");
  lv_obj_set_style_bg_color(b, lv_palette_main(LV_PALETTE_RED), 0);
  lv_obj_add_event_cb(b, restart_cb, LV_EVENT_CLICKED, NULL);
  lv_obj_set_width(mb, 400);
  lv_obj_center(mb);
}


/* NOVA_BUDDY_V02 */


/* NOVA_TELEMETRY_V032 */


/* NOVA_REACTIVE_V035 */

static lv_obj_t *nova_mouth;
/* v1.2 face layout: scale (per mille) and pivot position; pixel style in coding mode. */
static int nova_lay_s=1000,nova_lay_x=240,nova_lay_y=104;
static bool nova_pixel,nova_compact;
static void nova_set_face_color(uint32_t color);


static pthread_mutex_t nova_stats_lock =
  PTHREAD_MUTEX_INITIALIZER;

static bool nova_pending;
static unsigned int nova_cpu;
static unsigned int nova_gpu;
static unsigned int nova_ram;

static bool nova_pct(const char *p, unsigned int *out)
{
  unsigned int n = 0;
  unsigned int digits = 0;

  while (*p)
    {
      if (*p < '0' || *p > '9' || ++digits > 3)
        return false;

      n = n * 10 + (*p++ - '0');
    }

  if (!digits || n > 100)
    return false;

  *out = n;
  return true;
}


/* NOVA_SOCIAL_V040 */
/* All LVGL and audio work stays on the launcher thread. Commands only
 * update the mailbox under the existing telemetry mutex. */
enum nova_state_e { N_IDLE, N_THINKING, N_CODING, N_RUNNING, N_TESTING,
                    N_WAITING, N_SPEAKING, N_SUCCESS, N_WARNING, N_ERROR,
                    N_SLEEP, N_WAKE, N_LISTENING, N_OFFLINE };
static const char * const nova_names[] = {
  "idle", "thinking", "coding", "running", "testing", "waiting",
  "speaking", "success", "warning", "error", "sleep", "wake",
  "listening", "offline"
};
#include "nova_agent_face.h"
#include "nova_motion.h"
/* v0.9.8 motion state: springs for the face geometry, one active reaction. */
static struct nova_spring nova_sp_h, nova_sp_w, nova_sp_curve, nova_sp_mw, nova_sp_lift, nova_sp_er, nova_sp_pr;
static int nova_react_kind=NR_NONE, nova_react_last_state=-1, nova_eye_r_shown=-1, nova_pupil_r_shown=-1, nova_feature_shown=-1;
static uint32_t nova_react_at, nova_fps_sampled, nova_fps_alert_at, nova_win_at, nova_win_fx;
static struct nova_fps_watch nova_fpsw;
static int nova_fps_flash_shown=-1;
static unsigned nova_sweat_opa=999u;
static unsigned nova_zzz_opa[3]={999u,999u,999u};
static void nova_react_start(int kind, uint32_t now) { nova_react_kind=kind; nova_react_at=now; }
static int nova_hand_kind=NG_NONE;
static uint32_t nova_hand_at, nova_love_fx, nova_dance_fx;
static void nova_gesture_start(int g, uint32_t now) { nova_hand_kind=g; nova_hand_at=now; }
static bool nova_reacting(int kind, uint32_t now)
{ return nova_react_kind==kind && now-nova_react_at<nova_reaction_length(kind); }
/* Frame timing for "home visual perf" (render = one LVGL refresh incl. flush). */
static uint32_t perf_frames, perf_sum_us, perf_max_us, perf_logic_max_us, perf_refr_start;
static uint32_t perf_us(void){struct timespec t;clock_gettime(CLOCK_MONOTONIC,&t);return (uint32_t)t.tv_sec*1000000u+(uint32_t)(t.tv_nsec/1000);}
#include "nova_emotion.h"
#include "nova_visual.h"
static struct nova_visual_config vis_cfg={{0,100,100,0,1,1,100,1,100,100,0}},vis_pending;
static bool vis_config_pending;
static int vis_activity_pending=-1,vis_effect_pending=-1,vis_voice_pending=-1,vis_alert_pending=-1;
static unsigned vis_music_pending,vis_activity,vis_host_activity,vis_music_level,vis_audio_level;
static unsigned vis_voice_state,vis_alert;
static uint32_t vis_voice_at,vis_activity_at,vis_alert_at;
/* PCM envelope is published by audio worker under stats lock. */
static uint8_t vis_envelope[200];
static unsigned vis_envelope_n;
static uint32_t vis_audio_start;
static uint32_t vis_clock_ms(void){struct timespec t;clock_gettime(CLOCK_MONOTONIC,&t);return (uint32_t)t.tv_sec*1000u+(uint32_t)t.tv_nsec/1000000u;}
static int nova_event = -1, nova_agent_pending = -1, nova_mute_request = -1;
/* Shell writes only the mailbox. UI thread owns animation and expiry. */
static int nova_mood_pending = -1;
static int nova_mood = NM_HAPPY;
static bool nova_mood_valid;
static uint32_t nova_mood_at;
static int nova_state = N_IDLE;
static bool nova_muted, nova_online, nova_touching, nova_touched;
static bool nova_blinking;
static uint32_t nova_last_rx, nova_state_at, nova_touch_at, nova_start;
static uint32_t nova_next_blink, nova_blink_at, nova_next_gaze;
static uint32_t nova_last_frame, nova_last_sound,vis_screen_wake_at;
static uint32_t nova_rng = 0x4ab127d3u;
static int nova_gx, nova_gy, nova_tx, nova_ty, nova_finger_x, nova_finger_y;
static int nova_h=12, nova_w=76, nova_lift, nova_curve=10, nova_mw=48;
static int nova_agent=NA_NONE, nova_face_agent_shown=-1;
static lv_obj_t *nova_face, *nova_cut;
static lv_obj_t *nova_ring[2], *nova_iris[2], *nova_brow[2], *nova_browcut[2];
static lv_obj_t *nova_cheek[2];
static lv_obj_t *nova_hand[6], *nova_zzz_label[3];
static lv_obj_t *nova_glint[2][2], *nova_dot[3], *nova_scan;
static lv_obj_t *nova_heart[2][3], *nova_note[2][2], *nova_okring;
static lv_obj_t *nova_conf[16], *nova_sweat_drop;
static uint32_t nova_success_fx;
static uint32_t nova_color=0xf5f7fa;

static int nova_limit(int v, int lo, int hi)
{ return v < lo ? lo : v > hi ? hi : v; }
static int nova_approach(int v, int t)
{ int d=t-v; return d>=-3 && d<=3 ? t : v+d/3; }
static uint32_t nova_random(void)
{
  nova_rng ^= nova_rng << 13; nova_rng ^= nova_rng >> 17;
  nova_rng ^= nova_rng << 5; return nova_rng;
}
static void nova_paint(lv_obj_t *o, uint32_t color)
{ lv_obj_set_style_bg_color(o, lv_color_hex(color), 0); }
static lv_obj_t *nova_shape(lv_obj_t *parent, uint32_t color)
{
  lv_obj_t *o=lv_obj_create(parent);
  lv_obj_set_style_pad_all(o,0,0);
  lv_obj_set_style_border_width(o,0,0);
  lv_obj_set_style_shadow_width(o,0,0);
  lv_obj_set_style_radius(o,LV_RADIUS_CIRCLE,0);
  lv_obj_set_style_bg_opa(o,LV_OPA_COVER,0);
  nova_paint(o,color);
  lv_obj_remove_flag(o,LV_OBJ_FLAG_SCROLLABLE);
  lv_obj_remove_flag(o,LV_OBJ_FLAG_CLICKABLE);
  return o;
}
static void nova_rect(lv_obj_t *o, int x, int y, int w, int h)
{
  int l=x-w/2,t=y-h/2;
  if(lv_obj_get_width(o)!=w || lv_obj_get_height(o)!=h) lv_obj_set_size(o,w,h);
  if(lv_obj_get_x(o)!=l || lv_obj_get_y(o)!=t) lv_obj_set_pos(o,l,t);
}
static void nova_show(lv_obj_t *o, bool show)
{
  bool hidden=lv_obj_has_flag(o,LV_OBJ_FLAG_HIDDEN);
  if(show && hidden) lv_obj_remove_flag(o,LV_OBJ_FLAG_HIDDEN);
  else if(!show && !hidden) lv_obj_add_flag(o,LV_OBJ_FLAG_HIDDEN);
}
static void nova_set_face_color(uint32_t color)
{
  if(color==nova_color) return;
  nova_color=color;
  for(int i=0;i<2;i++)
    {
      if(nova_ring[i])
        {
          nova_paint(nova_ring[i],color);
          lv_obj_set_style_bg_grad_color(nova_ring[i],lv_color_hex(nova_visual_dim(color,72u)),0);
          lv_obj_set_style_bg_grad_dir(nova_ring[i],nova_pixel?LV_GRAD_DIR_NONE:LV_GRAD_DIR_VER,0);
        }
      if(nova_brow[i]) nova_paint(nova_brow[i],color);
    }
  if(nova_mouth) nova_paint(nova_mouth,color);
  for(int i=0;i<6;i++) if(nova_hand[i]) nova_paint(nova_hand[i],color);
  if(nova_okring) lv_obj_set_style_border_color(nova_okring,lv_color_hex(color),0);
  for(int i=0;i<3;i++) if(nova_dot[i]) nova_paint(nova_dot[i],color);
  if(nova_scan) nova_paint(nova_scan,color);
}
/* Short original robot chirps. Reuse the stock PCM path and volume.
 * At most 150 ms of samples; no sounds on recurring telemetry updates. */
static void nova_sound(int state)
{
  static int16_t pcm[2400];
  int notes[3]={0,0,0}; int n=0;
  uint32_t now=lv_tick_get();
  if(nova_muted || (nova_last_sound && now-nova_last_sound<350u)) return;
  switch(state)
    {
      case N_WAKE: notes[0]=660;notes[1]=880;notes[2]=1100;n=3;break;
      case N_SUCCESS: notes[0]=784;notes[1]=1047;notes[2]=1319;n=3;break;
      case N_ERROR: notes[0]=530;notes[1]=390;notes[2]=260;n=3;break;
      case N_WARNING: case N_WAITING: notes[0]=880;notes[1]=660;n=2;break;
      case N_OFFLINE: case N_SLEEP: notes[0]=660;notes[1]=440;n=2;break;
      default: return;
    }
  nova_last_sound=now;
  for(int i=0;i<n;i++) snd_tone(pcm+i*800,800,notes[i],6000);
  snd_play(pcm,n*800);
}
static void nova_set_state(int state)
{
  if(state==N_IDLE || state==N_SLEEP || state==N_WAKE || state==N_OFFLINE)
    nova_agent=NA_NONE;
  if(nova_state==state) return;
  nova_state=state; nova_state_at=lv_tick_get();
  if(nova_face && lv_screen_active()==g_home && g_blank==NULL) nova_sound(state);
}
/* NOVA_NATIVE_V0431 */
#include "nova_native_voice.inc"

/* NOVA_HARDWARE_V041 */
/* Wire order: CPU, CPU C, GPU, GPU C, RAM, FPS, Codex 5h/week,
 * Claude 5h/week. -1 denotes unavailable. Mailbox owned by stats lock. */
static int nova_metrics[10]={-1,-1,-1,-1,-1,-1,-1,-1,-1,-1};
static lv_obj_t *nova_hw_labels[10], *nova_hw_fill[4];
static lv_obj_t *nova_coding_bar, *nova_gaming_bar, *nova_idle_bar;
static lv_obj_t *nova_reset_labels[4];
static lv_obj_t *nova_game_extra_labels[3];
static int nova_game_extra_pending[3],nova_game_extra[3]={-1,-1,-1};
static bool nova_game_extra_received;
static uint32_t nova_game_extra_at;
static int nova_reset_pending[4], nova_resets[4]={-1,-1,-1,-1};
static bool nova_reset_received;
static uint32_t nova_reset_at;
static int nova_mode_shown=-1;
/* v1.0 idle clock: time, date and weather in the idle bar (set by the Bridge). */
#include "nova_clock.h"
/* v1.1 coding statistics line (top of the coding screen) and typing keys. */
#include "nova_codestats.h"
#include "nova_tokens.h"
#include "nova_gamepanel.h"
#include "nova_idlepanel.h"
static struct nova_codestats nova_cs, nova_cs_pending;
static bool nova_cs_received;
static uint32_t nova_cs_at;                 /* tick when last received; 0 = never */
static lv_obj_t *nova_cs_dot, *nova_cs_state, *nova_cs_time, *nova_cs_cdot[4], *nova_cs_count[4], *nova_key[7];
#include "nova_font_da14.inc"
#include "nova_font_da16.inc"
static struct nova_time_sync nova_time, nova_time_pending;
static struct nova_weather nova_wx, nova_wx_pending;
static bool nova_time_received, nova_wx_received;
static lv_obj_t *nova_idle_name, *nova_clk_time, *nova_clk_wday, *nova_clk_date, *nova_wx_temp, *nova_wx_range;
static lv_obj_t *nova_wx_sun, *nova_wx_ray[4], *nova_wx_cloud[3], *nova_wx_drop[3];
static int nova_wx_kind_shown=-1;
static uint32_t nova_clk_next;
static void nova_label_set(lv_obj_t *l, const char *t) { if(l && strcmp(lv_label_get_text(l),t)) lv_label_set_text(l,t); }
static lv_obj_t *nova_bar_label(lv_obj_t *bar, const lv_font_t *f, uint32_t color, int x, int y)
{
  lv_obj_t *l=lv_label_create(bar);
  lv_obj_set_style_text_font(l,f,0); lv_obj_set_style_text_color(l,lv_color_hex(color),0);
  lv_obj_set_pos(l,x,y); lv_label_set_text(l,""); lv_obj_remove_flag(l,LV_OBJ_FLAG_CLICKABLE);
  return l;
}
static lv_obj_t *nova_bar_shape(lv_obj_t *bar, uint32_t color, int r)
{ lv_obj_t *o=nova_shape(bar,color); lv_obj_set_style_radius(o,r,0); nova_show(o,false); return o; }
/* Weather icon from a few shapes (sun, cloud puffs, drops / flakes / bolt / fog lines). */
static void nova_weather_icon(int kind)
{
  if(kind==nova_wx_kind_shown) return;
  nova_wx_kind_shown=kind;
  bool sun=kind==NW_CLEAR||kind==NW_PARTLY, cloud=kind>=NW_PARTLY&&kind!=NW_FOG, below=kind>=NW_RAIN, fog=kind==NW_FOG;
  int sx=kind==NW_PARTLY?346:360, sy=kind==NW_PARTLY?26:36, sd=kind==NW_PARTLY?16:20;
  nova_show(nova_wx_sun,sun); nova_rect(nova_wx_sun,sx,sy,sd,sd);
  for(int i=0;i<4;i++)
    {
      static const int dx[4]={0,0,-1,1}, dy[4]={-1,1,0,0};
      bool show=kind==NW_CLEAR; nova_show(nova_wx_ray[i],show);
      if(show) nova_rect(nova_wx_ray[i],sx+dx[i]*16,sy+dy[i]*16,dx[i]?6:3,dx[i]?3:6);
    }
  uint32_t cc=kind==NW_RAIN||kind==NW_THUNDER?0xaab4bc:0xd5dbe0;
  static const int cx[3]={356,370,365}, cy[3]={36,32,42}, cw[3]={18,22,36}, ch[3]={18,22,14};
  for(int i=0;i<3;i++)
    { nova_show(nova_wx_cloud[i],cloud); nova_paint(nova_wx_cloud[i],cc); if(cloud) nova_rect(nova_wx_cloud[i],cx[i],cy[i],cw[i],ch[i]); }
  for(int i=0;i<3;i++)
    {
      bool show=below||fog; nova_show(nova_wx_drop[i],show);
      if(!show) continue;
      if(fog) { nova_paint(nova_wx_drop[i],0xa9b3ba); nova_rect(nova_wx_drop[i],362,26+i*9,32,3); }
      else if(kind==NW_SNOW) { nova_paint(nova_wx_drop[i],0xffffff); nova_rect(nova_wx_drop[i],355+i*9,57+(i%2)*3,5,5); }
      else if(kind==NW_THUNDER) { nova_paint(nova_wx_drop[i],0xf4d477); nova_rect(nova_wx_drop[i],363+(i==1?4:0),53+i*5,4,7); }
      else { nova_paint(nova_wx_drop[i],0x8dd7f1); nova_rect(nova_wx_drop[i],355+i*9,57+(i%2)*3,2,8); }
    }
}
/* Called from nova_update_mode while the idle bar is visible. */
static void nova_idle_clock(uint32_t now)
{
  if((int32_t)(now-nova_clk_next)<0) return;
  nova_clk_next=now+500u;
  uint32_t ms=vis_clock_ms();
  bool clock_ok=nova_time.valid;
  nova_show(nova_idle_name,!clock_ok);
  nova_show(nova_clk_time,clock_ok); nova_show(nova_clk_wday,clock_ok); nova_show(nova_clk_date,clock_ok);
  if(clock_ok)
    {
      struct nova_civil c=nova_civil_from(nova_local_now(&nova_time,ms));
      char t[8],wd[16],dt[24];
      nova_clock_text(&c,t,sizeof t); nova_date_text(&c,nova_time.da,wd,sizeof wd,dt,sizeof dt);
      nova_label_set(nova_clk_time,t); nova_label_set(nova_clk_wday,wd); nova_label_set(nova_clk_date,dt);
    }
  bool wx=nova_weather_fresh(&nova_wx,ms);
  nova_show(nova_wx_temp,wx); nova_show(nova_wx_range,wx);
  nova_weather_icon(wx?nova_wx.kind:NW_NONE);
  if(wx)
    {
      char t[12],r[20];
      snprintf(t,sizeof t,"%d\xc2\xb0",nova_wx.temp);
      snprintf(r,sizeof r,"%d\xc2\xb0 / %d\xc2\xb0",nova_wx.high,nova_wx.low);
      nova_label_set(nova_wx_temp,t); nova_label_set(nova_wx_range,r);
    }
}
#include "nova_dual.h"
static int nova_hw_shown[10]={-2,-2,-2,-2,-2,-2,-2,-2,-2,-2};
static uint32_t nova_hw_last;
static bool nova_hw_fresh;
static bool nova_parse_metrics(const char *p,int *out)
{
  const int maxval[10]={100,150,100,150,100,9999,100,100,100,100};
  for(int i=0;i<10;i++)
    {
      int v=0,n=0;
      if(*p=='-')
        { if(p[1]!='1') return false; v=-1;p+=2; }
      else
        {
          while(*p>='0' && *p<='9')
            { if(++n>4) return false;v=v*10+(*p++-'0'); }
          if(!n || v>maxval[i]) return false;
        }
      out[i]=v;
      if(i<9) { if(*p++!=',') return false; }
      else if(*p) return false;
    }
  return true;
}
static void nova_hw_update(const int *v)
{
  char text[24];
  for(int i=0;i<10;i++)
    {
      if(!nova_hw_labels[i] || nova_hw_shown[i]==v[i]) continue;
      nova_hw_shown[i]=v[i];
      const char *suffix=(i==1 || i==3)?"\xc2\xb0":"%";
      if(i==5) suffix="";
      if(v[i]<0) snprintf(text,sizeof(text),"N/A");
      else snprintf(text,sizeof(text),"%d%s",v[i],suffix);
      lv_label_set_text(nova_hw_labels[i],text);
      uint32_t c=0xe6edf1;
      if((i==1 || i==3) && v[i]>=85) c=0xffac78;
      if(i>=6 && v[i]>=0 && v[i]<=15) c=0xffac78;
      lv_obj_set_style_text_color(nova_hw_labels[i],lv_color_hex(c),0);
      if(i>=6)
        {
          lv_obj_t *fill=nova_hw_fill[i-6];
          if(fill) { lv_obj_set_width(fill,v[i]>0?(24*v[i]+99)/100:1);nova_show(fill,v[i]>0); }
        }
    }
}
static lv_obj_t *nova_hw_label(lv_obj_t *parent,const char *text,int x,int y,int w,bool small,uint32_t color)
{
  lv_obj_t *o=lv_label_create(parent);
  lv_label_set_text(o,text);
  lv_obj_set_width(o,w);lv_obj_set_pos(o,x,y);
  lv_label_set_long_mode(o,LV_LABEL_LONG_CLIP);
  lv_obj_set_style_pad_all(o,0,0);
  lv_obj_set_style_text_letter_space(o,0,0);
#if LV_FONT_MONTSERRAT_12
  lv_obj_set_style_text_font(o,small?&lv_font_montserrat_12:&lv_font_montserrat_14,0);
#else
  (void)small;
  lv_obj_set_style_text_font(o,&lv_font_montserrat_16,0);
#endif
  lv_obj_set_style_text_align(o,LV_TEXT_ALIGN_CENTER,0);
  lv_obj_set_style_text_color(o,lv_color_hex(color),0);
  lv_obj_remove_flag(o,LV_OBJ_FLAG_CLICKABLE);
  return o;
}
static lv_obj_t *nova_mode_bar(uint32_t color)
{
  lv_obj_t *bar=nova_shape(nova_face,color);
  lv_obj_set_style_radius(bar,0,0);
  lv_obj_set_size(bar,480,73);lv_obj_set_pos(bar,0,199);
  return bar;
}
#include "nova_tokens_ui.inc"
#include "nova_gamepanel_ui.inc"
#include "nova_idlepanel_ui.inc"
#include "nova_codestats_ui.inc"
static void nova_hw_create(void)
{
  nova_idle_bar=nova_mode_bar(0x000000);
  nova_ip_box_create();
  nova_idle_name=nova_hw_label(nova_idle_bar,"N O V A",0,26,480,false,0x82919b);
  nova_clk_time=nova_bar_label(nova_idle_bar,&lv_font_montserrat_24,0xf2f4f6,16,8);
  lv_obj_set_style_transform_scale(nova_clk_time,410,0);          /* ~38 px digits from the 24 px font */
  lv_obj_set_style_transform_pivot_x(nova_clk_time,0,0); lv_obj_set_style_transform_pivot_y(nova_clk_time,0,0);
  nova_clk_wday=nova_bar_label(nova_idle_bar,&nova_font_da14,0x9caab5,150,12);
  nova_clk_date=nova_bar_label(nova_idle_bar,&nova_font_da16,0xe6edf1,150,33);
  nova_wx_sun=nova_bar_shape(nova_wx_box,0xf4d477,LV_RADIUS_CIRCLE);
  for(int i=0;i<4;i++) nova_wx_ray[i]=nova_bar_shape(nova_wx_box,0xf4d477,1);
  for(int i=0;i<3;i++) nova_wx_cloud[i]=nova_bar_shape(nova_wx_box,0xd5dbe0,i==2?7:LV_RADIUS_CIRCLE);
  for(int i=0;i<3;i++) nova_wx_drop[i]=nova_bar_shape(nova_wx_box,0x8dd7f1,1);
  nova_wx_temp=nova_bar_label(nova_wx_box,&lv_font_montserrat_24,0xf2f4f6,396,10);
  nova_wx_range=nova_bar_label(nova_wx_box,&lv_font_montserrat_12,0x9caab5,396,42);
  nova_show(nova_clk_time,false); nova_show(nova_clk_wday,false); nova_show(nova_clk_date,false);
  nova_show(nova_wx_temp,false); nova_show(nova_wx_range,false);
  /* v1.2.1: hardware in one thin line: "CPU 34% 62°  GPU 97% 71°  RAM 58%  VRAM 72%".
   * FPS and 1% low moved to the big number in the right half. */
  nova_gaming_bar=nova_mode_bar(0x161310);
  lv_obj_set_size(nova_gaming_bar,480,24);lv_obj_set_pos(nova_gaming_bar,0,248);
  {
    static const int capx[3]={4,128,252};
    static const char *const caps[3]={"CPU","GPU","RAM"};
    for(int i=0;i<3;i++) nova_hw_label(nova_gaming_bar,caps[i],capx[i],5,34,true,0xac9f95);
    static const int valx[5]={38,80,162,204,286};
    for(int i=0;i<5;i++) nova_hw_labels[i]=nova_hw_label(nova_gaming_bar,"N/A",valx[i],5,42,true,0xe6edf1);
  }
  nova_game_extra_labels[0]=nova_hw_label(nova_gaming_bar,"--",340,5,136,true,0xd3c0ae);
  nova_hw_labels[5]=nova_gm_fps_create();
  nova_game_extra_labels[1]=nova_gm_low_create();
  nova_game_extra_labels[2]=nova_hw_label(nova_gaming_bar,"",0,0,1,true,0x000000);
  nova_show(nova_game_extra_labels[2],false);
  /* v1.2: usage in one thin line: "CODEX 5H 42% [==] 7D 10% [=]  CLAUDE ..." */
  nova_coding_bar=nova_mode_bar(0x10181c);
  lv_obj_set_size(nova_coding_bar,480,24);lv_obj_set_pos(nova_coding_bar,0,248);
  for(int i=0;i<2;i++)
    {
      int x=i*240;
      uint32_t c=i==0?0x85d9b1:0xe1ad87;
      nova_hw_label(nova_coding_bar,i==0?"CODEX":"CLAUDE",x+4,5,56,true,c);
      for(int j=0;j<2;j++)
        {
          int k=i*2+j, left=x+60+j*88;
          nova_hw_label(nova_coding_bar,j==0?"5H":"7D",left,5,22,true,0xa0adb4);
          nova_hw_labels[6+k]=nova_hw_label(nova_coding_bar,"N/A",left+22,5,38,true,0xe6edf1);
          lv_obj_t *track=nova_shape(nova_coding_bar,0x303638);
          lv_obj_set_style_radius(track,0,0);
          lv_obj_set_size(track,24,4);lv_obj_set_pos(track,left+62,10);
          nova_hw_fill[k]=nova_shape(nova_coding_bar,c);
          lv_obj_set_style_radius(nova_hw_fill[k],0,0);
          lv_obj_set_size(nova_hw_fill[k],1,4);lv_obj_set_pos(nova_hw_fill[k],left+62,10);
          nova_show(nova_hw_fill[k],false);
          /* v1.2.4: reset countdown takes turns with "42% [==]" in the same 64 px
           * (opaque, so it covers the value and the mini bar underneath). */
          nova_reset_labels[k]=nova_hw_label(nova_coding_bar,"",left+22,4,64,true,0xd8c9a0);
          lv_obj_set_style_bg_color(nova_reset_labels[k],lv_color_hex(0x10181c),0);
          lv_obj_set_style_bg_opa(nova_reset_labels[k],LV_OPA_COVER,0);
          lv_obj_set_style_pad_top(nova_reset_labels[k],1,0);
          lv_obj_set_height(nova_reset_labels[k],17);
          nova_show(nova_reset_labels[k],false);
        }
    }
  nova_show(nova_coding_bar,false);nova_show(nova_gaming_bar,false);
  nova_cs_create();
  nova_tok_create();
  nova_gm_create();
  nova_ip_create();
}
static void nova_update_mode(uint32_t now)
{
  int mode=nova_dual_mode(nova_online,vis_activity);
  if(mode!=nova_mode_shown)
    {
      nova_mode_shown=mode;
      nova_show(nova_idle_bar,mode==VA_DESKTOP);
      nova_show(nova_coding_bar,mode==VA_CODING || mode==VA_DESKTOP);   /* v1.2.2: usage line in idle too */
      nova_show(nova_gaming_bar,mode==VA_GAMING);
      nova_clk_next=0;
    }
  if(mode==VA_DESKTOP) nova_idle_clock(now);
  if(mode==VA_GAMING){
    const char *names[]={"VRAM","1% LOW","TIME"};
    for(int i=0;i<3;i++) {char t[32];int v=now-nova_game_extra_at<20000u?nova_game_extra[i]:-1;
      if(v<0) snprintf(t,sizeof(t),"%s --",names[i]);
      else if(i==0) snprintf(t,sizeof(t),"%s %d%%",names[i],v);
      else if(i==2) snprintf(t,sizeof(t),"%s %dh %02dm",names[i],v/60,v%60);
      else snprintf(t,sizeof(t),"%s %d",names[i],v);
      if(nova_game_extra_labels[i] && strcmp(lv_label_get_text(nova_game_extra_labels[i]),t))lv_label_set_text(nova_game_extra_labels[i],t);
    }
  }
  nova_cs_update(now,mode==VA_CODING);
  nova_tok_update(now);
  nova_gm_update(now,mode==VA_GAMING);
  nova_ip_update(now,mode==VA_DESKTOP);
  /* v1.2.4: the usage line shows in coding and desktop mode; every 5 s each
   * "5H 42% [==]" turns into "5H <refresh> 2t13m" (time until that quota
   * resets) for 5 s. A quota without a fresh countdown keeps its percent. */
  bool usage=mode==VA_CODING || mode==VA_DESKTOP;
  bool turn=usage && ((now/5000u)&1u);
  bool da=nova_time.valid?nova_time.da:true;
  static int last[4]={-2,-2,-2,-2},last_da=-1;
  if(da!=last_da){last_da=da;for(int i=0;i<4;i++)last[i]=-2;}
  for(int i=0;i<4;i++)
    {
      int mins=usage?nova_reset_remaining(nova_resets[i],now-nova_reset_at):-1;
      nova_show(nova_reset_labels[i],turn && mins>=0);
      if(mins==last[i] || mins<0) continue;
      last[i]=mins;
      const char *h=da?"t":"h";
      char buf[32];
      if(mins>=1440) snprintf(buf,sizeof(buf),LV_SYMBOL_REFRESH " %dd%d%s",mins/1440,(mins%1440)/60,h);
      else if(mins>=60) snprintf(buf,sizeof(buf),LV_SYMBOL_REFRESH " %d%s%02dm",mins/60,h,mins%60);
      else snprintf(buf,sizeof(buf),LV_SYMBOL_REFRESH " %dm",mins);
      lv_label_set_text(nova_reset_labels[i],buf);
    }
}
#include "nova_visual_ui.inc"
#include "nova_touch_ui.inc"
static void nova_apply_stats(void)
{
  bool pending; int ev,agent,mute,mood; int readings[10];
  uint32_t now=lv_tick_get();
  pthread_mutex_lock(&nova_stats_lock);
  pending=nova_pending; nova_pending=false;
  if(pending) memcpy(readings,nova_metrics,sizeof(readings));
  ev=nova_event; nova_event=-1;
  agent=nova_agent_pending; nova_agent_pending=-1;
  mute=nova_mute_request; nova_mute_request=-1;
  mood=nova_mood_pending; nova_mood_pending=-1;
  if(vis_config_pending){if(nt_theme_from!=(int)vis_pending.v[V_THEME]){nt_theme=-1;nt_theme_from=(int)vis_pending.v[V_THEME];}vis_cfg=vis_pending;if(nt_theme>=0)vis_cfg.v[V_THEME]=(unsigned)nt_theme;vis_config_pending=false;}
  if(vis_activity_pending>=0){vis_host_activity=(unsigned)vis_activity_pending;vis_music_level=vis_music_pending;vis_activity_at=now;vis_activity_pending=-1;}
  int fx=vis_effect_pending;vis_effect_pending=-1;
  if(vis_voice_pending>=0){vis_voice_state=(unsigned)vis_voice_pending;vis_voice_at=now;vis_voice_pending=-1;}
  if(vis_alert_pending>=0){vis_alert=(unsigned)vis_alert_pending;vis_alert_at=now;vis_alert_pending=-1;}
  if(nova_reset_received){memcpy(nova_resets,nova_reset_pending,sizeof(nova_resets));nova_reset_at=now;nova_reset_received=false;}
  if(nova_time_received){nova_time=nova_time_pending;nova_time_received=false;nova_clk_next=0;}
  if(nova_wx_received){nova_wx=nova_wx_pending;nova_wx_received=false;nova_clk_next=0;}
  if(nova_ds_received){nova_ds=nova_ds_pending;nova_ds_at=now?now:1u;nova_ds_received=false;}
  if(nova_gm_received){nova_gm=nova_gm_pending;nova_gm_at=now?now:1u;nova_gm_received=false;}
  if(nova_tok_received){nova_tok=nova_tok_pending;nova_tok_at=now?now:1u;nova_tok_received=false;}
  if(nova_cs_received){nova_cs=nova_cs_pending;nova_cs_at=now?now:1u;nova_cs_received=false;}
  if(nova_game_extra_received){memcpy(nova_game_extra,nova_game_extra_pending,sizeof(nova_game_extra));nova_game_extra_at=now;nova_game_extra_received=false;}
  unsigned frame=(vis_clock_ms()-vis_audio_start)/40u;
  vis_audio_level=frame<vis_envelope_n?vis_envelope[frame]:0;
  pthread_mutex_unlock(&nova_stats_lock);
  if(fx>0)vis_trigger((unsigned)fx,now);
  vis_backlight_tick(now);
  if(now-vis_activity_at>20000u){vis_host_activity=VA_DESKTOP;vis_music_level=0;}
  if(now-vis_voice_at>4000u)vis_voice_state=0;
  if(now-vis_alert_at>8000u)vis_alert=0;
  if(mute>=0) nova_muted=mute!=0;
  if(mood>=0) { nova_mood=mood; nova_mood_at=now; nova_mood_valid=true; }
  if(nova_mood_valid && now-nova_mood_at>=45000u) nova_mood_valid=false;
  if(pending)
    { nova_hw_last=now;nova_hw_fresh=true;nova_hw_update(readings); }
  else if(nova_hw_fresh && now-nova_hw_last>=20000u)
    { for(int i=0;i<10;i++) readings[i]=-1; nova_hw_update(readings);nova_hw_fresh=false; }
  if(pending || ev>=0)
    {
      nova_last_rx=now;
      if(!nova_online) { nova_online=true; if(ev<0) nova_set_state(N_WAKE); }
    }
  if(ev>=0)
    {
      if(agent>=0) nova_agent=agent;
      nova_set_state(ev);
    }
  else if(nova_online && now-nova_last_rx>=20000u)
    { nova_online=false; nova_set_state(N_OFFLINE); }
  else if((nova_state==N_SUCCESS || nova_state==N_ERROR || nova_state==N_WARNING ||
           nova_state==N_WAKE) && now-nova_state_at>5000u)
    nova_set_state(N_IDLE);
  unsigned old_activity=vis_activity;
  vis_activity=nt_mode>=0?(unsigned)nt_mode:vis_host_activity;
  if(old_activity==VA_CODING && vis_activity!=VA_CODING && ev<0 &&
     (nova_state==N_THINKING || nova_state==N_CODING || nova_state==N_RUNNING || nova_state==N_TESTING || nova_state==N_WAITING || nova_state==N_SUCCESS))
    nova_set_state(N_IDLE);
  if(nova_idle_bar) nova_update_mode(now);
  nv_tick(now);
}
static void nova_touch_cb(lv_event_t *ev)
{
  lv_event_code_t c=lv_event_get_code(ev);
  if(c==LV_EVENT_LONG_PRESSED)
    { nv_short_press=false; nt_face_valid=false; nova_touching=false; nova_touched=false; power_cb(NULL); return; }
  if(c==LV_EVENT_RELEASED || c==LV_EVENT_PRESS_LOST)
    {
      if(c==LV_EVENT_RELEASED && nv_short_press){
        uint32_t now=lv_tick_get();lv_indev_t *in=lv_indev_active();lv_point_t pt={nt_x,nt_y};if(in)lv_indev_get_point(in,&pt);
        int gesture=nt_face_valid?nt_gesture(pt.x-nt_x,pt.y-nt_y,nt_tap_at&&now-nt_tap_at<350u):NT_TAP;
        if(gesture==NT_LEFT)nt_theme_next();else if(gesture==NT_RIGHT)nt_mood=(nt_mood<0?0:(nt_mood+1)%9);
        else if(gesture==NT_UP){}else if(gesture==NT_DOWN)nt_menu_show(1);   /* v1.2.3: no + menu */
        else if(nv_stop_speech()){nt_post_ui(NT_STOP);nova_react_start(NR_STOP,now);nova_gesture_start(NG_STOP,now);nt_tap_at=0;}
        else {nv_on_tap(now);if(gesture==NT_DOUBLE){nt_post_ui(NT_TALK);nt_tap_at=0;}else nt_tap_at=now;}
      }
      nt_face_valid=false;nt_last=lv_tick_get();
      nv_short_press=false; nova_touching=false; return;
    }
  if(c!=LV_EVENT_PRESSED && c!=LV_EVENT_PRESSING) return;
  if(c==LV_EVENT_PRESSED){nv_short_press=true;nt_last=lv_tick_get();nt_sleep=false;nt_face_valid=false;}
  lv_indev_t *in=lv_indev_active();
  if(in)
    {
      lv_point_t pt; lv_indev_get_point(in,&pt);
      if(c==LV_EVENT_PRESSED){nt_x=pt.x;nt_y=pt.y;nt_face_valid=true;}
      nova_finger_x=nova_limit((pt.x-SCR_W/2)/10,-13,13);
      nova_finger_y=nova_limit((pt.y-SCR_H/2)/9,-12,12);
    }
  nova_touching=true; nova_touched=true; nova_touch_at=lv_tick_get();
  if(c==LV_EVENT_PRESSED && !nv_annoyed && !nova_muted &&
     (!nova_last_sound || nova_touch_at-nova_last_sound>=350u))
    { nova_last_sound=nova_touch_at; snd_click(); }
}
static void nova_blink(lv_timer_t *timer)
{
  (void)timer;
  if(lv_screen_active()!=g_home || g_blank!=NULL) return;
  uint32_t now=lv_tick_get();
  if(g_visual_wake_requested){vis_screen_wake_at=now;g_visual_wake_requested=false;}
  uint32_t logic_t0=perf_us();
  unsigned steps=(now-nova_last_frame+20u)/40u; if(!steps) steps=1;
  if(now-nova_last_frame>500u)
    { nova_blinking=false; nova_next_blink=now+1000u; steps=1; }
  nova_last_frame=now;
  int state=nv_ui_active?N_SPEAKING:nova_state;
  if(nt_sleep && !nv_ui_active && state!=N_ERROR && state!=N_WARNING)state=N_SLEEP;
  bool priority=state==N_ERROR||state==N_WARNING||state==N_SLEEP||state==N_OFFLINE;
  if(!nv_ui_active&&!priority){if(vis_voice_state==1)state=N_LISTENING;else if(vis_voice_state==2)state=N_THINKING;else if(state==N_LISTENING && now-nova_state_at>4000u)state=N_IDLE;}
  bool annoyed=nv_annoyed || nv_ui_annoyed;
  unsigned taps=(now-nv_taps.first<10000u && now-nv_taps.last<10000u)?nv_taps.count:0;
  if(!nv_ui_active && !annoyed && now-nv_taps.last<1500u && taps==3) state=N_WAITING;
  if(!nv_ui_active && !annoyed && now-nv_taps.last<1500u && taps==4) state=N_WARNING;
  bool happy=state==N_SUCCESS || (vis_cfg.v[V_TOUCH] && nova_touched && now-nova_touch_at<1500u);
  if(nova_touching && vis_cfg.v[V_TOUCH]) happy=true;
  if(annoyed || nv_ui_active || (taps>=3 && now-nv_taps.last<1500u)) happy=false;
  if(!happy) nova_touched=false;
  bool sleepy=state==N_SLEEP || state==N_OFFLINE;
  bool focused=state==N_THINKING || state==N_CODING || state==N_RUNNING || state==N_TESTING;
  bool surprised=state==N_WAITING || state==N_LISTENING;
  bool worried=state==N_ERROR || state==N_WARNING;
  bool agent_codex=nova_agent==NA_CODEX && state!=N_IDLE && state!=N_SLEEP &&
    state!=N_WAKE && state!=N_OFFLINE;
  bool agent_claude=nova_agent==NA_CLAUDE && state!=N_IDLE && state!=N_SLEEP &&
    state!=N_WAKE && state!=N_OFFLINE;
  const struct nova_agent_face_style *agent_style=
    nova_agent_face_style(agent_codex?NA_CODEX:agent_claude?NA_CLAUDE:NA_NONE);
  /* v0.9.8: four faces. Gaming gets its own when no agent is active. */
  /* v0.9.9: gaming wins over the Claude/Codex face; their events still arrive. */
  bool gaming_face=!annoyed && nova_online && vis_activity==VA_GAMING && !nova_touching &&
    (state==N_IDLE || state==N_RUNNING || state==N_CODING || state==N_THINKING || state==N_TESTING);
  if(gaming_face) { agent_style=&nova_gaming_face; agent_codex=false; agent_claude=false; focused=true; }
  if(state!=nova_react_last_state)
    {
      if(state==N_SUCCESS) { nova_react_start(NR_JUMP,now); nova_gesture_start(NG_OK,now); }
      else if(state==N_ERROR) { nova_react_start(NR_SHAKE,now); nova_gesture_start(NG_NO,now); }
      else if(state==N_WAITING) nova_gesture_start(NG_WAIT,now);
      nova_react_last_state=state;
    }
  /* v0.9.8 Arena: the Garmin detects FPS drops itself from the reported frame rate
   * (VE_FPS is the Bridge's high-FPS award, not a drop). */
  if(gaming_face && now-nova_fps_sampled>=1000u)
    {
      nova_fps_sampled=now;
      if(nova_fps_sample(&nova_fpsw,nova_hw_shown[5],now)) { nova_react_start(NR_WINCE,now); nova_fps_alert_at=now; }
    }
  bool fps_alert=nova_fps_alert_at && now-nova_fps_alert_at<2400u;
  bool gaming_hot=gaming_face && nova_hw_shown[3]>=85;
  if(vis_effect==VE_ACHIEVE && vis_fx_at!=nova_win_fx)
    {
      static const uint32_t ember[4]={0xffb078,0xf4d477,0xff947c,0xffe2cc}, party[4]={0x85e7c8,0xc8afff,0xf4d477,0xff947c};
      nova_win_fx=vis_fx_at; nova_win_at=now?now:1u; nova_react_start(NR_JUMP,now);
      for(int i=0;i<16;i++) nova_paint(nova_conf[i],(gaming_face?ember:party)[i%4]);
    }
  if(vis_effect==VE_SUCCESS && vis_fx_at!=nova_success_fx) { nova_success_fx=vis_fx_at; if(!nova_reacting(NR_JUMP,now)) nova_react_start(NR_JUMP,now); }
  if(vis_effect==VE_HEART && vis_fx_at!=nova_love_fx) { nova_love_fx=vis_fx_at; nova_react_start(NR_LOVE,now); }
  if(vis_effect==VE_SECRET && vis_fx_at!=nova_dance_fx) { nova_dance_fx=vis_fx_at; nova_react_start(NR_DANCE,now); }
  bool loving=nova_reacting(NR_LOVE,now) && !annoyed, dancing=nova_reacting(NR_DANCE,now) && !annoyed;
  if(loving || dancing) happy=true;
  bool stopping=nova_reacting(NR_STOP,now);
  int th=76,tw=76,curve=10,mw=48,lift=0;
  uint32_t color=0xf5f7fa;
  if(focused) { th=67; color=0x8dd7f1; }
  if(surprised) { th=88;tw=83;curve=0;mw=28; }
  if(worried) { th=58;curve=-10; color=state==N_ERROR?0xff9990:0xffcc88; }
  if(sleepy) { th=12;curve=2;mw=30;color=0x9caab5; }
  if(happy) { th=nova_touching?82:54;curve=18;mw=74;lift=-7;color=0xf5f7fa; }
  /* The mood is cosmetic: urgent states, touch and sleep retain priority.
   * Idle and speaking inherit the mood; speech retains the mouth animation. */
  int display_mood=nova_online ? (nova_mood_valid ? nova_mood : NM_HAPPY) :
    nova_local_mood(now-(nova_last_rx?nova_last_rx:nova_start));
  if(nt_mood>=0)display_mood=nt_mood;
  bool use_mood=!gaming_face && !happy && !annoyed && (state==N_IDLE || state==N_SPEAKING ||
    (state==N_OFFLINE && !nova_online && now-nova_last_rx>5000u));
  if(use_mood)
    {
      const struct nova_expression *e=&nova_expressions[display_mood];
      th=e->h;tw=e->w;curve=e->curve;mw=e->mw;lift=e->lift;color=e->color;
      focused=display_mood==NM_FOCUSED;
      worried=display_mood==NM_SAD || display_mood==NM_ANNOYED || display_mood==NM_CONCERNED;
      surprised=display_mood==NM_EXCITED;
      sleepy=display_mood==NM_TIRED || display_mood==NM_BORED;
      happy=display_mood==NM_HAPPY || display_mood==NM_EXCITED || display_mood==NM_PLAYFUL;
      if(!nova_online && state==N_OFFLINE) color=0x9caab5;
    }
  /* Agent identity changes the visual language, while the current state still
   * controls meaning. Codex is compact and technical; Claude is soft and warm. */
  if(agent_style && !annoyed && !sleepy)
    {
      tw=agent_style->eye_w;
      if(focused) th=agent_style->eye_h;
      else if(surprised) th=nova_limit(agent_style->eye_h+12,5,90);
      else if(happy) th=agent_codex?50:60;
      else if(worried) th=nova_limit(agent_style->eye_h-10,35,80);
      else th=agent_style->eye_h;
      if(!worried) color=agent_style->color;
      if(!happy && !worried && !surprised)
        { curve=agent_style->mouth_curve;mw=agent_style->mouth_w; }
    }
  if(state==N_SPEAKING) { curve=0;mw=24+(int)(vis_audio_level*vis_cfg.v[V_SPEECH]/250u); }
  if(annoyed) { th=48;tw=76;curve=nv_ui_active?0:-14;mw=nv_ui_active?24+(int)(vis_audio_level*vis_cfg.v[V_SPEECH]/250u):42; color=0xff9990; worried=true; sleepy=false; focused=false; surprised=false; }
  if(!annoyed && state==N_WAKE && now-nova_state_at<1100u)
    th=5+(int)(now-nova_state_at)*71/1100;
  if(!priority && !annoyed && !nv_ui_active && vis_screen_wake_at && now-vis_screen_wake_at<800u)th=5+(int)(now-vis_screen_wake_at)*71/800;
  if(!annoyed && state==N_SLEEP && now-nova_state_at<800u)th=76-(int)(now-nova_state_at)*64/800;
  if(!annoyed && !nv_ui_active && !priority && vis_effect==VE_SECRET && vis_cfg.v[V_OVERLAY]){unsigned phase=(now-vis_fx_at)%700u;lift-=(int)((phase<350u?phase:700u-phase)*nova_visual_motion(&vis_cfg)/2800u);curve=18;}
  if(!annoyed && !nv_ui_active && !priority && state==N_IDLE && nova_online && !nova_touching){
    if(vis_activity==VA_GAMING){focused=true;}   /* v0.9.8: shape comes from nova_gaming_face */
    else if(vis_activity==VA_CODING){color=0x8dd7f1;th=72;tw=76;focused=true;}
  }
  if(!annoyed && !nv_ui_active && !priority && state==N_IDLE && vis_activity==VA_MUSIC && nova_online)lift-=(int)(vis_music_level*nova_visual_motion(&vis_cfg)/1400u);
  if(!annoyed && !nv_ui_active && state==N_IDLE && sleepy && vis_cfg.v[V_IDLE] && nova_visual_motion(&vis_cfg) && (now-nova_start)%23000u<950u){curve=0;mw=38;}
  color=nova_visual_color(vis_cfg.v[V_THEME],color,nova_visual_light(&vis_cfg),worried||annoyed);
  /* v0.9.8 Arena focus: dimmed and quiet while you play, full colour when she reacts. */
  if(gaming_face && !fps_alert && !(nova_react_kind!=NR_NONE && now-nova_react_at<nova_reaction_length(nova_react_kind)))
    color=nova_visual_dim(color,78u);
  if(gaming_hot) th=nova_limit(th-8,20,90);
  bool idle_act=(state==N_IDLE || (state==N_OFFLINE&&!nova_online&&now-nova_last_rx>5000u)) && !annoyed && !nv_ui_active && !nova_touching && vis_cfg.v[V_IDLE] && vis_cfg.v[V_EFFECTS] && nova_visual_motion(&vis_cfg) && vis_idle_at && now-vis_idle_at<1600u;
  if(idle_act){if(vis_idle_kind==0){th=55;curve=18;}else if(vis_idle_kind==2){curve=0;mw=42;th=35;}}
  if(stopping) { curve=0; mw=30; }     /* mouth closes while acknowledging the stop */
  nova_h=nova_spring_step(&nova_sp_h,th,steps);nova_w=nova_spring_step(&nova_sp_w,tw,steps);
  nova_curve=nova_spring_step(&nova_sp_curve,curve,steps);nova_mw=nova_spring_step(&nova_sp_mw,mw,steps);
  nova_lift=nova_spring_step(&nova_sp_lift,lift,steps);
  if(state==N_WAKE && now-nova_state_at<1100u)color=nova_visual_dim(color,20u+(now-nova_state_at)*80u/1100u);
  if(state==N_OFFLINE && now-nova_state_at<900u)color=nova_visual_dim(color,100u-(now-nova_state_at)*45u/900u);
  nova_set_face_color(color);
  {
    unsigned tr=nova_visual_face_radius(vis_cfg.v[V_THEME]);
    int theme_r=tr==255u?60:(int)tr;     /* 60 >= half of any eye: drawn as a circle */
    int er=nova_limit(nova_spring_step(&nova_sp_er,agent_style?agent_style->eye_radius:theme_r,steps),0,60);
    int pr=nova_limit(nova_spring_step(&nova_sp_pr,agent_style?agent_style->pupil_radius:theme_r,steps),0,60);
    er=nova_pixel?0:er*nova_lay_s/1000; pr=nova_pixel?0:pr*nova_lay_s/1000;
    if(er!=nova_eye_r_shown){for(int i=0;i<2;i++)lv_obj_set_style_radius(nova_ring[i],er,0);nova_eye_r_shown=er;}
    if(pr!=nova_pupil_r_shown){for(int i=0;i<2;i++)lv_obj_set_style_radius(nova_iris[i],pr,0);nova_pupil_r_shown=pr;}
    int feature=(agent_codex?1:0)|(nova_pixel?2:0);
    if(feature!=nova_feature_shown)
      {
        int feature_radius=nova_pixel?0:agent_codex?3:LV_RADIUS_CIRCLE;
        for(int i=0;i<2;i++)
          { lv_obj_set_style_radius(nova_brow[i],feature_radius,0); lv_obj_set_style_radius(nova_browcut[i],feature_radius,0); }
        lv_obj_set_style_radius(nova_mouth,feature_radius,0);
        lv_obj_set_style_radius(nova_cut,feature_radius,0);
        nova_feature_shown=feature;
      }
  }
  (void)nova_face_agent_shown;
  vis_theme_style();
  if((int32_t)(now-nova_next_gaze)>=0)
    {
      nova_tx=(int)(nova_random()%23u)-11;
      nova_ty=focused?(agent_claude?-3:-8):(int)(nova_random()%15u)-7;
      nova_next_gaze=now+(focused?(gaming_face?2300u:agent_codex?650u:agent_claude?1400u:900u):(use_mood && display_mood==NM_PLAYFUL?650u:1600u))+nova_random()%1600u+(100u-nova_visual_motion(&vis_cfg))*35u;
    }
  unsigned motion=nova_visual_motion(&vis_cfg)*vis_cfg.v[V_IDLE]/100u;
  int target_x=nova_tx*(int)motion/100,target_y=nova_ty*(int)motion/100;
  if(idle_act && vis_idle_kind==1){target_x=11;target_y=-10;}
  if(idle_act && vis_idle_kind==3){target_x=-10;target_y=6;}
  nova_gx=nova_approach(nova_gx,nova_touching&&vis_cfg.v[V_TOUCH]?nova_finger_x:target_x);
  nova_gy=nova_approach(nova_gy,nova_touching&&vis_cfg.v[V_TOUCH]?nova_finger_y:target_y);
  if(!nova_blinking && (int32_t)(now-nova_next_blink)>=0)
    { nova_blinking=true;nova_blink_at=now; }
  int open=100;
  if(nova_blinking)
    {
      uint32_t t=now-nova_blink_at;
      if(t<90u) open=100-(int)t*94/90;
      else if(t<125u) open=6;
      else if(t<255u) open=6+(int)(t-125u)*94/130;
      else { nova_blinking=false; nova_next_blink=now+((nova_random()%5u==0 && vis_cfg.v[V_BLINK]==2)?200u:(sleepy?1600u:2400u)+nova_random()%3400u+(vis_cfg.v[V_BLINK]==0?3500u:0u)+(100u-motion)*20u); }
    }
  unsigned react_amount=nova_visual_motion(&vis_cfg)?50u+nova_visual_motion(&vis_cfg)/2u:0u;
  struct nova_pose pose=nova_reaction_pose(nova_react_kind,now-nova_react_at,react_amount);
  /* v1.2: coding mode = half NOVA (small pixel face, left), half info (right). */
  nova_layout_step(nova_mode_shown);
  int ph=(int)((now-nova_start)%4400u);
  int y=91+nova_lift+pose.dy+(ph<2200?ph:4400-ph)*(int)motion/36000;
  int h=nova_limit(nova_h*open/100*pose.sy/100,5,90);
  int ew=nova_limit(nova_w*pose.sx/100,20,100);
  for(int i=0;i<2;i++)
    {
      int x=(i==0?145:335)+pose.dx;
      if(loving)
        {
          int hsz=nova_heart_size(now-nova_react_at,2600u)*34/100;
          nova_show(nova_ring[i],false); nova_show(nova_iris[i],false);
          nova_show(nova_glint[i][0],false); nova_show(nova_glint[i][1],false);
          nova_show(nova_brow[i],false); nova_show(nova_browcut[i],false);
          for(int k=0;k<3;k++) nova_show(nova_heart[i][k],hsz>2);
          if(hsz>2)
            {
              int o=hsz*35/100;
              nova_frect(nova_heart[i][0],x-o,y-o+4,hsz,hsz);
              nova_frect(nova_heart[i][1],x+o,y-o+4,hsz,hsz);
              nova_frect(nova_heart[i][2],x,y+4,hsz,hsz);
            }
          nova_show(nova_cheek[i],true);
          nova_frect(nova_cheek[i],x+(i==0?-43:43),y+43,28,8);
          continue;
        }
      for(int k=0;k<3;k++) nova_show(nova_heart[i][k],false);
      nova_show(nova_ring[i],true);
      int eh=idle_act && vis_idle_kind==0 && i==0 && now-vis_idle_at<500u?5:h;
      nova_frect(nova_ring[i],x,y,ew,eh);
      bool visible=eh>15;
      nova_show(nova_iris[i],visible);
      int gl_x=0,gl_y=0,gl_s=0;      /* pupil centre and size for the glints */
      if(visible)
        {
          if(happy && !(nova_touching&&vis_cfg.v[V_TOUCH])) nova_frect(nova_iris[i],x,y+h/3,ew-15,h-12);
          else if(agent_style)
            {
              int pw=agent_style->pupil_w;
              int pupil_h=nova_limit(agent_style->pupil_h,8,h-8);
              int gx=nova_limit(nova_gx,-(ew-pw)/2+5,(ew-pw)/2-5);
              int gy=nova_limit(nova_gy,-(h-pupil_h)/2+3,(h-pupil_h)/2-3);
              nova_frect(nova_iris[i],x+gx,y+gy,pw,pupil_h);
              if(!agent_codex) { gl_x=x+gx; gl_y=y+gy; gl_s=pw<pupil_h?pw:pupil_h; }
            }
          else
            {
              int d=nova_limit(h-21,8,50);
              int gx=nova_limit(nova_gx,-(ew-d)/2+5,(ew-d)/2-5);
              int gy=nova_limit(nova_gy,-(h-d)/2+3,(h-d)/2-3);
              nova_frect(nova_iris[i],x+gx,y+gy,d,d);
              gl_x=x+gx; gl_y=y+gy; gl_s=d;
            }
        }
      bool glint=gl_s>=14 && !sleepy && !annoyed && !nova_pixel;
      nova_show(nova_glint[i][0],glint); nova_show(nova_glint[i][1],glint);
      if(glint)
        {
          int big=nova_limit(gl_s*30/100,5,14), small=nova_limit(gl_s*13/100,3,6);
          nova_frect(nova_glint[i][0],gl_x-gl_s/5,gl_y-gl_s/5,big,big);
          nova_frect(nova_glint[i][1],gl_x+gl_s/5,gl_y+gl_s/6,small,small);
        }
      bool brow=(focused||worried||surprised) && !happy && !sleepy;
      nova_show(nova_brow[i],brow);nova_show(nova_browcut[i],brow);
      int by=y-h/2-19+(worried?(i==0?4:-4):0);
      if(agent_claude && focused) by+=i==0?-2:4;
      if(gaming_face) by+=9;   /* low, determined brows */
      if(brow)
        {
          int bw=agent_style?agent_style->brow_w:54;
          int bh=agent_codex?9:13;
          nova_frect(nova_brow[i],x,by,bw,bh);
          nova_frect(nova_browcut[i],x,by+(agent_codex?3:5),bw-6,bh);
        }
      nova_show(nova_cheek[i],happy && !agent_codex && vis_cfg.v[V_THEME]!=1 && vis_cfg.v[V_THEME]!=4);
      if(happy) nova_frect(nova_cheek[i],x+(i==0?-43:43),y+43,28,8);
    }
  int my=165+nova_lift+pose.dy;
  int mh=state==N_SPEAKING?6+(int)(vis_audio_level*vis_cfg.v[V_SPEECH]/300u):nova_curve==0?26:14+ (nova_curve<0?-nova_curve:nova_curve);
  bool codex_line=agent_codex && focused && !happy && !worried && state!=N_SPEAKING;
  if(codex_line) mh=8;
  if(stopping) mh=8;
  int mx=240+pose.dx, mwid=nova_limit(nova_mw,4,120);
  nova_frect(nova_mouth,mx,my,mwid,mh);
  nova_frect(nova_cut,mx,my-nova_curve,nova_limit(mwid-8,8,80),nova_limit(mh-7,5,45));
  nova_show(nova_cut,state!=N_SPEAKING && !codex_line && !stopping);
  /* v0.9.8: hand gestures. Stop in front of the mouth; wait / no / ok beside the face. */
  struct nova_hand_shape hsh={0,0,{0,0,0,0},false,true};
  if(nova_hand_kind!=NG_NONE)
    {
      if(now-nova_hand_at<nova_gesture_length(nova_hand_kind)) hsh=nova_gesture_shape(nova_hand_kind,now-nova_hand_at);
      else nova_hand_kind=NG_NONE;
    }
  int hs=hsh.scale;
  for(int i=0;i<6;i++) nova_show(nova_hand[i],hs>0);
  nova_show(nova_okring,hs>0 && hsh.ring);
  if(hs>0)
    {
      static const int fx[4]={-17,-6,5,16};
      bool front=nova_hand_kind==NG_STOP;
      int hx=front?mx:424+pose.dx+hsh.wag, base=front?176+pose.dy:150+pose.dy;
      nova_frect(nova_hand[0],hx,base,46*hs/100,38*hs/100);
      for(int f=0;f<4;f++)
        {
          int hgt=hsh.finger[f]*hs/100;
          nova_frect(nova_hand[1+f],hx+fx[f]*hs/100,base-17*hs/100-hgt/2,9*hs/100+1,hgt);
        }
      if(hsh.thumb_side) nova_frect(nova_hand[5],hx-27*hs/100,base+2*hs/100,20*hs/100,9*hs/100+1);
      else nova_frect(nova_hand[5],hx-25*hs/100,base-22*hs/100,9*hs/100+1,16*hs/100+1);
      if(hsh.ring) { int d=20*hs/100+2; nova_frect(nova_okring,hx-21*hs/100,base-31*hs/100,d,d); }
    }
  /* v0.9.8: music notes float up while NOVA dances. */
  for(int n=0;n<2;n++)
    {
      nova_show(nova_note[n][0],dancing); nova_show(nova_note[n][1],dancing);
      if(dancing)
        {
          uint32_t p=(now-nova_react_at+(uint32_t)n*900u)%1800u;
          int ny=72-(int)(p*55u/1800u), nx=(n?432:48)+((p/300u)%2u?4:-4);
          nova_frect(nova_note[n][0],nx,ny,12,9);
          nova_frect(nova_note[n][1],nx+5,ny-9,2,18);
        }
    }
  /* v0.9.8: thinking cues. Claude/NOVA: three bouncing dots; Codex: a scan line. */
  bool thinking=state==N_THINKING && !annoyed && !sleepy && !stopping;
  bool dots=thinking && !agent_codex;
  for(int i=0;i<3;i++)
    {
      nova_show(nova_dot[i],dots);
      if(dots)
        {
          uint32_t p=(now+(uint32_t)i*150u)%900u;
          int bounce=p<450u?(int)(p*7u/450u):(int)((900u-p)*7u/450u);
          nova_frect(nova_dot[i],384+i*15+pose.dx,34-bounce+pose.dy,8,8);
        }
    }
  bool scan=thinking && agent_codex;
  /* v1.1 working face: keys light up under NOVA while an agent works. */
  nova_typing(now,!annoyed && !sleepy && !stopping && state!=N_SPEAKING && vis_activity==VA_CODING &&
    (state==N_CODING || state==N_RUNNING || state==N_TESTING || state==N_THINKING ||
     (nova_cs_visible && nova_cs.state==NCS_WORKING)),
    nova_cs_visible && nova_cs.agent==NCS_CODEX?NA_CODEX:nova_cs_visible && nova_cs.agent==NCS_CLAUDE?NA_CLAUDE:nova_agent);
  nova_show(nova_scan,scan);
  if(scan)
    {
      uint32_t p=now%1600u;
      int off=p<800u?(int)(p*60u/800u):(int)((1600u-p)*60u/800u);
      nova_frect(nova_scan,240+pose.dx,y-30+off,300,3);
    }
  /* v0.9.8 Arena: FPS value flashes red on a drop. */
  {
    int flash=fps_alert?(int)(((now-nova_fps_alert_at)/250u)%2u):-1;
    if(flash!=nova_fps_flash_shown && nova_hw_labels[5])
      { lv_obj_set_style_text_color(nova_hw_labels[5],lv_color_hex(flash==0?0xff6b5e:0xe6edf1),0); nova_fps_flash_shown=flash; }
  }
  /* v0.9.8 Arena: sweat drop while the GPU is at 85 C or more. */
  nova_show(nova_sweat_drop,gaming_hot);
  if(gaming_hot)
    {
      int dy; unsigned opa=nova_sweat(now,&dy);
      nova_frect(nova_sweat_drop,398+pose.dx,50+dy+pose.dy,9,13);
      if(opa/16u!=nova_sweat_opa/16u){lv_obj_set_style_bg_opa(nova_sweat_drop,(lv_opa_t)opa,0);nova_sweat_opa=opa;}
    }
  /* v0.9.8 Arena: victory confetti (achievements, "I won"). */
  for(int i=0;i<16;i++)
    {
      int cx=0,cy=0;
      bool on=nova_win_at && nova_confetti((unsigned)i,now-nova_win_at,&cx,&cy) && cy<196;
      nova_show(nova_conf[i],on);
      if(on) nova_frect(nova_conf[i],cx,cy,i%3?6:4,i%2?4:7);
    }
  if(nova_win_at && now-nova_win_at>=1600u) nova_win_at=0;
  /* v0.9.8: Zzz rising while NOVA sleeps. */
  bool dozing=!annoyed && !nv_ui_active && nova_visual_motion(&vis_cfg) && (state==N_SLEEP || (use_mood && display_mood==NM_TIRED));
  for(int i=0;i<3;i++)
    {
      int dy=0; unsigned opa=0;
      if(dozing) nova_zzz(now,(unsigned)i,&dy,&opa);
      nova_show(nova_zzz_label[i],dozing && opa>0);
      if(dozing)
        {
          lv_obj_set_pos(nova_zzz_label[i],nova_fx(392+i*13),nova_fy(48-i*9+dy));
          if(opa/16u!=nova_zzz_opa[i]/16u){lv_obj_set_style_text_opa(nova_zzz_label[i],(lv_opa_t)opa,0);nova_zzz_opa[i]=opa;}
        }
    }
  vis_update(now,state,annoyed,display_mood);
  nt_tick(now);
  uint32_t logic_us=perf_us()-logic_t0;
  if(logic_us>perf_logic_max_us) perf_logic_max_us=logic_us;
}
static void perf_refr_cb(lv_event_t *e)
{
  if(lv_event_get_code(e)==LV_EVENT_REFR_START) { perf_refr_start=perf_us(); return; }
  if(!perf_refr_start) return;
  uint32_t d=perf_us()-perf_refr_start;
  perf_frames++; perf_sum_us+=d; if(d>perf_max_us) perf_max_us=d;
}
static void nova_create_buddy(void)
{
  lv_obj_set_style_pad_all(g_home,0,0);
  nova_face=lv_obj_create(g_home);
  lv_obj_set_pos(nova_face,0,0);lv_obj_set_size(nova_face,SCR_W,SCR_H);
  lv_obj_set_style_pad_all(nova_face,0,0);
  lv_obj_set_style_border_width(nova_face,0,0);
  lv_obj_set_style_shadow_width(nova_face,0,0);
  lv_obj_set_style_radius(nova_face,0,0);
  lv_obj_set_style_bg_opa(nova_face,LV_OPA_COVER,0);
  nova_paint(nova_face,0x000000);
  lv_obj_remove_flag(nova_face,LV_OBJ_FLAG_SCROLLABLE);
  lv_obj_add_flag(nova_face,LV_OBJ_FLAG_CLICKABLE);
  lv_obj_add_event_cb(nova_face,nova_touch_cb,LV_EVENT_ALL,NULL);
  for(int i=0;i<2;i++)
    {
      nova_ring[i]=nova_shape(nova_face,0xf5f7fa);
      nova_iris[i]=nova_shape(nova_face,0x000000);
      nova_brow[i]=nova_shape(nova_face,0xf5f7fa);
      nova_browcut[i]=nova_shape(nova_face,0x000000);
      nova_cheek[i]=nova_shape(nova_face,0xf2a0a9);
    }
  nova_mouth=nova_shape(nova_face,0xf5f7fa);
  nova_cut=nova_shape(nova_face,0x000000);
  for(int i=0;i<2;i++)
    for(int j=0;j<2;j++)
      { nova_glint[i][j]=nova_shape(nova_face,0xffffff); lv_obj_set_style_bg_opa(nova_glint[i][j],j?150:225,0); nova_show(nova_glint[i][j],false); }
  for(int i=0;i<3;i++) { nova_dot[i]=nova_shape(nova_face,0xf5f7fa); nova_show(nova_dot[i],false); }
  nova_scan=nova_shape(nova_face,0x85d9b1); lv_obj_set_style_radius(nova_scan,1,0); lv_obj_set_style_bg_opa(nova_scan,120,0); nova_show(nova_scan,false);
  for(int i=0;i<2;i++)
    for(int k=0;k<3;k++)
      {
        nova_heart[i][k]=nova_shape(nova_face,0xff6f91);
        if(k==2)
          {
            lv_obj_set_style_radius(nova_heart[i][k],3,0);
            lv_obj_set_style_transform_pivot_x(nova_heart[i][k],lv_pct(50),0);
            lv_obj_set_style_transform_pivot_y(nova_heart[i][k],lv_pct(50),0);
            lv_obj_set_style_transform_rotation(nova_heart[i][k],450,0);
          }
        nova_show(nova_heart[i][k],false);
      }
  for(int n=0;n<2;n++)
    for(int k=0;k<2;k++)
      { nova_note[n][k]=nova_shape(nova_face,0xc8afff); if(k) lv_obj_set_style_radius(nova_note[n][k],1,0); nova_show(nova_note[n][k],false); }
  for(int i=0;i<6;i++)
    { nova_hand[i]=nova_shape(nova_face,0xf5f7fa); lv_obj_set_style_radius(nova_hand[i],i==0?12:5,0); nova_show(nova_hand[i],false); }
  for(int i=0;i<16;i++) { nova_conf[i]=nova_shape(nova_face,0xf4d477); lv_obj_set_style_radius(nova_conf[i],1,0); nova_show(nova_conf[i],false); }
  nova_sweat_drop=nova_shape(nova_face,0x8dd7f1); lv_obj_set_style_radius(nova_sweat_drop,5,0); nova_show(nova_sweat_drop,false);
  nova_okring=nova_shape(nova_face,0x000000);
  lv_obj_set_style_bg_opa(nova_okring,LV_OPA_TRANSP,0);
  lv_obj_set_style_border_width(nova_okring,5,0);
  lv_obj_set_style_border_color(nova_okring,lv_color_hex(0xf5f7fa),0);
  nova_show(nova_okring,false);
  for(int i=0;i<3;i++)
    {
      nova_zzz_label[i]=lv_label_create(nova_face);
      lv_label_set_text(nova_zzz_label[i],i==2?"Z":"z");
      lv_obj_set_style_text_color(nova_zzz_label[i],lv_color_hex(0x9caab5),0);
      lv_obj_remove_flag(nova_zzz_label[i],LV_OBJ_FLAG_CLICKABLE);
      nova_show(nova_zzz_label[i],false);
    }
  nova_spring_set(&nova_sp_h,nova_h); nova_spring_set(&nova_sp_w,nova_w); nova_spring_set(&nova_sp_curve,nova_curve);
  nova_spring_set(&nova_sp_mw,nova_mw); nova_spring_set(&nova_sp_lift,0); nova_spring_set(&nova_sp_er,60); nova_spring_set(&nova_sp_pr,60);
  {
    lv_display_t *disp=lv_display_get_default();
    if(disp){lv_display_add_event_cb(disp,perf_refr_cb,LV_EVENT_REFR_START,NULL);lv_display_add_event_cb(disp,perf_refr_cb,LV_EVENT_REFR_READY,NULL);}
  }
  nova_hw_create();
  vis_create();
  nt_create();
  nova_start=nova_last_frame=nova_state_at=lv_tick_get();
  nova_next_blink=nova_start+1800u;nova_next_gaze=nova_start+1400u;
  nova_state=N_WAKE;
  nova_blink(NULL);
  lv_timer_create(nova_blink,40,NULL);
  nova_sound(N_WAKE);
}

static void build_home(void)
{
  g_home = lv_screen_active();
  lv_obj_remove_flag(g_home, LV_OBJ_FLAG_SCROLLABLE);
  lv_obj_set_style_bg_color(g_home, lv_color_hex(0x101415), 0);

  /* Status bar */

  lv_obj_t *bar = lv_obj_create(g_home);
  lv_obj_set_size(bar, SCR_W, BAR_H);
  lv_obj_set_pos(bar, 0, 0);
  lv_obj_set_style_radius(bar, 0, 0);
  lv_obj_set_style_border_width(bar, 0, 0);
  lv_obj_set_style_pad_all(bar, 0, 0);
  lv_obj_set_style_bg_color(bar, lv_color_hex(0x000000), 0);
  lv_obj_remove_flag(bar, LV_OBJ_FLAG_SCROLLABLE);

  lv_obj_t *title = lv_label_create(bar);
  lv_obj_set_style_text_color(title, lv_color_white(), 0);
  lv_obj_set_style_text_font(title, &lv_font_montserrat_16, 0);
  lv_label_set_text(title, LV_SYMBOL_HOME "  NOVA OS");
  lv_obj_align(title, LV_ALIGN_LEFT_MID, 10, 0);

  g_clock = lv_label_create(bar);
  lv_obj_set_style_text_color(g_clock, lv_color_hex(0xa0a8b0), 0);
  lv_obj_set_style_text_font(g_clock, &lv_font_montserrat_16, 0);
  lv_obj_align(g_clock, LV_ALIGN_RIGHT_MID, -56, 0);

  lv_obj_t *pwr = lv_button_create(bar);
  lv_obj_set_size(pwr, 44, 28);
  lv_obj_align(pwr, LV_ALIGN_RIGHT_MID, -4, 0);
  lv_obj_set_style_bg_color(pwr, lv_color_hex(0x8a2a2a), 0);
  lv_obj_set_ext_click_area(pwr, 4);
  lv_obj_add_event_cb(pwr, power_cb, LV_EVENT_CLICKED, NULL);
  lv_obj_t *pl = lv_label_create(pwr);
  lv_label_set_text(pl, LV_SYMBOL_POWER);
  lv_obj_center(pl);
  g_bat = lv_label_create(bar);
  lv_obj_set_style_text_font(g_bat, &lv_font_montserrat_16, 0);
  clock_tick(lv_timer_create(clock_tick, 1000, NULL));
  lv_timer_create(powerkey_tick, 100, NULL);


  /* NOVA Buddy dashboard */


  const int gap = 8;
  const int left = 192;
  const int tw = (SCR_W - left - 2 * gap) / 2;
  const int th = (SCR_H - BAR_H - 4 * gap) / 3;

  for (int i = 0; i < (int)(sizeof(g_tiles) / sizeof(g_tiles[0])); i++)
    {
      const struct tile_s *t = &g_tiles[i];
      lv_obj_t *b = lv_button_create(g_home);

      lv_obj_set_size(b, tw, th);
      lv_obj_set_pos(b, left + (i % 2) * (tw + gap),
                     BAR_H + gap + (i / 2) * (th + gap));

      lv_obj_set_style_bg_color(b, lv_color_hex(0x252b2c), 0);
      lv_obj_set_style_radius(b, 10, 0);
      lv_obj_set_style_border_width(b, 0, 0);
      lv_obj_set_style_shadow_width(b, 0, 0);
      lv_obj_set_style_pad_all(b, 0, 0);

      lv_obj_add_event_cb(b, tile_cb, LV_EVENT_CLICKED, (void *)t);

      lv_obj_t *icon = lv_label_create(b);
      lv_obj_set_style_text_font(icon, &lv_font_montserrat_24, 0);
      lv_obj_set_style_text_color(icon, lv_color_hex(0xd8ba95), 0);
      lv_label_set_text(icon, t->icon);
      lv_obj_align(icon, LV_ALIGN_CENTER, 0, -12);

      lv_obj_t *name = lv_label_create(b);
      lv_obj_set_style_text_font(name, &lv_font_montserrat_16, 0);
      lv_obj_set_style_text_color(name, lv_color_hex(0xe3dcd2), 0);
      lv_label_set_text(name, t->name);
      lv_obj_align(name, LV_ALIGN_CENTER, 0, 14);
    }

  nova_create_buddy();

  /* "Coming soon" toast */

  g_toast = lv_label_create(lv_layer_top());
  lv_label_set_text(g_toast, "Coming soon");
  lv_obj_set_style_bg_opa(g_toast, LV_OPA_80, 0);
  lv_obj_set_style_bg_color(g_toast, lv_color_black(), 0);
  lv_obj_set_style_text_color(g_toast, lv_color_white(), 0);
  lv_obj_set_style_text_font(g_toast, &lv_font_montserrat_20, 0);
  lv_obj_set_style_pad_all(g_toast, 12, 0);
  lv_obj_set_style_radius(g_toast, 8, 0);
  lv_obj_center(g_toast);
  lv_obj_add_flag(g_toast, LV_OBJ_FLAG_HIDDEN);

  /* Home button on the top layer, shown only inside apps */

  g_homebtn = lv_button_create(lv_layer_top());
  lv_obj_set_size(g_homebtn, 64, 40);
  lv_obj_align(g_homebtn, LV_ALIGN_TOP_RIGHT, -4, 0);
  lv_obj_set_style_bg_opa(g_homebtn, LV_OPA_70, 0);
  lv_obj_set_style_bg_color(g_homebtn, lv_color_hex(0x303840), 0);
  lv_obj_set_ext_click_area(g_homebtn, 8);
  lv_obj_add_event_cb(g_homebtn, go_home_cb, LV_EVENT_CLICKED, NULL);
  lv_obj_t *hl = lv_label_create(g_homebtn);
  lv_obj_set_style_text_font(hl, &lv_font_montserrat_24, 0);
  lv_label_set_text(hl, LV_SYMBOL_HOME);
  lv_obj_center(hl);
  lv_obj_add_flag(g_homebtn, LV_OBJ_FLAG_HIDDEN);
}

/****************************************************************************
 * Public Functions
 ****************************************************************************/

/* ---- lag diagnostics ---------------------------------------------------- */

static uint32_t g_refr_start;
static uint32_t g_last_beat;

static void diag_disp_cb(lv_event_t *e)
{
  lv_event_code_t code = lv_event_get_code(e);

  if (code == LV_EVENT_REFR_START)
    {
      g_refr_start = lv_tick_get();
    }
  else if (code == LV_EVENT_REFR_READY)
    {
      uint32_t d = lv_tick_elaps(g_refr_start);

      if (d > 100)
        {
          printf("home: [%lu] redraw took %lu ms\n",
                 (unsigned long)lv_tick_get(), (unsigned long)d);
        }
    }
}

static void diag_beat_cb(lv_timer_t *t)
{
  uint32_t now = lv_tick_get();

  if (g_last_beat != 0 && now - g_last_beat > 500)
    {
      printf("home: [%lu] main loop stalled %lu ms\n", (unsigned long)now,
             (unsigned long)(now - g_last_beat));
    }

  g_last_beat = now;
}

int main(int argc, FAR char *argv[])
{
  /* one launcher only: a second "home X" hands X to the running one */


  if(argc>1 && strcmp(argv[1],"buddyui")==0) return nt_shell(argc,argv);
  if(argc>1 && strcmp(argv[1],"voice")==0) return nv_command(argc,argv);

  if(argc>1 && strcmp(argv[1],"visual")==0)
    {
      if(argc==3 && g_home_running && !strcmp(argv[2],"status")){printf("NOVA VISUAL READY V1\n");return 0;}
      if(argc==3 && g_home_running && !strcmp(argv[2],"perf")){
        uint32_t f=perf_frames,s=perf_sum_us,m=perf_max_us,l=perf_logic_max_us;
        perf_frames=perf_sum_us=perf_max_us=perf_logic_max_us=0;
        printf("NOVA PERF V1 frames=%lu avg_us=%lu max_us=%lu logic_max_us=%lu\n",(unsigned long)f,(unsigned long)(f?s/f:0),(unsigned long)m,(unsigned long)l);return 0;}
      if(argc==4 && g_home_running && !strcmp(argv[2],"gameextras")){
        if(!strcmp(argv[3],"status")){printf("NOVA GAMEEXTRAS READY V1\n");return 0;}
        int v[3];if(!nova_parse_gameextras(argv[3],v))goto visual_error;
        pthread_mutex_lock(&nova_stats_lock);memcpy(nova_game_extra_pending,v,sizeof(v));nova_game_extra_received=true;pthread_mutex_unlock(&nova_stats_lock);
        printf("NOVA GAMEEXTRAS: %s\n",argv[3]);return 0;
      }
      if(argc==4 && g_home_running && !strcmp(argv[2],"daysum")){
        if(!strcmp(argv[3],"status")){printf("NOVA DAYSUM READY V1\n");return 0;}
        struct nova_daysum ds;if(!nova_parse_daysum(argv[3],&ds))goto visual_error;
        pthread_mutex_lock(&nova_stats_lock);nova_ds_pending=ds;nova_ds_received=true;pthread_mutex_unlock(&nova_stats_lock);
        printf("NOVA DAYSUM OK\n");return 0;
      }
      if(argc==4 && g_home_running && !strcmp(argv[2],"gameinfo")){
        if(!strcmp(argv[3],"status")){printf("NOVA GAMEINFO READY V1\n");return 0;}
        struct nova_gameinfo gi;if(!nova_parse_gameinfo(argv[3],&gi))goto visual_error;
        pthread_mutex_lock(&nova_stats_lock);nova_gm_pending=gi;nova_gm_received=true;pthread_mutex_unlock(&nova_stats_lock);
        printf("NOVA GAMEINFO OK\n");return 0;
      }
      if(argc==4 && g_home_running && !strcmp(argv[2],"tokens")){
        if(!strcmp(argv[3],"status")){printf("NOVA TOKENS READY V1\n");return 0;}
        struct nova_tokens tk;if(!nova_parse_tokens(argv[3],&tk))goto visual_error;
        pthread_mutex_lock(&nova_stats_lock);nova_tok_pending=tk;nova_tok_received=true;pthread_mutex_unlock(&nova_stats_lock);
        printf("NOVA TOKENS OK %lu\n",tk.today);return 0;
      }
      if(argc==4 && g_home_running && !strcmp(argv[2],"codestats")){
        if(!strcmp(argv[3],"status")){printf("NOVA CODESTATS READY V1\n");return 0;}
        struct nova_codestats cs;if(!nova_parse_codestats(argv[3],&cs))goto visual_error;
        pthread_mutex_lock(&nova_stats_lock);nova_cs_pending=cs;nova_cs_received=true;pthread_mutex_unlock(&nova_stats_lock);
        printf("NOVA CODESTATS: %s\n",argv[3]);return 0;
      }
      if(argc==4 && g_home_running && !strcmp(argv[2],"clock")){
        if(!strcmp(argv[3],"status")){printf("NOVA CLOCK READY V1\n");return 0;}
        int64_t u; int off, lang;
        if(!nova_parse_clock(argv[3],&u,&off,&lang))goto visual_error;
        struct timespec ts={(time_t)u,0}; clock_settime(CLOCK_REALTIME,&ts);   /* status-bar clock too */
        g_utcoff_min=off;
        pthread_mutex_lock(&nova_stats_lock);
        nova_time_pending=(struct nova_time_sync){u,vis_clock_ms(),off,lang==1,true};nova_time_received=true;
        pthread_mutex_unlock(&nova_stats_lock);
        printf("NOVA CLOCK: %s\n",argv[3]);return 0;
      }
      if(argc==4 && g_home_running && !strcmp(argv[2],"weather")){
        if(!strcmp(argv[3],"status")){printf("NOVA WEATHER READY V1\n");return 0;}
        struct nova_weather w={0};
        if(!nova_parse_weather(argv[3],&w))goto visual_error;
        w.at=vis_clock_ms();
        pthread_mutex_lock(&nova_stats_lock);nova_wx_pending=w;nova_wx_received=true;pthread_mutex_unlock(&nova_stats_lock);
        printf("NOVA WEATHER: %s\n",argv[3]);return 0;
      }
      if(argc==4 && g_home_running && !strcmp(argv[2],"quotareset")){
        if(!strcmp(argv[3],"status")){printf("NOVA QUOTARESET READY V1\n");return 0;}
        int r[4];
        if(!nova_parse_resets(argv[3],r))goto visual_error;
        pthread_mutex_lock(&nova_stats_lock);
        memcpy(nova_reset_pending,r,sizeof(r));nova_reset_received=true;
        pthread_mutex_unlock(&nova_stats_lock);
        printf("NOVA QUOTARESET: %s\n",argv[3]);return 0;
      }
      if(argc!=4 || !g_home_running)goto visual_error;
      if(!strcmp(argv[2],"config")){
        struct nova_visual_config cfg;
        if(!nova_visual_parse(argv[3],&cfg))goto visual_error;
        pthread_mutex_lock(&nova_stats_lock);vis_pending=cfg;vis_config_pending=true;pthread_mutex_unlock(&nova_stats_lock);
      }else if(!strcmp(argv[2],"activity")){
        unsigned v[2];const unsigned max[]={VA_COUNT-1,100};
        if(!nova_visual_numbers(argv[3],v,max,2))goto visual_error;
        pthread_mutex_lock(&nova_stats_lock);vis_activity_pending=(int)v[0];vis_music_pending=v[1];pthread_mutex_unlock(&nova_stats_lock);
      }else if(!strcmp(argv[2],"effect")){
        unsigned v[1];const unsigned max[]={VE_COUNT-1};
        if(!nova_visual_numbers(argv[3],v,max,1)||!v[0])goto visual_error;
        pthread_mutex_lock(&nova_stats_lock);vis_effect_pending=(int)v[0];pthread_mutex_unlock(&nova_stats_lock);
      }else if(!strcmp(argv[2],"alert")){
        unsigned v[1];const unsigned max[]={4};
        if(!nova_visual_numbers(argv[3],v,max,1))goto visual_error;
        pthread_mutex_lock(&nova_stats_lock);vis_alert_pending=(int)v[0];pthread_mutex_unlock(&nova_stats_lock);
      }else if(!strcmp(argv[2],"voice")){
        unsigned v[1];const unsigned max[]={2};
        if(!nova_visual_numbers(argv[3],v,max,1))goto visual_error;
        pthread_mutex_lock(&nova_stats_lock);vis_voice_pending=(int)v[0];pthread_mutex_unlock(&nova_stats_lock);
      }else goto visual_error;
      printf("NOVA VISUAL %s: %s\n",argv[2],argv[3]);return 0;
visual_error:
      printf("NOVA ERROR: invalid visual command\n");return 1;
    }

  if(argc>1 && strcmp(argv[1],"mood")==0)
    {
      if(argc==3 && g_home_running && strcmp(argv[2],"status")==0)
        { printf("NOVA MOOD READY V1\n"); return 0; }
      int mood=argc==3 && g_home_running?nova_parse_mood(argv[2]):-1;
      if(mood<0) { printf("NOVA ERROR: home mood status|MOOD\n"); return 1; }
      pthread_mutex_lock(&nova_stats_lock);
      nova_mood_pending=mood;
      pthread_mutex_unlock(&nova_stats_lock);
      printf("NOVA MOOD: %s\n",argv[2]); return 0;
    }

  /* NOVA social: no LVGL calls from NSH threads. */
  if (argc > 1 && strcmp(argv[1], "event") == 0)
    {
      int st=-1,agent=-1;
      if (argc == 4 && g_home_running &&
          (strcmp(argv[2],"codex")==0 || strcmp(argv[2],"claude")==0 ||
           strcmp(argv[2],"local")==0))
        {
          agent=nova_agent_from_source(argv[2]);
          for (int i=0;i<(int)(sizeof(nova_names)/sizeof(nova_names[0]));i++)
            if (strcmp(argv[3],nova_names[i])==0) { st=i;break; }
        }
      if (st<0)
        { printf("NOVA ERROR: home event codex|claude|local STATE\n");return 1; }
      pthread_mutex_lock(&nova_stats_lock);
      nova_event=st;
      nova_agent_pending=agent;
      pthread_mutex_unlock(&nova_stats_lock);
      printf("NOVA EVENT: %s %s\n",argv[2],argv[3]);return 0;
    }
  if (argc > 1 && strcmp(argv[1], "sound") == 0)
    {
      if (argc != 3 || !g_home_running ||
          (strcmp(argv[2],"on")!=0 && strcmp(argv[2],"off")!=0))
        { printf("NOVA ERROR: home sound on|off\n");return 1; }
      pthread_mutex_lock(&nova_stats_lock);
      nova_mute_request=strcmp(argv[2],"off")==0;
      pthread_mutex_unlock(&nova_stats_lock);
      printf("NOVA SOUND: %s\n",argv[2]);return 0;
    }

  if(argc>1 && strcmp(argv[1],"metrics")==0)
    {
      int v[10];
      if(argc!=3 || !g_home_running || !nova_parse_metrics(argv[2],v))
        { printf("NOVA ERROR: home metrics requires 10 comma-separated integers\n");return 1; }
      pthread_mutex_lock(&nova_stats_lock);
      memcpy(nova_metrics,v,sizeof(v));
      nova_pending=true;
      pthread_mutex_unlock(&nova_stats_lock);
      printf("NOVA METRICS: %s\n",argv[2]);return 0;
    }
  /* NOVA_TELEMETRY_V031 */

  if (argc > 1 && strcmp(argv[1], "stats") == 0)
    {
      unsigned int cpu, gpu, ram;

      if (argc != 5 || !g_home_running ||
          !nova_pct(argv[2], &cpu) ||
          !nova_pct(argv[3], &gpu) ||
          !nova_pct(argv[4], &ram))
        {
          printf("NOVA ERROR: home stats CPU GPU RAM\n");
          return 1;
        }

      pthread_mutex_lock(&nova_stats_lock);

      nova_cpu = cpu;
      nova_gpu = gpu;
      nova_ram = ram;
      for(int i=0;i<10;i++) nova_metrics[i]=-1;
      nova_metrics[0]=(int)cpu;nova_metrics[2]=(int)gpu;nova_metrics[4]=(int)ram;
      nova_pending = true;

      pthread_mutex_unlock(&nova_stats_lock);

      printf("NOVA RX: CPU=%u GPU=%u RAM=%u\n",
             cpu, gpu, ram);

      return 0;
    }

  if (g_home_running)
    {
      if (argc > 1)
        {
          strlcpy(g_home_req, argv[1], sizeof(g_home_req));
        }

      printf("home: already running%s%s\n", argc > 1 ? ", opening " : "",
             argc > 1 ? argv[1] : "");
      return 0;
    }

  g_home_running = true;

  lv_nuttx_dsc_t info;
  lv_nuttx_result_t result;

  if (lv_is_initialized())
    {
      return 1;
    }

  lv_init();
  lv_nuttx_dsc_init(&info);
  info.input_path = "/dev/input0";
  lv_nuttx_init(&info, &result);

  if (result.disp == NULL)
    {
      printf("home: display init failed\n");
      return 1;
    }

  lv_display_add_event_cb(result.disp, diag_disp_cb, LV_EVENT_REFR_START,
                          NULL);
  lv_display_add_event_cb(result.disp, diag_disp_cb, LV_EVENT_REFR_READY,
                          NULL);
  lv_timer_create(diag_beat_cb, 100, NULL);
  settings_load();
  snd_setvol(g_volume_init);
  build_home();
  printf("home: running\n");

  /* "home <tile>" opens a tile directly (for unattended screenshots). */

  /* "home /mnt/garmin/dir/pic.png" opens Files in that folder and shows
   * the picture.
   */

  if (argc > 1 && argv[1][0] == '/')
    {
      char *slash = strrchr(argv[1], '/');

      open_files();
      if (g_fl != NULL && slash != NULL && slash > argv[1])
        {
          *slash = '\0';
          strlcpy(g_fl->path, argv[1], sizeof(g_fl->path));
          files_fill();
          for (int i = 0; i < g_fl->n; i++)
            {
              if (strcmp(g_fl->e[i].name, slash + 1) == 0)
                {
                  pic_open(i);
                  break;
                }
            }
        }

      argc = 1;
    }

  if (argc > 1 && strncasecmp(argv[1], "touch", 5) == 0)   /* no tile any more */
    {
      open_touchtest();
      argc = 1;
    }

  for (int i = 0; argc > 1 && i < (int)(sizeof(g_tiles) / sizeof(g_tiles[0]));
       i++)
    {
      if (strncasecmp(argv[1], g_tiles[i].name, strlen(argv[1])) == 0)
        {
          g_tiles[i].open();
          break;
        }
    }

  for (; ; )
    {
      if (g_home_req[0])                     /* from a second "home X" */
        {
          for (int i = 0; i < (int)(sizeof(g_tiles) / sizeof(g_tiles[0])); i++)
            {
              if (strncasecmp(g_home_req, g_tiles[i].name,
                              strlen(g_home_req)) == 0)
                {
                  g_tiles[i].open();
                  break;
                }
            }

          g_home_req[0] = '\0';
        }

      nova_apply_stats();

      uint32_t idle = lv_timer_handler();

      usleep((idle ? idle : 1) * 1000);
    }

  return 0;
}
