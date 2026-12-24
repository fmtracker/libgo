package fmtracker

import (
	"context"
	"mime"
	"net/http"
	"net/url"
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
	ContentType string // image/jpeg, image/png, image/webp or, for a placeholder, image/svg+xml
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
