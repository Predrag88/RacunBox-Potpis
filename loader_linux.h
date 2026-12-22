#include <gtk/gtk.h>

GtkWidget *loader_new(void);
void loader_show(GtkWidget *loader, gboolean dark);
void loader_hide(GtkWidget *loader);
gboolean loader_visible(GtkWidget *loader);
