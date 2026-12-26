//go:build integration
// +build integration

package manager

import (
	"context"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/stashapp/stash/internal/manager/config"
	"github.com/stashapp/stash/pkg/job"
	"github.com/stashapp/stash/pkg/models"
	"github.com/stashapp/stash/pkg/sqlite"
	"github.com/stashapp/stash/pkg/txn"
)

// A job works on the library, not on what the account that queued it may see.
// Scoped to somebody's content restrictions, a scan, clean or generate would
// silently skip the hidden scenes and still report success.
//
// The account itself must survive, though: ratings and favourites are stored
// per user, and an export or import reads and writes them as that user.
func TestJobContext(t *testing.T) {
	cfg := config.InitializeEmpty()

	db := sqlite.NewDatabase()
	require.NoError(t, db.Open(filepath.Join(t.TempDir(), "test.sqlite")))
	defer db.Close()

	user := models.User{Username: "restricted", PasswordHash: "x"}
	tag := models.Tag{Name: "hidden"}
	require.NoError(t, txn.WithTxn(context.Background(), db, func(ctx context.Context) error {
		if err := db.User.Create(ctx, &user); err != nil {
			return err
		}
		if err := db.Tag.Create(ctx, &tag); err != nil {
			return err
		}
		rating := 80
		ctx = sqlite.WithHistoryUser(ctx, user.ID)
		if err := db.Scene.Create(ctx, &models.Scene{Title: "hidden", TagIDs: models.NewRelatedIDs([]int{tag.ID})}, nil); err != nil {
			return err
		}
		return db.Scene.Create(ctx, &models.Scene{Title: "visible", Rating: &rating}, nil)
	}))

	// titles of every scene the context can see, and the ratings it reads
	query := func(ctx context.Context) (titles []string, ratings []int) {
		require.NoError(t, txn.WithReadTxn(ctx, db, func(ctx context.Context) error {
			result, err := db.Scene.Query(ctx, models.SceneQueryOptions{})
			if err != nil {
				return err
			}
			scenes, err := db.Scene.FindMany(ctx, result.IDs)
			for _, s := range scenes {
				titles = append(titles, s.Title)
				if s.Rating != nil {
					ratings = append(ratings, *s.Rating)
				}
			}
			return err
		}))
		return
	}

	ctx := sqlite.WithHistoryUser(context.Background(), user.ID)
	ctx = sqlite.WithContentRestrictions(ctx, models.ContentRestrictions{ExcludedTagIDs: []int{tag.ID}})

	titles, _ := query(ctx)
	require.Equal(t, []string{"visible"}, titles, "the request itself must be restricted, or this test proves nothing")

	m := initJobManager(cfg)
	defer m.Stop()

	for name, queue := range map[string]func(context.Context, string, job.JobExec) int{
		"Add":   m.Add,
		"Start": m.Start,
	} {
		t.Run(name, func(t *testing.T) {
			var titles []string
			var ratings []int
			done := make(chan struct{})
			queue(ctx, "test", job.MakeJobExec(func(ctx context.Context, _ *job.Progress) error {
				defer close(done)
				titles, ratings = query(ctx)
				return nil
			}))
			<-done

			assert.ElementsMatch(t, []string{"hidden", "visible"}, titles)
			assert.Equal(t, []int{80}, ratings)
		})
	}
}
