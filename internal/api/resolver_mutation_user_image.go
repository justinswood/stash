package api

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strings"

	"github.com/stashapp/stash/internal/manager"
	"github.com/stashapp/stash/pkg/image"
	"github.com/stashapp/stash/pkg/models"
	"github.com/stashapp/stash/pkg/utils"
)

// userImageMaxSize is the longest side, in pixels, a profile photo is stored
// at. It is shown at 38px in the navbar, so this covers high-DPI screens with
// room to spare while keeping a phone photo from landing in the blob store at
// several megabytes.
const userImageMaxSize = 256

func (r *mutationResolver) UserSetImage(ctx context.Context, input UserSetImageInput) (*models.User, error) {
	target, err := r.resolveTargetUserID(ctx, input.UserID)
	if err != nil {
		return nil, err
	}

	var data []byte
	if input.Image != nil && *input.Image != "" {
		// Data URLs only. ProcessImageInput would also fetch an http(s) URL,
		// which would let any account make the server request arbitrary URLs.
		if !strings.HasPrefix(*input.Image, "data:") {
			return nil, errors.New("image must be a data URL")
		}
		raw, err := utils.ProcessBase64Image(*input.Image)
		if err != nil {
			return nil, fmt.Errorf("decoding image: %w", err)
		}
		if data, err = shrinkUserImage(raw); err != nil {
			return nil, err
		}
	}

	var ret *models.User
	if err := r.withTxn(ctx, func(ctx context.Context) error {
		qb := r.repository.User
		u, err := qb.Find(ctx, target)
		if err != nil {
			return err
		}
		if u == nil {
			return errors.New("user not found")
		}
		if data == nil {
			err = qb.DestroyImage(ctx, target)
		} else {
			err = qb.UpdateImage(ctx, target, data)
		}
		if err != nil {
			return err
		}
		// re-read so updated_at, and with it image_path, reflects the change
		ret, err = qb.Find(ctx, target)
		return err
	}); err != nil {
		return nil, err
	}
	return ret, nil
}

func shrinkUserImage(raw []byte) ([]byte, error) {
	switch ct := http.DetectContentType(raw); ct {
	case "image/jpeg", "image/png", "image/webp":
	default:
		return nil, fmt.Errorf("unsupported image type %s: use JPEG, PNG or WebP", ct)
	}

	mgr := manager.GetInstance()
	encoder := image.NewThumbnailEncoder(mgr.FFMpeg, mgr.FFProbe, image.ClipPreviewOptions{
		InputArgs:  mgr.Config.GetTranscodeInputArgs(),
		OutputArgs: mgr.Config.GetTranscodeOutputArgs(),
		Preset:     mgr.Config.GetPreviewPreset().String(),
	})
	thumb, err := encoder.GetThumbnailFromData(raw, userImageMaxSize)
	if err != nil {
		if errors.Is(err, image.ErrNotSupportedForThumbnail) {
			return nil, errors.New("animated images are not supported")
		}
		return nil, fmt.Errorf("resizing image: %w", err)
	}
	// A small original can re-encode larger than itself; keep the smaller one.
	if len(thumb) >= len(raw) {
		return raw, nil
	}
	return thumb, nil
}
