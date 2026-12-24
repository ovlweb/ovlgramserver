package store

// InvalidateCollectiblePhoneFact also clears caches that store collectible
// phone facts separately from the base user projection.
func InvalidateCollectiblePhoneFact(cache any, id int64) {
	if c, ok := cache.(interface{ InvalidateCollectiblePhoneFact(int64) }); ok {
		c.InvalidateCollectiblePhoneFact(id)
	}
}
