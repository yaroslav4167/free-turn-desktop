//go:build linux && cgo

#include <gtk/gtk.h>
#include <webkit2/webkit2.h>
#include <stdio.h>
#include <string.h>

static GtkWidget *window;
static WebKitWebView *view;
static gboolean auth_mode, reading_cookies;
static const char *auth_error;
static const char *cookie_urls[]={"https://id.vk.com/","https://vk.com/","https://login.vk.com/","https://id.vk.ru/","https://m.vk.ru/","https://vk.ru/","https://login.vk.ru/"};
static int cookie_index;
static GString *cookie_header;
extern int ft_vk_session(char*, char*);
extern void ft_vk_manual(void);
static void emit(const char *event) { puts(event); fflush(stdout); }
static gboolean allowed(const char *uri) {
    if (!strcmp(uri,"about:blank")) return TRUE;
    GUri *u = g_uri_parse(uri, G_URI_FLAGS_NONE, NULL);
    if (!u) return FALSE;
    const char *host = g_uri_get_host(u), *scheme = g_uri_get_scheme(u);
    if (auth_mode) {
        gboolean ok = scheme && !strcmp(scheme,"https") && !g_uri_get_userinfo(u) &&
            (g_uri_get_port(u)==-1 || g_uri_get_port(u)==443) && host;
        g_uri_unref(u); return ok;
    }
    gboolean ok = scheme && !strcmp(scheme,"http") && !g_uri_get_userinfo(u) && g_uri_get_port(u)==8765 && host &&
        (!g_ascii_strcasecmp(host,"localhost") || !strcmp(host,"127.0.0.1") || !strcmp(host,"::1"));
    g_uri_unref(u);
    return ok;
}
static void close_window(void) { if (window) gtk_widget_destroy(window); }
static void destroyed(GtkWidget *widget, gpointer data) { window=NULL; view=NULL; emit("CLOSED"); gtk_main_quit(); }
static void reload_clicked(GtkButton *button, gpointer data) { if (view) webkit_web_view_reload(view); }
static void cookies_ready(GObject *manager, GAsyncResult *result, gpointer data) {
    GError *error=NULL;
    GList *cookies=webkit_cookie_manager_get_cookies_finish(WEBKIT_COOKIE_MANAGER(manager),result,&error);
    if (window && view && !error) {
        for (GList *p=cookies;p;p=p->next) {
            SoupCookie *cookie=p->data;
            const char *name=soup_cookie_get_name(cookie), *value=soup_cookie_get_value(cookie);
            if (!name || !value || strpbrk(name,";=\r\n") || strpbrk(value,";\r\n")) continue;
            if (cookie_header->len) g_string_append(cookie_header,"; ");
            g_string_append_printf(cookie_header,"%s=%s",name,value);
        }
    }
    g_list_free_full(cookies,(GDestroyNotify)soup_cookie_free);
    if (error) g_error_free(error);
    if (window && view && ++cookie_index<7) {
        webkit_cookie_manager_get_cookies(WEBKIT_COOKIE_MANAGER(manager),cookie_urls[cookie_index],NULL,cookies_ready,NULL);
        return;
    }
    if (window && view) {
        const char *ua=webkit_settings_get_user_agent(webkit_web_view_get_settings(view));
        ft_vk_session(cookie_header->str,(char*)(ua?ua:""));
    }
    reading_cookies=FALSE;
    g_string_free(cookie_header,TRUE); cookie_header=NULL;
}
static void capture_auth(void) {
    if (!view || reading_cookies) return;
    reading_cookies=TRUE;
    cookie_index=0;
    cookie_header=g_string_new("");
    WebKitCookieManager *manager=webkit_web_context_get_cookie_manager(webkit_web_view_get_context(view));
    webkit_cookie_manager_get_cookies(manager,cookie_urls[0],NULL,cookies_ready,NULL);
}
static void external_clicked(GtkButton *button, gpointer data) {
    if (!auth_mode) { emit("EXTERNAL"); close_window(); return; }
    ft_vk_manual(); capture_auth();
}
static void loaded(WebKitWebView *webview, WebKitLoadEvent event, gpointer data) {
    if (auth_mode && event==WEBKIT_LOAD_FINISHED) capture_auth();
}
static gboolean poll_auth(gpointer data) {
    if (!window || !view) return G_SOURCE_REMOVE;
    capture_auth(); return G_SOURCE_CONTINUE;
}
static gboolean load_failed(WebKitWebView *webview, WebKitLoadEvent event, const char *uri, GError *error, gpointer data) {
    // Cancellation is also reported when the user closes/reloads a page.
    if (g_error_matches(error, WEBKIT_NETWORK_ERROR, WEBKIT_NETWORK_ERROR_CANCELLED)) return TRUE;
    if (g_error_matches(error, WEBKIT_POLICY_ERROR, WEBKIT_POLICY_ERROR_FRAME_LOAD_INTERRUPTED_BY_POLICY_CHANGE)) return TRUE;
    emit("FAILED"); close_window(); return TRUE;
}
static gboolean decide(WebKitWebView *webview, WebKitPolicyDecision *decision, WebKitPolicyDecisionType type, gpointer data) {
    if (type==WEBKIT_POLICY_DECISION_TYPE_NAVIGATION_ACTION || type==WEBKIT_POLICY_DECISION_TYPE_NEW_WINDOW_ACTION) {
        WebKitNavigationAction *action = webkit_navigation_policy_decision_get_navigation_action(WEBKIT_NAVIGATION_POLICY_DECISION(decision));
        const char *uri = webkit_uri_request_get_uri(webkit_navigation_action_get_request(action));
        if (!allowed(uri) || type==WEBKIT_POLICY_DECISION_TYPE_NEW_WINDOW_ACTION) {
            if (auth_mode && allowed(uri) && type==WEBKIT_POLICY_DECISION_TYPE_NEW_WINDOW_ACTION)
                webkit_web_view_load_uri(webview,uri);
            webkit_policy_decision_ignore(decision); return TRUE;
        }
    } else if (type==WEBKIT_POLICY_DECISION_TYPE_RESPONSE && !webkit_response_policy_decision_is_mime_type_supported(WEBKIT_RESPONSE_POLICY_DECISION(decision))) {
        webkit_policy_decision_ignore(decision); return TRUE;
    }
    return FALSE;
}
static gboolean deny_permission(WebKitWebView *webview, WebKitPermissionRequest *request, gpointer data) { webkit_permission_request_deny(request); return TRUE; }
static void deny_download(WebKitWebContext *context, WebKitDownload *download, gpointer data) { webkit_download_cancel(download); }
static gboolean deny_upload(WebKitWebView *webview, WebKitFileChooserRequest *request, gpointer data) { webkit_file_chooser_request_cancel(request); return TRUE; }
static gboolean command_on_main(gpointer data) {
    int command=GPOINTER_TO_INT(data);
    if (window && command==1) { gtk_window_deiconify(GTK_WINDOW(window)); gtk_window_present(GTK_WINDOW(window)); }
    if (command==2) close_window();
    if (command==4 && auth_mode) close_window();
    if (command==5 && auth_mode && window) {
        GtkWidget *dialog=gtk_message_dialog_new(GTK_WINDOW(window),GTK_DIALOG_DESTROY_WITH_PARENT,GTK_MESSAGE_WARNING,GTK_BUTTONS_OK,"%s",auth_error);
        g_signal_connect_swapped(dialog,"response",G_CALLBACK(gtk_widget_destroy),dialog);
        gtk_widget_show(dialog);
    }
    return G_SOURCE_REMOVE;
}
void ft_captcha_command(int command) { g_idle_add(command_on_main,GINT_TO_POINTER(command)); }
int ft_captcha_run(const char *url, const char *title, const char *reload, const char *external, int auth, const char *notice) {
    auth_mode=auth!=0;
    auth_error=notice;
    g_set_prgname("freeturn");
    if (!gtk_init_check(NULL,NULL)) return 1;
    g_object_set(gtk_settings_get_default(),"gtk-application-prefer-dark-theme",TRUE,NULL);
    WebKitWebContext *context=webkit_web_context_new_ephemeral();
    g_signal_connect(context,"download-started",G_CALLBACK(deny_download),NULL);
    window=gtk_window_new(GTK_WINDOW_TOPLEVEL);
    gtk_window_set_title(GTK_WINDOW(window),title);
    gtk_window_set_skip_taskbar_hint(GTK_WINDOW(window),FALSE);
    gtk_window_set_default_size(GTK_WINDOW(window),720,700);
    gtk_widget_set_size_request(window,480,420);
    gtk_window_set_position(GTK_WINDOW(window),GTK_WIN_POS_CENTER);
    g_signal_connect(window,"destroy",G_CALLBACK(destroyed),NULL);
    GtkWidget *box=gtk_box_new(GTK_ORIENTATION_VERTICAL,0), *toolbar=gtk_box_new(GTK_ORIENTATION_HORIZONTAL,8);
    gtk_container_set_border_width(GTK_CONTAINER(toolbar),8);
    GtkWidget *reload_button=gtk_button_new_with_label(reload), *external_button=gtk_button_new_with_label(external);
    g_signal_connect(reload_button,"clicked",G_CALLBACK(reload_clicked),NULL);
    g_signal_connect(external_button,"clicked",G_CALLBACK(external_clicked),NULL);
    gtk_box_pack_start(GTK_BOX(toolbar),reload_button,FALSE,FALSE,0);
    gtk_box_pack_end(GTK_BOX(toolbar),external_button,FALSE,FALSE,0);
    gtk_box_pack_start(GTK_BOX(box),toolbar,FALSE,FALSE,0);
    // Captcha may play an audio file, but never needs camera/microphone capture.
    // Disable MediaStream before creating the view/device provider, not only
    // in the permission callback after a page has requested a device.
    WebKitSettings *settings=webkit_settings_new();
    webkit_settings_set_enable_media_stream(settings,FALSE);
    webkit_settings_set_enable_developer_extras(settings,FALSE);
    webkit_settings_set_javascript_can_open_windows_automatically(settings,FALSE);
    view=WEBKIT_WEB_VIEW(g_object_new(WEBKIT_TYPE_WEB_VIEW,"web-context",context,"settings",settings,NULL));
    g_object_unref(settings);
    g_object_unref(context);
    GdkRGBA background={14.0/255,15.0/255,20.0/255,1};
    webkit_web_view_set_background_color(view,&background);
    g_signal_connect(view,"decide-policy",G_CALLBACK(decide),NULL);
    g_signal_connect(view,"permission-request",G_CALLBACK(deny_permission),NULL);
    g_signal_connect(view,"run-file-chooser",G_CALLBACK(deny_upload),NULL);
    g_signal_connect(view,"load-failed",G_CALLBACK(load_failed),NULL);
    g_signal_connect(view,"load-changed",G_CALLBACK(loaded),NULL);
    gtk_box_pack_start(GTK_BOX(box),GTK_WIDGET(view),TRUE,TRUE,0);
    gtk_container_add(GTK_CONTAINER(window),box);
    gtk_widget_show_all(window);
    emit("READY");
    webkit_web_view_load_uri(view,url);
    if (auth_mode) g_timeout_add_seconds(2,poll_auth,NULL);
    gtk_main();
    return 0;
}
