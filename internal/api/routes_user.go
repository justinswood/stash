package api

import (
	"context"
	"errors"
	"net/http"
	"strconv"

	"github.com/go-chi/chi/v5"

	"github.com/stashapp/stash/pkg/logger"
	"github.com/stashapp/stash/pkg/utils"
)

type UserImageFinder interface {
	GetImage(ctx context.Context, userID int) ([]byte, error)
}

// userRoutes serves account profile photos. Like every non-share route it sits
// behind authenticateHandler, so only logged-in accounts can fetch one.
type userRoutes struct {
	routes
	userFinder UserImageFinder
}

func (rs userRoutes) Routes() chi.Router {
	r := chi.NewRouter()
	r.Get("/{userId}/image", rs.Image)
	return r
}

func (rs userRoutes) Image(w http.ResponseWriter, r *http.Request) {
	userID, err := strconv.Atoi(chi.URLParam(r, "userId"))
	if err != nil {
		http.Error(w, http.StatusText(http.StatusNotFound), http.StatusNotFound)
		return
	}

	var img []byte
	readTxnErr := rs.withReadTxn(r, func(ctx context.Context) error {
		var err error
		img, err = rs.userFinder.GetImage(ctx, userID)
		return err
	})
	if errors.Is(readTxnErr, context.Canceled) {
		return
	}
	if readTxnErr != nil {
		logger.Warnf("read transaction error on fetch user image: %v", readTxnErr)
	}
	// No default image: the UI shows the initial when image_path is null.
	if len(img) == 0 {
		http.Error(w, http.StatusText(http.StatusNotFound), http.StatusNotFound)
		return
	}

	utils.ServeImage(w, r, img)
}
