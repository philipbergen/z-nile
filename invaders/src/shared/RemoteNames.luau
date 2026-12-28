--!strict
-- Remotes: shared folder and RemoteEvent name constants for Invaders (f0218).
-- ReplicatedStorage.Invaders.Remotes holds these events; f0219 adds its end-of-run events alongside them.
return table.freeze({
	FOLDER = "Invaders",
	REMOTES = "Remotes",
	READY = "Ready",
	INPUT = "Input",
	SNAPSHOT = "Snapshot",
})
