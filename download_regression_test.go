package whatsmeow

import (
	"bytes"
	"context"
	"crypto/sha256"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"google.golang.org/protobuf/proto"

	"github.com/polymorfa/hypermeow/proto/waE2E"
)

func TestDownloadMediaWithMatchingHashes(t *testing.T) {
	payload := []byte("synthetic media")
	digest := sha256.Sum256(payload)
	key := bytes.Repeat([]byte{1}, 32)
	bundle := &waE2E.MessageHistoryBundle{
		DirectPath: proto.String("/history?fixture=1"), MediaKey: key,
		FileSHA256: digest[:], FileEncSHA256: digest[:],
	}
	thumbnail := &waE2E.StickerPackMessage{
		ThumbnailDirectPath: proto.String("/thumbnail?fixture=1"), MediaKey: key,
		ThumbnailSHA256: digest[:], ThumbnailEncSHA256: digest[:],
	}
	type download func(*Client, *testing.T) ([]byte, error)
	cases := []struct {
		name, mmsType string
		download      download
	}{
		{"memory", "group-history", func(cli *Client, t *testing.T) ([]byte, error) {
			return cli.Download(t.Context(), bundle)
		}},
		{"file", "group-history", func(cli *Client, t *testing.T) ([]byte, error) {
			return downloadFixtureToFile(t.Context(), cli, t, bundle)
		}},
		{"sticker-thumbnail", "thumbnail-sticker-pack", func(cli *Client, t *testing.T) ([]byte, error) {
			return cli.DownloadThumbnail(t.Context(), thumbnail)
		}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			for _, fixture := range []struct {
				name string
				body []byte
				err  error
			}{
				{"verified", payload, nil},
				{"invalid-digest", []byte("changed media"), ErrInvalidUnencryptedMediaSHA256},
			} {
				t.Run(fixture.name, func(t *testing.T) {
					server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
						query := req.URL.Query()
						if query.Get("mms-type") != tc.mmsType || query.Get("hash") != "" {
							t.Error("download request did not use the expected plaintext media type")
						}
						_, _ = w.Write(fixture.body)
					}))
					t.Cleanup(server.Close)
					cli := &Client{
						mediaHTTP: server.Client(),
						mediaConnCache: &MediaConn{
							TTL: 3600, FetchedAt: time.Now(),
							Hosts: []MediaConnHost{{Hostname: strings.TrimPrefix(server.URL, "https://")}},
						},
					}
					got, err := tc.download(cli, t)
					if !errors.Is(err, fixture.err) {
						t.Fatalf("download returned %v, want %v", err, fixture.err)
					}
					if err == nil && !bytes.Equal(got, payload) {
						t.Fatalf("media = %q, want %q", got, payload)
					}
				})
			}
		})
	}
}

func downloadFixtureToFile(ctx context.Context, cli *Client, t *testing.T, msg DownloadableMessage) ([]byte, error) {
	t.Helper()
	f, err := os.Create(filepath.Join(t.TempDir(), "media"))
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	if err = cli.DownloadToFile(ctx, msg, f); err != nil {
		return nil, err
	}
	return os.ReadFile(f.Name())
}
