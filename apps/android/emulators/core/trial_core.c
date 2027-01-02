/* A core for the real RetroArch of the trials: it plays nothing, keeps a save
 * of 8 KiB as a cartridge does, and tells the log which game and which save
 * RetroArch gave it. Written for SyncSave from the public interface of libretro
 * (libretro.h, version 1); no byte of an emulator nor of a game is here. */
#include <android/log.h>
#include <stdbool.h>
#include <stddef.h>
#include <stdint.h>
#include <stdio.h>
#include <string.h>

#define API __attribute__((visibility("default")))
#define SAVE_SIZE 8192
#define MEMORY_SAVE_RAM 0
#define SET_PIXEL_FORMAT 10
#define XRGB8888 1

struct retro_system_info {
    const char *library_name, *library_version, *valid_extensions;
    bool need_fullpath, block_extract;
};
struct retro_game_info {
    const char *path;
    const void *data;
    size_t size;
    const char *meta;
};
struct retro_system_av_info {
    struct { unsigned base_width, base_height, max_width, max_height; float aspect_ratio; } geometry;
    struct { double fps, sample_rate; } timing;
};

typedef bool (*environment_t)(unsigned, void *);
typedef void (*video_t)(const void *, unsigned, unsigned, size_t);
typedef void (*poll_t)(void);

static environment_t environment;
static video_t video;
static poll_t poll_input;
static uint8_t save[SAVE_SIZE];
static uint32_t picture[256 * 224];
static char game[1024];
static bool told;

static void tell(const char *what, const char *value) {
    __android_log_print(ANDROID_LOG_INFO, "TrialCore", "%s=%s", what, value);
}

API unsigned retro_api_version(void) { return 1; }
API void retro_set_environment(environment_t f) { environment = f; }
API void retro_set_video_refresh(video_t f) { video = f; }
API void retro_set_audio_sample(void *f) { (void)f; }
API void retro_set_audio_sample_batch(void *f) { (void)f; }
API void retro_set_input_poll(poll_t f) { poll_input = f; }
API void retro_set_input_state(void *f) { (void)f; }
API void retro_init(void) {}
API void retro_deinit(void) {}
API void retro_set_controller_port_device(unsigned port, unsigned device) { (void)port; (void)device; }

API void retro_get_system_info(struct retro_system_info *info) {
    memset(info, 0, sizeof *info);
    info->library_name = "Snes9x"; /* the folder of its saves */
    info->library_version = "trial";
    info->valid_extensions = "sfc|smc";
    info->need_fullpath = true;
}

API void retro_get_system_av_info(struct retro_system_av_info *info) {
    memset(info, 0, sizeof *info);
    info->geometry.base_width = info->geometry.max_width = 256;
    info->geometry.base_height = info->geometry.max_height = 224;
    info->timing.fps = 60;
    info->timing.sample_rate = 32000;
}

API bool retro_load_game(const struct retro_game_info *info) {
    int format = XRGB8888;
    environment(SET_PIXEL_FORMAT, &format);
    snprintf(game, sizeof game, "%s", info && info->path ? info->path : "");
    told = false;
    return true;
}
API bool retro_load_game_special(unsigned type, const struct retro_game_info *info, size_t n) { (void)type; (void)info; (void)n; return false; }
API void retro_unload_game(void) { tell("left", game); }
API void retro_reset(void) {}

/* RetroArch reads the save after the game is loaded, before the first frame. */
API void retro_run(void) {
    poll_input();
    if (!told) {
        char words[256];
        snprintf(words, sizeof words, "%s", (const char *)save);
        tell("game", game);
        tell("save", words);
        told = true;
    }
    for (size_t i = 0; i < 256 * 224; i++) picture[i] = 0x104060;
    video(picture, 256, 224, 256 * sizeof picture[0]);
}

API size_t retro_serialize_size(void) { return 0; }
API bool retro_serialize(void *data, size_t size) { (void)data; (void)size; return false; }
API bool retro_unserialize(const void *data, size_t size) { (void)data; (void)size; return false; }
API void retro_cheat_reset(void) {}
API void retro_cheat_set(unsigned i, bool on, const char *code) { (void)i; (void)on; (void)code; }
API unsigned retro_get_region(void) { return 0; }
API void *retro_get_memory_data(unsigned id) { return id == MEMORY_SAVE_RAM ? save : NULL; }
API size_t retro_get_memory_size(unsigned id) { return id == MEMORY_SAVE_RAM ? SAVE_SIZE : 0; }
