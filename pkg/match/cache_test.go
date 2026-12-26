package match

import (
	"context"
	"testing"

	"github.com/stashapp/stash/pkg/models"
	"github.com/stashapp/stash/pkg/models/mocks"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
)

// notIgnored matches a filter that leaves out objects flagged "ignore auto tag".
func notIgnored(v *bool) bool { return v != nil && !*v }

// A cached run must query the names once, however many paths are matched, and
// must still respect the separators and word boundaries of nameMatchesPath.
func TestCachePerformers(t *testing.T) {
	ctx := context.Background()
	db := mocks.NewDatabase()
	db.Performer.On("Query", ctx, mock.MatchedBy(func(f *models.PerformerFilterType) bool {
		return notIgnored(f.IgnoreAutoTag)
	}), mock.Anything).Return([]*models.Performer{
		{ID: 1, Name: "Foo Bar"},
		{ID: 2, Name: "J Smith"}, // single letter word: not in the path's words
		{ID: 3, Name: "Élodie Doe"},
	}, 3, nil).Once()

	cache := &Cache{}
	for path, want := range map[string][]int{
		"/x/foo.bar - title.mp4":          {1},
		"/x/FOOBAR.mp4":                   {1},
		"/x/aafoo bar.mp4":                nil,
		"/x/foo/bar.mp4":                  nil,
		"/x/J Smith and Foo Bar - it.mp4": {1, 2},
		"/x/élodie doe.mp4":               {3},
	} {
		got, err := PathToPerformers(ctx, path, db.Performer, cache, false)
		assert.NoError(t, err)

		var ids []int
		for _, p := range got {
			ids = append(ids, p.ID)
		}
		assert.Equal(t, want, ids, path)
	}

	db.AssertExpectations(t)
}

// The studio nearest the end of the path wins, whether by name or alias.
func TestCacheStudio(t *testing.T) {
	ctx := context.Background()
	db := mocks.NewDatabase()
	db.Studio.On("Query", ctx, mock.MatchedBy(func(f *models.StudioFilterType) bool {
		return notIgnored(f.IgnoreAutoTag)
	}), mock.Anything).Return([]*models.Studio{{ID: 1, Name: "Alpha"}, {ID: 2, Name: "Beta"}}, 2, nil).Once()
	db.Studio.On("GetAliases", ctx, 1).Return([]string{"Omega"}, nil).Once()
	db.Studio.On("GetAliases", ctx, 2).Return(nil, nil).Once()

	cache := &Cache{}
	for path, want := range map[string]int{
		"/alpha/beta/x.mp4":       2,
		"/beta/alpha/x.mp4":       1,
		"/alpha/beta/omega x.mp4": 1,
	} {
		got, err := PathToStudio(ctx, path, db.Studio, cache, false)
		assert.NoError(t, err)
		if assert.NotNil(t, got, path) {
			assert.Equal(t, want, got.ID, path)
		}
	}

	got, err := PathToStudio(ctx, "/none/x.mp4", db.Studio, cache, false)
	assert.NoError(t, err)
	assert.Nil(t, got)

	db.AssertExpectations(t)
}

func TestCacheTags(t *testing.T) {
	ctx := context.Background()
	db := mocks.NewDatabase()
	db.Tag.On("Query", ctx, mock.MatchedBy(func(f *models.TagFilterType) bool {
		return notIgnored(f.IgnoreAutoTag)
	}), mock.Anything).Return([]*models.Tag{{ID: 1, Name: "Gym"}, {ID: 2, Name: "Pool"}}, 2, nil).Once()
	db.Tag.On("GetAliases", ctx, 1).Return([]string{"Workout"}, nil).Once()
	db.Tag.On("GetAliases", ctx, 2).Return(nil, nil).Once()

	cache := &Cache{}
	for path, want := range map[string]int{"/x/the gym.mp4": 1, "/x/workout gym.mp4": 1, "/x/gymnast.mp4": 0} {
		got, err := PathToTags(ctx, path, db.Tag, cache, false)
		assert.NoError(t, err)
		if want == 0 {
			assert.Empty(t, got, path)
		} else if assert.Len(t, got, 1, path) {
			assert.Equal(t, want, got[0].ID, path)
		}
	}

	db.AssertExpectations(t)
}
