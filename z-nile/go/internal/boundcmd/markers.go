package boundcmd

import "znile/internal/agentenv"

// AgentMarkers lists the environment variables by which each worker CLI marks its sessions, in the order they are looked for.
var AgentMarkers = agentenv.Markers

// AgentOwn lists z-nile's own session markers.
var AgentOwn = agentenv.Own
