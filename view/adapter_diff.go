package view

// ChangeKind identifies one Adapter data change.
type ChangeKind uint8

const (
	ChangeInsert ChangeKind = iota
	ChangeRemove
	ChangeMove
	ChangeContent
)

// AdapterChange describes one change to apply to a virtual list.
type AdapterChange struct {
	Kind        ChangeKind
	Position    int
	NewPosition int
	Count       int
	Payload     any
}

// KeyedDiff computes a reusable keyed comparison.
type KeyedDiff[T any, K comparable] struct {
	Removed  []AdapterChange
	Inserted []AdapterChange
	Changed  []AdapterChange
	Moved    []AdapterChange
}

// DiffKeyedSlices compares old and new items by key. Content equality decides
// whether an item present in both versions needs a content notification.
func DiffKeyedSlices[T any, K comparable](
	oldItems, newItems []T,
	key func(T) K,
	contentEqual func(oldItem, newItem T) bool,
	payload func(oldItem, newItem T) any,
) KeyedDiff[T, K] {
	var result KeyedDiff[T, K]
	if key == nil || contentEqual == nil {
		return result
	}
	oldIndex := make(map[K]int, len(oldItems))
	oldCommon := make([]K, 0, len(oldItems))
	for position, item := range oldItems {
		oldIndex[key(item)] = position
	}
	newIndex := make(map[K]int, len(newItems))
	newCommon := make([]K, 0, len(newItems))
	for position, item := range newItems {
		k := key(item)
		newIndex[k] = position
		oldPosition, exists := oldIndex[k]
		if !exists {
			result.Inserted = append(result.Inserted, AdapterChange{
				Kind: ChangeInsert, Position: position, Count: 1,
			})
			continue
		}
		if !contentEqual(oldItems[oldPosition], item) {
			var changePayload any
			if payload != nil {
				changePayload = payload(oldItems[oldPosition], item)
			}
			result.Changed = append(result.Changed, AdapterChange{
				Kind: ChangeContent, Position: position, Count: 1, Payload: changePayload,
			})
		}
	}
	for position, item := range oldItems {
		if _, exists := newIndex[key(item)]; !exists {
			result.Removed = append(result.Removed, AdapterChange{
				Kind: ChangeRemove, Position: position, Count: 1,
			})
		}
	}
	for _, item := range oldItems {
		if _, exists := newIndex[key(item)]; exists {
			oldCommon = append(oldCommon, key(item))
		}
	}
	for _, item := range newItems {
		if _, exists := oldIndex[key(item)]; exists {
			newCommon = append(newCommon, key(item))
		}
	}
	if len(oldCommon) == len(newCommon) {
		for index := range oldCommon {
			if oldCommon[index] == newCommon[index] {
				continue
			}
			result.Moved = append(result.Moved, AdapterChange{
				Kind: ChangeMove, Position: oldIndex[oldCommon[index]],
				NewPosition: newIndex[newCommon[index]], Count: 1,
			})
		}
	}
	return result
}
