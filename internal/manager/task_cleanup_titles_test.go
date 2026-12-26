package manager

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

// The navbar's CleanUp must only touch the library it names, including not
// matching a sibling folder that merely shares the prefix.
func TestCleanupTitlesJobPathFilters(t *testing.T) {
	j := cleanupTitlesJob{paths: []string{"/data/Library/Organized"}}

	const want = "/data/Library/Organized/%"
	assert.Equal(t, want, j.sceneFilter().Path.Value)
	assert.Equal(t, want, j.imageFilter().Path.Value)

	// no paths means the whole library, as on the Settings page
	all := cleanupTitlesJob{}
	assert.Nil(t, all.sceneFilter().Path)
	assert.Nil(t, all.imageFilter().Path)
}
