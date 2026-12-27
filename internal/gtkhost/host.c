//go:build freebsd || (linux && gtkhost)

#include "host.h"
#include "_cgo_export.h"

static const char *app_uri = "maiimg://app/";

void maiimg_asset(WebKitURISchemeRequest *request, void *bytes, size_t length,
                  const char *type, const char *policy, unsigned status) {
    GBytes *contents = g_bytes_new_with_free_func(bytes, length, free, bytes);
    GInputStream *stream = g_memory_input_stream_new_from_bytes(contents);
    WebKitURISchemeResponse *response = webkit_uri_scheme_response_new(stream, length);
    SoupMessageHeaders *headers = soup_message_headers_new(SOUP_MESSAGE_HEADERS_RESPONSE);
    soup_message_headers_set_content_type(headers, type, NULL);
    soup_message_headers_append(headers, "Content-Security-Policy", policy);
    soup_message_headers_append(headers, "X-Content-Type-Options", "nosniff");
    webkit_uri_scheme_response_set_http_headers(response, headers);
    webkit_uri_scheme_response_set_status(response, status, NULL);
    webkit_uri_scheme_response_set_content_type(response, type);
    webkit_uri_scheme_request_finish_with_response(request, response);
    g_object_unref(response);
    g_object_unref(stream);
    g_bytes_unref(contents);
}

static void load_asset(WebKitURISchemeRequest *request, gpointer data) {
    MaiImgHost *host = data;
    goGtkAsset(host->handle, request, (char *)webkit_uri_scheme_request_get_uri(request),
               (char *)webkit_uri_scheme_request_get_http_method(request));
}

static gboolean decide_policy(WebKitWebView *view, WebKitPolicyDecision *decision,
                              WebKitPolicyDecisionType type, gpointer data) {
    if (type == WEBKIT_POLICY_DECISION_TYPE_NEW_WINDOW_ACTION) {
        webkit_policy_decision_ignore(decision);
        return TRUE;
    }
    if (type != WEBKIT_POLICY_DECISION_TYPE_NAVIGATION_ACTION) {
        return FALSE;
    }
    WebKitNavigationAction *action = webkit_navigation_policy_decision_get_navigation_action(
        WEBKIT_NAVIGATION_POLICY_DECISION(decision));
    const char *uri = webkit_uri_request_get_uri(webkit_navigation_action_get_request(action));
    if (g_strcmp0(uri, app_uri) != 0) {
        webkit_policy_decision_ignore(decision);
        return TRUE;
    }
    return FALSE;
}

static gboolean deliver_reply(gpointer data) {
    MaiImgReply *message = data;
    if (message->failed) {
        webkit_script_message_reply_return_error_message(message->reply, message->value);
    } else {
        JSCValue *value = jsc_value_new_string(message->context, message->value);
        webkit_script_message_reply_return_value(message->reply, value);
        g_object_unref(value);
    }
    return G_SOURCE_REMOVE;
}

static void free_reply(gpointer data) {
    MaiImgReply *message = data;
    webkit_script_message_reply_unref(message->reply);
    g_object_unref(message->context);
    free(message->value);
    g_free(message);
}

void maiimg_reply(MaiImgReply *reply, char *value, gboolean failed) {
    reply->value = value;
    reply->failed = failed;
    g_idle_add_full(G_PRIORITY_DEFAULT, deliver_reply, reply, free_reply);
}

static gboolean receive_message(WebKitUserContentManager *manager, JSCValue *value,
                                WebKitScriptMessageReply *reply, gpointer data) {
    MaiImgHost *host = data;
    if (!jsc_value_is_string(value)) {
        webkit_script_message_reply_return_error_message(reply, "Invalid editor request.");
        return TRUE;
    }
    char *request = jsc_value_to_string(value);
    if (!request || strlen(request) > 16384) {
        webkit_script_message_reply_return_error_message(reply, "Invalid editor request size.");
        g_free(request);
        return TRUE;
    }
    MaiImgReply *message = g_new0(MaiImgReply, 1);
    message->reply = webkit_script_message_reply_ref(reply);
    message->context = g_object_ref(jsc_value_get_context(value));
    goGtkMessage(host->handle, request, message);
    g_free(request);
    return TRUE;
}

typedef struct {
    MaiImgHost *host;
    uintptr_t handle;
    char *name;
    char *format;
} FileChoice;

static void choice_finished(GObject *source, GAsyncResult *result, gpointer data) {
    FileChoice *choice = data;
    GtkFileDialog *dialog = GTK_FILE_DIALOG(source);
    GError *failure = NULL;
    GFile *file = choice->name ? gtk_file_dialog_save_finish(dialog, result, &failure)
                               : gtk_file_dialog_open_finish(dialog, result, &failure);
    char *path = NULL;
    const char *error = NULL;
    if (file) {
        path = g_file_get_path(file);
        g_object_unref(file);
        if (!path) {
            error = "Choose an image path on a local drive.";
        }
    } else if (failure && !g_error_matches(failure, GTK_DIALOG_ERROR, GTK_DIALOG_ERROR_DISMISSED) &&
               !g_error_matches(failure, GTK_DIALOG_ERROR, GTK_DIALOG_ERROR_CANCELLED)) {
        error = failure->message;
    }
    goGtkChoice(choice->handle, path, (char *)error);
    g_clear_error(&failure);
    g_free(path);
    free(choice->name);
    free(choice->format);
    g_free(choice);
}

static gboolean show_choice(gpointer data) {
    FileChoice *choice = data;
    gboolean save = choice->name != NULL;
    GtkFileDialog *dialog = gtk_file_dialog_new();
    gtk_file_dialog_set_title(dialog, save ? "Export copy" : "Open image");
    gtk_file_dialog_set_accept_label(dialog, save ? "Export" : "Open");
    gtk_file_dialog_set_modal(dialog, TRUE);
    GtkFileFilter *filter = gtk_file_filter_new();
    const char *extensions[] = {"jpg", "jpeg", "png", "gif"};
    gtk_file_filter_set_name(filter, save ? "Image copy" : "Images (JPEG, PNG, GIF)");
    for (int i = 0; i < 4; i++) {
        const char *extension = extensions[i];
        if (!save || g_strcmp0(choice->format, extension) == 0 ||
            (i == 0 && g_strcmp0(choice->format, "jpeg") == 0)) {
            gtk_file_filter_add_suffix(filter, extension);
        }
    }
    GListStore *filters = g_list_store_new(GTK_TYPE_FILE_FILTER);
    g_list_store_append(filters, filter);
    gtk_file_dialog_set_filters(dialog, G_LIST_MODEL(filters));
    gtk_file_dialog_set_default_filter(dialog, filter);
    g_object_unref(filters);
    g_object_unref(filter);
    if (save) {
        gtk_file_dialog_set_initial_name(dialog, choice->name);
        gtk_file_dialog_save(dialog, choice->host->window, NULL, choice_finished, choice);
    } else {
        gtk_file_dialog_open(dialog, choice->host->window, NULL, choice_finished, choice);
    }
    g_object_unref(dialog);
    return G_SOURCE_REMOVE;
}

void maiimg_choose(MaiImgHost *host, uintptr_t handle, char *name, char *format) {
    FileChoice *choice = g_new(FileChoice, 1);
    *choice = (FileChoice){host, handle, name, format};
    g_idle_add(show_choice, choice);
}

static void activate(GtkApplication *app, gpointer data) {
    MaiImgHost *host = data;
    WebKitWebContext *context = webkit_web_context_new();
    WebKitSecurityManager *security = webkit_web_context_get_security_manager(context);
    webkit_security_manager_register_uri_scheme_as_secure(security, "maiimg");
    webkit_security_manager_register_uri_scheme_as_display_isolated(security, "maiimg");
    webkit_security_manager_register_uri_scheme_as_cors_enabled(security, "maiimg");
    webkit_web_context_register_uri_scheme(context, "maiimg", load_asset, host, NULL);
    WebKitNetworkSession *session = webkit_network_session_new_ephemeral();
    WebKitWebView *view = g_object_new(WEBKIT_TYPE_WEB_VIEW, "web-context", context,
                                      "network-session", session, NULL);
    g_object_unref(session);
    g_object_unref(context);
    WebKitUserContentManager *manager = webkit_web_view_get_user_content_manager(view);
    g_signal_connect(manager, "script-message-with-reply-received::maiimg",
                     G_CALLBACK(receive_message), host);
    if (!webkit_user_content_manager_register_script_message_handler_with_reply(manager, "maiimg", NULL)) {
        g_application_quit(G_APPLICATION(app));
        return;
    }
    g_signal_connect(view, "decide-policy", G_CALLBACK(decide_policy), NULL);
    webkit_settings_set_enable_developer_extras(webkit_web_view_get_settings(view), FALSE);
    GdkRGBA background = {0.063, 0.071, 0.082, 1};
    webkit_web_view_set_background_color(view, &background);
    host->window = GTK_WINDOW(gtk_application_window_new(app));
    gtk_window_set_title(host->window, "MAImg");
    gtk_window_set_default_size(host->window, 1200, 800);
    gtk_widget_set_size_request(GTK_WIDGET(host->window), 740, 570);
    gtk_window_set_child(host->window, GTK_WIDGET(view));
    webkit_web_view_load_uri(view, app_uri);
    gtk_window_present(host->window);
}

int maiimg_run(MaiImgHost *host) {
    GtkApplication *app = gtk_application_new("website.modelai.MAImg", G_APPLICATION_NON_UNIQUE);
    g_signal_connect(app, "activate", G_CALLBACK(activate), host);
    int result = g_application_run(G_APPLICATION(app), 0, NULL);
    g_object_unref(app);
    return result;
}
