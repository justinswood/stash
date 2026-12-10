//go:build integration
// +build integration

package sqlite_test

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// A profile photo (migration 87) is written only through UpdateImage /
// DestroyImage. Two things would make it silently disappear or never show:
//   - the ordinary account Update (rename, role, password) writing the row
//     back without the photo, because userRow scans image_blob;
//   - a photo change that leaves updated_at alone, since the image URL is
//     ?t=<updated_at> and served immutable, so browsers keep the old picture.
func TestUserImageSurvivesUpdateAndBumpsTimestamp(t *testing.T) {
	runWithRollbackTxn(t, "TestUserImageSurvivesUpdateAndBumpsTimestamp", func(t *testing.T, ctx context.Context) {
		qb := db.User
		userID := makeUser(ctx, t, "image-user")

		has, err := qb.HasImage(ctx, userID)
		require.NoError(t, err)
		assert.False(t, has, "a new account has no photo")

		before, err := qb.Find(ctx, userID)
		require.NoError(t, err)

		time.Sleep(1100 * time.Millisecond) // the URL uses whole seconds
		img := []byte("\xff\xd8\xff\xe0 fake jpeg bytes")
		require.NoError(t, qb.UpdateImage(ctx, userID, img))

		after, err := qb.Find(ctx, userID)
		require.NoError(t, err)
		assert.Greater(t, after.UpdatedAt.Unix(), before.UpdatedAt.Unix(),
			"setting a photo must change the ?t= in its URL")

		// an unrelated account edit must not drop the photo
		after.Disabled = true
		require.NoError(t, qb.Update(ctx, after))
		got, err := qb.GetImage(ctx, userID)
		require.NoError(t, err)
		assert.Equal(t, img, got, "Update must leave image_blob untouched")

		time.Sleep(1100 * time.Millisecond)
		require.NoError(t, qb.DestroyImage(ctx, userID))
		has, err = qb.HasImage(ctx, userID)
		require.NoError(t, err)
		assert.False(t, has)
		cleared, err := qb.Find(ctx, userID)
		require.NoError(t, err)
		assert.Greater(t, cleared.UpdatedAt.Unix(), after.UpdatedAt.Unix(),
			"removing a photo must change the URL too")
	})
}
