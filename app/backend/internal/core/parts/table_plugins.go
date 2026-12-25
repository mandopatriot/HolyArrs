package parts

// The media server and list hooks: a plugin that acts as a media server or
// reads Outside lists polls them for work. They are part of the core app,
// like the other plugin hooks, and so are the emails a plugin sends.
func init() {
	for _, r := range []string{"GET /api/v1/plugin-hooks/mediaserver", "POST /api/v1/plugin-hooks/mediaserver",
		"GET /api/v1/plugin-hooks/lists", "POST /api/v1/plugin-hooks/lists",
		"GET /api/v1/plugin-hooks/email", "POST /api/v1/plugin-hooks/email",
		"GET /api/v1/plugin-readers", "PUT /api/v1/plugin-readers", "DELETE /api/v1/plugin-readers/{id}",
		"GET /api/v1/plugin-emails/leave/{link}", "POST /api/v1/plugin-emails/leave/{link}"} {
		routeOwners[r] = Core
	}
	// The picker of lists plugins offer belongs to Outside lists.
	routeOwners["GET /api/v1/outside-lists/plugin-lists"] = Media
}
