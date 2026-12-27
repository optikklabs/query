package repository

import "testing"

func TestCollectionKey(t *testing.T) {
	for _, name := range []string{"", "orders", "Unreported", "~", "~orders", "~~orders"} {
		key := collectionKey(name)
		if key == "" || collectionName(key) != name || (key == "~") != (name == "") {
			t.Errorf("invalid collection mapping %q -> %q", name, key)
		}
	}
}
