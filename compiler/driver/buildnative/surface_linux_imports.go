package buildnative

func addLinuxSurfaceImports(imports map[string]string) {
	add := func(library string, symbols ...string) {
		for _, name := range symbols {
			imports[name] = library
		}
	}
	add("libc.so.6",
		"clock_gettime", "fcntl", "getenv", "gettid", "memcmp", "memset", "mmap", "munmap",
		"pipe2", "pthread_sigmask", "read", "realloc", "sigaddset", "sigemptyset",
		"sigismember", "sigpending", "sigtimedwait", "strtod", "write",
	)
	add("libvulkan.so.1",
		"vkBindImageMemory", "vkCmdBeginRendering", "vkCmdBindVertexBuffers", "vkCmdBlitImage",
		"vkCmdCopyImageToBuffer", "vkCmdDraw", "vkCmdEndRendering", "vkCmdPipelineBarrier2",
		"vkCmdSetScissor", "vkCmdSetViewport", "vkCreateDescriptorSetLayout",
		"vkCreateGraphicsPipelines", "vkCreateImage", "vkCreateImageView", "vkCreateSampler",
		"vkCreateXlibSurfaceKHR", "vkDestroyImage", "vkDestroyImageView", "vkDestroySampler",
		"vkEnumerateDeviceExtensionProperties", "vkFlushMappedMemoryRanges",
		"vkGetImageMemoryRequirements", "vkGetPhysicalDeviceFeatures2",
		"vkGetPhysicalDeviceFormatProperties", "vkGetPhysicalDeviceImageFormatProperties",
		"vkGetPhysicalDeviceProperties", "vkInvalidateMappedMemoryRanges",
		"vkQueueSubmit2", "vkResetCommandPool",
	)
	add("libwayland-client.so.0", "wl_display_connect", "wl_proxy_add_listener",
		"wl_proxy_marshal_flags")
	add("libwayland-cursor.so.0", "wl_cursor_image_get_buffer", "wl_cursor_theme_destroy",
		"wl_cursor_theme_get_cursor", "wl_cursor_theme_load")
	add("libX11.so.6",
		"XChangeProperty", "XCloseDisplay", "XCloseIM", "XConvertSelection",
		"XCreateBitmapFromData", "XCreateIC", "XCreatePixmapCursor", "XCreateSimpleWindow",
		"XDefineCursor", "XDeleteProperty", "XDestroyIC", "XDestroyWindow", "XFilterEvent",
		"XFlush", "XFree", "XFreeCursor", "XFreeEventData", "XFreePixmap", "XGetDefault",
		"XGetEventData", "XGetICValues", "XGetSelectionOwner", "XGetWindowProperty",
		"XInternAtoms", "XMapWindow", "XNextEvent",
		"XOpenDisplay", "XOpenIM", "XPending", "XQueryExtension", "XRefreshKeyboardMapping",
		"XSelectInput", "XSetICFocus", "XSetSelectionOwner", "XSetWMProtocols", "XStoreName",
		"XTranslateCoordinates", "XUnsetICFocus", "XkbLookupKeySym", "XkbSelectEvents",
		"XkbSetDetectableAutoRepeat", "Xutf8LookupString",
		"XrmDestroyDatabase", "XrmGetResource", "XrmGetStringDatabase",
	)
	add("libX11-xcb.so.1", "XGetXCBConnection")
	add("libXi.so.6", "XIFreeDeviceInfo", "XIQueryDevice", "XIQueryVersion", "XISelectEvents")
	add("libXrandr.so.2", "XRRFreeCrtcInfo", "XRRFreeScreenResources", "XRRGetCrtcInfo",
		"XRRGetScreenResourcesCurrent", "XRRQueryExtension", "XRRSelectInput",
		"XRRUpdateConfiguration")
	add("libXcursor.so.1", "XcursorLibraryLoadCursor")
	add("libxcb.so.1", "xcb_change_property_checked", "xcb_change_window_attributes_checked",
		"xcb_get_property", "xcb_get_property_reply", "xcb_get_property_value",
		"xcb_get_property_value_length", "xcb_request_check", "xcb_send_event_checked")
	add("libxkbcommon.so.0",
		"xkb_compose_state_feed", "xkb_compose_state_get_status", "xkb_compose_state_get_utf8",
		"xkb_compose_state_new", "xkb_compose_state_reset", "xkb_compose_state_unref",
		"xkb_compose_table_new_from_locale", "xkb_compose_table_unref", "xkb_context_new",
		"xkb_context_unref", "xkb_keymap_key_repeats", "xkb_keymap_new_from_buffer",
		"xkb_keymap_unref", "xkb_keysym_to_utf8", "xkb_state_key_get_one_sym",
		"xkb_state_key_get_utf8", "xkb_state_mod_name_is_active", "xkb_state_new",
		"xkb_state_unref", "xkb_state_update_mask",
	)
	add("libxkbcommon-x11.so.0", "xkb_x11_get_core_keyboard_device_id",
		"xkb_x11_keymap_new_from_device", "xkb_x11_setup_xkb_extension",
		"xkb_x11_state_new_from_device")
	add("libharfbuzz.so.0",
		"hb_buffer_add_utf8", "hb_buffer_allocation_successful", "hb_buffer_create",
		"hb_buffer_destroy", "hb_buffer_get_glyph_infos", "hb_buffer_get_glyph_positions",
		"hb_buffer_guess_segment_properties", "hb_buffer_reset", "hb_buffer_set_direction",
		"hb_font_destroy", "hb_font_get_empty", "hb_ft_font_create_referenced",
		"hb_ft_font_set_load_flags", "hb_shape",
	)
	add("libfreetype.so.6", "FT_Done_Face", "FT_Done_FreeType", "FT_Init_FreeType", "FT_Load_Glyph",
		"FT_New_Face", "FT_Render_Glyph", "FT_Select_Size", "FT_Set_Pixel_Sizes")
}
