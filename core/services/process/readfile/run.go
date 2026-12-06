package readfile

import (
	"bytes"
	"context"
	"database/sql"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"

	plumprimitive "github.com/cyril-fl/plum/primitive"
	"github.com/cyril-fl/tide/v2/core/domain"
	"github.com/cyril-fl/tide/v2/core/services/silo"
	"github.com/cyril-fl/tide/v2/core/services/thumbnail"
	"github.com/uptrace/bun"
)

var (
	ErrNotFound     = errors.New("file not found")
	ErrInvalidWidth = fmt.Errorf("w must be %d", domain.ThumbnailWidth)
)

type run struct {
	plumprimitive.Process
	cache

	ctx   context.Context
	db    bun.IDB // *bun.DB or bun.Tx: tests run inside a rolled-back transaction
	store silo.Store
	id    string
	width string
}

type cache struct {
	file domain.File
	body io.ReadCloser
}

// Process opens a file of the account: the caller closes GetBody. width "256" asks an image shrunk to
// domain.ThumbnailWidth, made at the first ask and kept in Silo; "" the original, as for an image no wider.
func Process(ctx context.Context, db bun.IDB, store silo.Store, id, width string) *run {
	return &run{
		ctx:   ctx,
		db:    db,
		store: store,
		id:    id,
		width: width,
	}
}

func (p *run) Run() {
	p.checkWidth()
	p.loadFile()
	p.openThumbnail()
	p.makeThumbnail()
	p.openBody()
}

// Getters & Setters

func (p *run) GetResult() domain.File {
	return p.cache.file
}

func (p *run) GetBody() io.ReadCloser {
	return p.cache.body
}

// Methods

func (p *run) checkWidth() {
	if p.width != "" && p.width != strconv.Itoa(domain.ThumbnailWidth) {
		p.SetErr(fmt.Errorf("%w: %q", ErrInvalidWidth, p.width))
	}
}

// loadFile compares id::text: an id that is not a uuid is not found rather than a SQL error.
func (p *run) loadFile() {
	err := p.db.NewSelect().Model(&p.cache.file).Where("id::text = ? AND user_id = ?", p.id, domain.UserID(p.ctx)).Scan(p.ctx)
	if errors.Is(err, sql.ErrNoRows) {
		err = fmt.Errorf("%w: %q", ErrNotFound, p.id)
	}
	p.SetErr(err)
}

func (p *run) shrunk() bool {
	return p.width != "" && strings.HasPrefix(p.cache.file.ContentType, "image/")
}

// openThumbnail reads the thumbnail made by an earlier ask; none yet is no error.
func (p *run) openThumbnail() {
	if p.HasErr() || !p.shrunk() {
		return
	}

	body, err := p.store.Get(p.ctx, p.cache.file.ThumbnailKey())
	if err != nil {
		return
	}
	defer body.Close()
	if data, err := io.ReadAll(body); err == nil {
		p.serve(data)
	}
}

// makeThumbnail shrinks the original and keeps it, or serves the original as it is when it is no wider.
func (p *run) makeThumbnail() {
	if p.HasErr() || p.cache.body != nil || !p.shrunk() {
		return
	}

	body, err := p.store.Get(p.ctx, p.cache.file.Key())
	if err != nil {
		p.SetErr(err)
		return
	}
	defer body.Close()
	original, err := io.ReadAll(body)
	if err != nil {
		p.SetErr(err)
		return
	}
	// A thumbnail that fails to encode leaves the original: the tile still shows the image.
	data, ok, _ := thumbnail.Make(p.ctx, original, domain.ThumbnailWidth)
	if !ok {
		p.cache.body = io.NopCloser(bytes.NewReader(original))
		return
	}
	// Not kept when Silo fails: the next ask makes it again.
	_ = p.store.Put(p.ctx, p.cache.file.ThumbnailKey(), data, http.DetectContentType(data))
	p.serve(data)
}

// serve sends a thumbnail in place of the original.
func (p *run) serve(data []byte) {
	p.cache.file.ContentType = http.DetectContentType(data)
	p.cache.file.Size = int64(len(data))
	p.cache.body = io.NopCloser(bytes.NewReader(data))
}

func (p *run) openBody() {
	if p.HasErr() || p.cache.body != nil {
		return
	}

	var err error
	p.cache.body, err = p.store.Get(p.ctx, p.cache.file.Key())
	p.SetErr(err)
}
