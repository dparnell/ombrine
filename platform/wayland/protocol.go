//go:build linux

package wayland

// Protocol descriptions: the event signatures of every interface the
// client binds (needed to decode, and to consume file descriptors of,
// every incoming message) and the request opcodes it sends. Written by
// hand from wayland.xml, xdg-shell.xml and the staging/unstable protocols
// (xdg-decoration-unstable-v1, viewporter, fractional-scale-v1,
// cursor-shape-v1, primary-selection-unstable-v1).

type evSig struct {
	name     string
	sig      string
	newIface *iface // interface of a server-created object ('n' argument)
}

type iface struct {
	name   string
	events []evSig
}

var (
	ifDisplay = &iface{name: "wl_display", events: []evSig{
		{name: "error", sig: "ous"},
		{name: "delete_id", sig: "u"},
	}}
	ifRegistry = &iface{name: "wl_registry", events: []evSig{
		{name: "global", sig: "usu"},
		{name: "global_remove", sig: "u"},
	}}
	ifCallback   = &iface{name: "wl_callback", events: []evSig{{name: "done", sig: "u"}}}
	ifCompositor = &iface{name: "wl_compositor"}
	ifSurface    = &iface{name: "wl_surface", events: []evSig{
		{name: "enter", sig: "o"},
		{name: "leave", sig: "o"},
		{name: "preferred_buffer_scale", sig: "i"},
		{name: "preferred_buffer_transform", sig: "u"},
	}}
	ifRegion  = &iface{name: "wl_region"}
	ifShm     = &iface{name: "wl_shm", events: []evSig{{name: "format", sig: "u"}}}
	ifShmPool = &iface{name: "wl_shm_pool"}
	ifBuffer  = &iface{name: "wl_buffer", events: []evSig{{name: "release", sig: ""}}}
	ifSeat    = &iface{name: "wl_seat", events: []evSig{
		{name: "capabilities", sig: "u"},
		{name: "name", sig: "s"},
	}}
	ifPointer = &iface{name: "wl_pointer", events: []evSig{
		{name: "enter", sig: "uoff"},
		{name: "leave", sig: "uo"},
		{name: "motion", sig: "uff"},
		{name: "button", sig: "uuuu"},
		{name: "axis", sig: "uuf"},
		{name: "frame", sig: ""},
		{name: "axis_source", sig: "u"},
		{name: "axis_stop", sig: "uu"},
		{name: "axis_discrete", sig: "ui"},
		{name: "axis_value120", sig: "ui"},
		{name: "axis_relative_direction", sig: "uu"},
	}}
	ifKeyboard = &iface{name: "wl_keyboard", events: []evSig{
		{name: "keymap", sig: "uhu"},
		{name: "enter", sig: "uoa"},
		{name: "leave", sig: "uo"},
		{name: "key", sig: "uuuu"},
		{name: "modifiers", sig: "uuuuu"},
		{name: "repeat_info", sig: "ii"},
	}}
	ifOutput = &iface{name: "wl_output", events: []evSig{
		{name: "geometry", sig: "iiiiissi"},
		{name: "mode", sig: "uiii"},
		{name: "done", sig: ""},
		{name: "scale", sig: "i"},
		{name: "name", sig: "s"},
		{name: "description", sig: "s"},
	}}
	ifDataDeviceManager = &iface{name: "wl_data_device_manager"}
	ifDataSource        = &iface{name: "wl_data_source", events: []evSig{
		{name: "target", sig: "?s"},
		{name: "send", sig: "sh"},
		{name: "cancelled", sig: ""},
		{name: "dnd_drop_performed", sig: ""},
		{name: "dnd_finished", sig: ""},
		{name: "action", sig: "u"},
	}}
	ifDataOffer = &iface{name: "wl_data_offer", events: []evSig{
		{name: "offer", sig: "s"},
		{name: "source_actions", sig: "u"},
		{name: "action", sig: "u"},
	}}
	ifDataDevice = &iface{name: "wl_data_device", events: []evSig{
		{name: "data_offer", sig: "n", newIface: ifDataOffer},
		{name: "enter", sig: "uoff?o"},
		{name: "leave", sig: ""},
		{name: "motion", sig: "uff"},
		{name: "drop", sig: ""},
		{name: "selection", sig: "?o"},
	}}
	ifWmBase     = &iface{name: "xdg_wm_base", events: []evSig{{name: "ping", sig: "u"}}}
	ifXdgSurface = &iface{name: "xdg_surface", events: []evSig{{name: "configure", sig: "u"}}}
	ifToplevel   = &iface{name: "xdg_toplevel", events: []evSig{
		{name: "configure", sig: "iia"},
		{name: "close", sig: ""},
		{name: "configure_bounds", sig: "ii"},
		{name: "wm_capabilities", sig: "a"},
	}}
	ifDecorationManager  = &iface{name: "zxdg_decoration_manager_v1"}
	ifToplevelDecoration = &iface{name: "zxdg_toplevel_decoration_v1", events: []evSig{
		{name: "configure", sig: "u"},
	}}
	ifViewporter         = &iface{name: "wp_viewporter"}
	ifViewport           = &iface{name: "wp_viewport"}
	ifFractionalScaleMgr = &iface{name: "wp_fractional_scale_manager_v1"}
	ifFractionalScale    = &iface{name: "wp_fractional_scale_v1", events: []evSig{{name: "preferred_scale", sig: "u"}}}
	ifCursorShapeManager = &iface{name: "wp_cursor_shape_manager_v1"}
	ifCursorShapeDevice  = &iface{name: "wp_cursor_shape_device_v1"}
	ifPrimaryManager     = &iface{name: "zwp_primary_selection_device_manager_v1"}
	ifPrimaryOffer       = &iface{name: "zwp_primary_selection_offer_v1", events: []evSig{{name: "offer", sig: "s"}}}
	ifPrimarySource      = &iface{name: "zwp_primary_selection_source_v1", events: []evSig{
		{name: "send", sig: "sh"},
		{name: "cancelled", sig: ""},
	}}
	ifPrimaryDevice = &iface{name: "zwp_primary_selection_device_v1", events: []evSig{
		{name: "data_offer", sig: "n", newIface: ifPrimaryOffer},
		{name: "selection", sig: "?o"},
	}}
)

// Request opcodes.
const (
	// wl_display
	opDisplaySync        = 0
	opDisplayGetRegistry = 1
	// wl_registry
	opRegistryBind = 0
	// wl_compositor
	opCompositorCreateSurface = 0
	opCompositorCreateRegion  = 1
	// wl_surface
	opSurfaceDestroy        = 0
	opSurfaceAttach         = 1
	opSurfaceDamage         = 2
	opSurfaceFrame          = 3
	opSurfaceSetOpaque      = 4
	opSurfaceSetInput       = 5
	opSurfaceCommit         = 6
	opSurfaceSetBufferScale = 8
	opSurfaceDamageBuffer   = 9
	// wl_region
	opRegionDestroy = 0
	opRegionAdd     = 1
	// wl_shm
	opShmCreatePool = 0
	// wl_shm_pool
	opPoolCreateBuffer = 0
	opPoolDestroy      = 1
	// wl_buffer
	opBufferDestroy = 0
	// wl_seat
	opSeatGetPointer  = 0
	opSeatGetKeyboard = 1
	opSeatRelease     = 3
	// wl_pointer
	opPointerSetCursor = 0
	opPointerRelease   = 1
	// wl_keyboard
	opKeyboardRelease = 0
	// wl_output
	opOutputRelease = 0
	// wl_data_device_manager
	opDDMCreateSource = 0
	opDDMGetDevice    = 1
	// wl_data_source
	opSourceOffer   = 0
	opSourceDestroy = 1
	// wl_data_offer
	opOfferReceive = 1
	opOfferDestroy = 2
	// wl_data_device
	opDeviceSetSelection = 1
	opDeviceRelease      = 2
	// xdg_wm_base
	opWmBaseDestroy       = 0
	opWmBaseGetXdgSurface = 2
	opWmBasePong          = 3
	// xdg_surface
	opXdgSurfaceDestroy      = 0
	opXdgSurfaceGetToplevel  = 1
	opXdgSurfaceSetGeometry  = 3
	opXdgSurfaceAckConfigure = 4
	// xdg_toplevel
	opToplevelDestroy         = 0
	opToplevelSetTitle        = 2
	opToplevelSetAppID        = 3
	opToplevelSetMinSize      = 8
	opToplevelSetFullscreen   = 11
	opToplevelUnsetFullscreen = 12
	// zxdg_decoration_manager_v1
	opDecoMgrGetToplevelDecoration = 1
	// zxdg_toplevel_decoration_v1
	opDecoDestroy = 0
	opDecoSetMode = 1
	// wp_viewporter / wp_viewport
	opViewporterGetViewport = 1
	opViewportDestroy       = 0
	opViewportSetDest       = 2
	// wp_fractional_scale_manager_v1 / wp_fractional_scale_v1
	opFracMgrGetFractionalScale = 1
	opFracDestroy               = 0
	// wp_cursor_shape_manager_v1 / device
	opCursorShapeMgrGetPointer = 1
	opCursorShapeDestroy       = 0
	opCursorShapeSetShape      = 1
	// zwp_primary_selection_device_manager_v1
	opPrimaryMgrCreateSource = 0
	opPrimaryMgrGetDevice    = 1
	// zwp_primary_selection_device_v1
	opPrimaryDeviceSetSelection = 0
	opPrimaryDeviceDestroy      = 1
	// zwp_primary_selection_offer_v1
	opPrimaryOfferReceive = 0
	opPrimaryOfferDestroy = 1
	// zwp_primary_selection_source_v1
	opPrimarySourceOffer   = 0
	opPrimarySourceDestroy = 1
)

// Enum values.
const (
	shmFormatARGB8888 = 0
	shmFormatXRGB8888 = 1

	seatCapPointer  = 1
	seatCapKeyboard = 2

	keymapFormatXKBV1 = 1

	pointerButtonPressed = 1
	axisVertical         = 0
	axisHorizontal       = 1
	axisSourceWheel      = 0
	axisSourceFinger     = 1

	toplevelStateMaximized  = 1
	toplevelStateFullscreen = 2

	decorationModeServerSide = 2
)

// Linux input button codes.
const (
	btnLeft    = 0x110
	btnRight   = 0x111
	btnMiddle  = 0x112
	btnSide    = 0x113
	btnExtra   = 0x114
	btnForward = 0x115
	btnBack    = 0x116
)
