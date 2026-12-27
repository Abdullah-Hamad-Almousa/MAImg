#pragma once

#include <stdint.h>
#include <stdlib.h>
#include <string.h>
#include <gtk/gtk.h>
#include <webkit/webkit.h>

typedef struct {
    uintptr_t handle;
    GtkWindow *window;
} MaiImgHost;

typedef struct {
    WebKitScriptMessageReply *reply;
    JSCContext *context;
    char *value;
    gboolean failed;
} MaiImgReply;

int maiimg_run(MaiImgHost *host);
void maiimg_asset(WebKitURISchemeRequest *request, void *bytes, size_t length,
                  const char *type, const char *policy, unsigned status);
void maiimg_reply(MaiImgReply *reply, char *value, gboolean failed);
void maiimg_choose(MaiImgHost *host, uintptr_t handle, char *name, char *format);
