package game

// DeathContainer is one entry of the
// "storage:death-containers" query (the storage items'
// death hook, Storage.ts): a container that holds
// stackable essence-like items and empties them on death.
// Holds decides whether the container owns an item;
// Empty takes the stored contents out of it and returns
// them as items for the death drop; Varbit is the
// empty-on-death varbit the client reads; ToBankInPvp
// sends the contents to the bank instead of the ground
// when the death is in PvP.
type DeathContainer struct {
	Holds       func(Item) bool
	Empty       func(*Player, Item) []Item
	Varbit      string
	ToBankInPvp bool
}

// DeathContainersRequest is the payload of
// "storage:death-containers": content appends its
// containers; the death hook reads them.
type DeathContainersRequest struct {
	Containers []DeathContainer
}
