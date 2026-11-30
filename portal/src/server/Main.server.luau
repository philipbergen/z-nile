--!strict
-- portal's server entry (c0184 scaffold): boots the server adapters as the features arrive.
require("./Cards").start()
require("./Plays").start()
require("./PickmanBests").start()
require("./BoardRelay").start()
