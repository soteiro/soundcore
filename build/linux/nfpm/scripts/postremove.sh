#!/bin/sh
# Actualiza el menú tras quitar el lanzador y el ícono en el menú de aplicaciones.
update-desktop-database -q /usr/share/applications 2>/dev/null || true
gtk-update-icon-cache -q -t /usr/share/icons/hicolor 2>/dev/null || true
exit 0
