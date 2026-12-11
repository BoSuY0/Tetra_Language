#ifndef TETRA_SURFACE_LINUX_GRAPH_H
#define TETRA_SURFACE_LINUX_GRAPH_H

#include "surface_linux_device.h"

bool surface_graph_import_size(SurfaceGraph *, int, int *, int *);
void surface_graph_detach_atlas(SurfaceGraph *, SurfaceAtlas *);
bool surface_graph_attach_atlas(SurfaceGraph *, SurfaceAtlas *, int);
int surface_graph_clear_atlas(SurfaceGraph *, int);
void surface_graph_build_state(SurfaceGraph *, uint64_t *, uint64_t *);

#endif
