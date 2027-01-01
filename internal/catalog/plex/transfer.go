package plex

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/rdborg/mediarium/internal/catalog"
)

var ErrPermission = errors.New("Plex did not authorize this download")
var ErrMismatch = errors.New("Plex item, library or file changed, or a single eligible video could not be identified")
var ErrTransfer = errors.New("Plex transfer interrupted or incomplete")
var numeric = regexp.MustCompile("^[0-9]{1,20}$")
var partPath = regexp.MustCompile("^/library/parts/[0-9]+/[0-9]+/file[.](mkv|mp4|m4v|avi|webm|mov)$")

type Target struct {
	Kind, Title, Item, Section  string
	TMDB, Year, Season, Episode int
}
type File struct {
	Key, Resolution string
	Size            int64
}

func (p *provider) metadata(ctx context.Context, id string) (container, error) {
	if !numeric.MatchString(id) {
		return container{}, ErrMismatch
	}
	c, err := p.get(ctx, "/library/metadata/"+id+"?includeGuids=1")
	if err != nil || len(c.Metadata) != 1 || c.Metadata[0].RatingKey != id {
		return container{}, ErrMismatch
	}
	return c, nil
}

// Resolve checks the current grant and exact media identity. Never use the
// filesystem path exposed by Plex. Only a server-generated part route is valid.
func Resolve(ctx context.Context, source catalog.Provider, t Target) (File, error) {
	p, ok := source.(*provider)
	if !ok {
		return File{}, ErrMismatch
	}
	if allow := DownloadPermission(ctx, p); allow == nil || !*allow {
		return File{}, ErrPermission
	}
	c, err := p.metadata(ctx, t.Item)
	if err != nil {
		return File{}, err
	}
	m := c.Metadata[0]
	if m.Type != t.Kind || !numeric.MatchString(t.Section) || m.LibrarySectionID.String() != t.Section || t.TMDB <= 0 {
		return File{}, ErrMismatch
	}
	identity := m
	switch t.Kind {
	case "movie":
	case "episode":
		if m.ParentIndex == nil || m.Index == nil || *m.ParentIndex != t.Season || *m.Index != t.Episode {
			return File{}, ErrMismatch
		}
		series, e := p.metadata(ctx, m.GrandparentRatingKey)
		if e != nil || series.Metadata[0].Type != "show" || series.Metadata[0].LibrarySectionID.String() != t.Section {
			return File{}, ErrMismatch
		}
		identity = series.Metadata[0]
	default:
		return File{}, ErrMismatch
	}
	matched := false
	for _, g := range identity.Guid {
		if strings.HasPrefix(g.ID, "tmdb://") {
			if g.ID != "tmdb://"+strconv.Itoa(t.TMDB) {
				return File{}, ErrMismatch
			}
			matched = true
		}
	}
	if !matched {
		return File{}, ErrMismatch
	}
	if len(m.Media) != 1 || len(m.Media[0].Part) != 1 {
		return File{}, ErrMismatch
	}
	v := m.Media[0]
	part := v.Part[0]
	if !partPath.MatchString(part.Key) || part.Size < 16 || part.Size > 1<<40 {
		return File{}, ErrMismatch
	}
	res := map[string]string{"4k": "2160p", "2160": "2160p", "1080": "1080p", "720": "720p", "576": "576p", "480": "480p"}[strings.ToLower(v.VideoResolution)]
	return File{part.Key, res, part.Size}, nil
}

// Transfer only writes into a private job directory. A partial response is
// never visible to the organizer. Cancellation or failure removes the temp file.
func Transfer(ctx context.Context, source catalog.Provider, f File, dir string, report func(int64, int64)) error {
	p, ok := source.(*provider)
	if !ok || !partPath.MatchString(f.Key) || f.Size < 16 || f.Size > 1<<40 {
		return ErrMismatch
	}
	client := *p.client
	client.Timeout = 0
	ctx, cancel := context.WithTimeout(ctx, 24*time.Hour)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, "GET", p.base+f.Key+"?download=1", nil)
	if err != nil {
		return ErrTransfer
	}
	req.Header.Set("X-Plex-Token", p.token)
	req.Header.Set("Accept-Encoding", "identity")
	idle := time.AfterFunc(90*time.Second, cancel)
	defer idle.Stop()
	resp, err := client.Do(req)
	if err != nil {
		return ErrTransfer
	}
	defer resp.Body.Close()
	if resp.StatusCode == 401 || resp.StatusCode == 403 {
		return ErrPermission
	}
	if resp.StatusCode != 200 || resp.ContentLength >= 0 && resp.ContentLength != f.Size {
		return ErrTransfer
	}
	tmp, err := os.CreateTemp(dir, ".incoming-*")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())
	defer tmp.Close()
	buf := make([]byte, 256*1024)
	reader := io.LimitReader(resp.Body, f.Size+1)
	var done int64
	for {
		n, e := reader.Read(buf)
		if n > 0 {
			idle.Reset(90 * time.Second)
			done += int64(n)
			if done > f.Size {
				return ErrTransfer
			}
			if _, err = tmp.Write(buf[:n]); err != nil {
				return err
			}
			if report != nil {
				report(done, f.Size)
			}
		}
		if e == io.EOF {
			break
		}
		if e != nil {
			return ErrTransfer
		}
	}
	if done != f.Size || ctx.Err() != nil {
		return ErrTransfer
	}
	var head [12]byte
	if _, err = tmp.ReadAt(head[:], 0); err != nil {
		return ErrTransfer
	}
	if string(head[:4]) != "\x1a\x45\xdf\xa3" && string(head[4:8]) != "ftyp" && string(head[8:12]) != "AVI " {
		return fmt.Errorf("%w: unexpected video header", ErrTransfer)
	}
	if err = tmp.Sync(); err != nil {
		return err
	}
	if err = tmp.Close(); err != nil {
		return err
	}
	return os.Rename(tmp.Name(), filepath.Join(dir, "video"+filepath.Ext(f.Key)))
}
