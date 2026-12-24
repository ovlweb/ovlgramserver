package giftpack

import "telesrv/internal/domain"

// Telegram gifts often share the same pattern file. Keep reusable prepared
// bytes within one import without retaining the expanded JSON of an entire ZIP.
const maxImportAnimationCacheBytes = 32 << 20

type importAnimations struct {
	preparer Preparer
	assets   AssetResolver
	uses     map[string]int
	prepared map[string]domain.StarGiftAnimation
	bytes    int
}

func newImportAnimations(preparer Preparer, assets AssetResolver, manifest Manifest) *importAnimations {
	a := &importAnimations{
		preparer: preparer,
		assets:   assets,
		uses:     make(map[string]int),
		prepared: make(map[string]domain.StarGiftAnimation),
	}
	for _, path := range AssetPaths(manifest) {
		a.uses[path]++
	}
	return a
}

func (a *importAnimations) prepare(path string) (domain.StarGiftAnimation, error) {
	if prepared, ok := a.prepared[path]; ok {
		return prepared, nil
	}
	raw, err := a.assets.Open(path)
	if err != nil {
		return domain.StarGiftAnimation{}, err
	}
	animation, err := preparePackAnimation(a.preparer, path, raw)
	if err != nil {
		return domain.StarGiftAnimation{}, err
	}
	size := len(animation.JSON) + len(animation.TGS)
	if a.uses[path] > 1 && size <= maxImportAnimationCacheBytes-a.bytes {
		a.prepared[path] = animation
		a.bytes += size
	}
	return animation, nil
}

func preparePackAnimation(preparer Preparer, path string, raw []byte) (domain.StarGiftAnimation, error) {
	if reusable, ok := preparer.(interface {
		PreparePackAnimation(string, []byte) (domain.StarGiftAnimation, error)
	}); ok {
		return reusable.PreparePackAnimation(path, raw)
	}
	return preparer.PrepareAnimation(path, raw)
}
