package fmtracker

import (
	"context"
	"fmt"
	"mime"
	"net/http"
	"net/url"
	"strings"
)

// ArtSize is how large an image to ask for.
type ArtSize string

// Sizes of images. An empty [ArtSize] is medium.
const (
	ArtSmall  ArtSize = "small"
	ArtMedium ArtSize = "medium"
	ArtLarge  ArtSize = "large"
)

// Art is an image.
type Art struct {
	ContentType string // image/jpeg, image/png, image/webp, image/gif or, for a placeholder, image/svg+xml
	Data        []byte
}

// IsPlaceholder reports whether the server sent a drawing instead of an image. It does so when it
// finds none, but also when its sources do not answer, so the next request may get a real one.
func (a *Art) IsPlaceholder() bool { return a.ContentType == "image/svg+xml" }

// AlbumArt returns the cover of an album.
func (c *Client) AlbumArt(ctx context.Context, albumID int64, size ArtSize) (*Art, error) {
	return c.art(ctx, idPath("/v1/art/albums/", albumID), size)
}

// ArtistArt returns an image of an artist.
func (c *Client) ArtistArt(ctx context.Context, artistID int64, size ArtSize) (*Art, error) {
	return c.art(ctx, idPath("/v1/art/artists/", artistID), size)
}

// TrackArt returns the cover of the album a track was played from most, or else the image of its
// artist.
func (c *Client) TrackArt(ctx context.Context, trackID int64, size ArtSize) (*Art, error) {
	return c.art(ctx, idPath("/v1/art/tracks/", trackID), size)
}

// Image returns an image that users supplied, at the path a field such as [Scrobble.Cover] or
// [Profile.Avatar] has. Anyone who has the path can open it, also after the user turns private. It
// stops working once the image is replaced or removed.
func (c *Client) Image(ctx context.Context, path string) (*Art, error) {
	// Anything else would change the host the token goes to.
	if !strings.HasPrefix(path, "/") {
		return nil, fmt.Errorf("fmtracker: image path %q does not start with /", path)
	}
	return c.art(ctx, path, "")
}

// SetCover sets the image of a track for the user's own plays: a JPEG, PNG or WebP image of at most
// 1 MB. One user's covers hold at most 100 MB together, and 500 of them an hour can be new. It
// needs a token that may scrobble.
func (c *Client) SetCover(ctx context.Context, trackID int64, image []byte) error {
	return c.sendImage(ctx, idPath("/v1/me/covers/", trackID), image)
}

// RemoveCover goes back to the usual art for a track, if the user had set a cover. It needs a token
// that may scrobble.
func (c *Client) RemoveCover(ctx context.Context, trackID int64) error {
	return c.exec(ctx, http.MethodDelete, idPath("/v1/me/covers/", trackID), nil)
}

func (c *Client) art(ctx context.Context, path string, size ArtSize) (*Art, error) {
	query := url.Values{}
	setString(query, "size", string(size))
	header, body, err := c.send(ctx, http.MethodGet, path, query, nil)
	if err != nil {
		return nil, err
	}
	contentType := header.Get("Content-Type")
	if mediaType, _, err := mime.ParseMediaType(contentType); err == nil {
		contentType = mediaType // without parameters
	}
	return &Art{ContentType: contentType, Data: body}, nil
}
