package createnote

import (
	"context"
	"errors"
	"fmt"
	"strings"

	plumprimitive "github.com/cyril-fl/plum/primitive"
	"github.com/cyril-fl/tide/v2/core/domain"
	"github.com/cyril-fl/tide/v2/core/services/activity"
	"github.com/cyril-fl/tide/v2/core/services/hashtag"
	"github.com/cyril-fl/tide/v2/core/services/notetitle"
	"github.com/cyril-fl/tide/v2/core/services/process/createtag"
	"github.com/cyril-fl/tide/v2/core/services/process/linknotes"
	"github.com/cyril-fl/tide/v2/core/services/secret"
	"github.com/uptrace/bun"
	"github.com/uptrace/bun/driver/pgdriver"
)

var (
	ErrNoContent      = errors.New("no note content given")
	ErrParentNotFound = errors.New("parent folder not found")
)

// foreignKeyViolation is the Postgres SQLSTATE raised here by items_parent_user_fkey (a missing parent, or another account's).
const foreignKeyViolation = "23503"

// Input is a note as the user gave it: Tags are written into Content as #tags, the title comes from Content.
type Input struct {
	Content  string   `json:"content"`
	ParentID string   `json:"parent_id" binding:"optional"`
	Tags     []string `json:"tags" binding:"optional"`
}

type run struct {
	plumprimitive.Process
	cache

	ctx   context.Context
	db    bun.IDB // *bun.DB or bun.Tx: tests run inside a rolled-back transaction
	input Input
}

type cache struct {
	input Input
	title string
	item  domain.Item
	tags  []domain.Tag
}

func Process(ctx context.Context, db bun.IDB, input Input) *run {
	return &run{
		ctx:   ctx,
		db:    db,
		input: input,
	}
}

func (p *run) Run() {
	p.makeNote()
	p.saveNote()
}

// Getters & Setters

// GetResult returns the created item, with its generated ID.
func (p *run) GetResult() domain.Item {
	return p.cache.item
}

// Methods

func (p *run) makeNote() {
	p.cache.input = Input{
		Content:  strings.TrimSpace(p.input.Content),
		ParentID: strings.TrimSpace(p.input.ParentID),
	}

	if p.cache.input.Content == "" {
		p.SetErr(ErrNoContent)
		return
	}

	tags := hashtag.Parse(p.cache.input.Content)
	for _, tag := range p.input.Tags {
		if tag = strings.TrimSpace(tag); tag == "" {
			continue
		}
		if !hashtag.Valid(tag) {
			p.SetErr(fmt.Errorf("%w: %q", hashtag.ErrInvalid, tag))
			return
		}
		tags = append(tags, tag)
	}

	p.cache.input.Content = hashtag.Sync(p.cache.input.Content, tags)
	p.cache.input.Tags = hashtag.Parse(p.cache.input.Content)
	p.cache.title = notetitle.From(p.cache.input.Content)
}

// saveNote writes item, metadata, tag and note links in one transaction: a failure leaves no half note.
func (p *run) saveNote() {
	if p.HasErr() {
		return
	}

	p.SetErr(p.db.RunInTx(p.ctx, nil, func(ctx context.Context, tx bun.Tx) error {
		for _, step := range []func(context.Context, bun.Tx) error{p.checkParent, p.insertItem, p.insertMetadata, p.linkTags, p.linkNotes, p.journal} {
			if err := step(ctx, tx); err != nil {
				return err
			}
		}
		return nil
	}))
}

// checkParent wants a folder not in the trash: the FK alone accepts a trashed one.
func (p *run) checkParent(ctx context.Context, tx bun.Tx) error {
	if p.cache.input.ParentID == "" {
		return nil
	}

	exists, err := tx.NewSelect().
		Model((*domain.Item)(nil)).
		Where("id = ? AND kind = ? AND user_id = ?", p.cache.input.ParentID, domain.FOLDER, domain.UserID(p.ctx)).
		Exists(ctx)
	if err == nil && !exists {
		err = fmt.Errorf("%w: %q", ErrParentNotFound, p.cache.input.ParentID)
	}
	return err
}

func (p *run) insertItem(ctx context.Context, tx bun.Tx) error {
	title, hash, err := domain.SealTitle(p.ctx, p.cache.title)
	if err != nil {
		return err
	}
	p.cache.item = domain.Item{UserID: domain.UserID(p.ctx), Kind: domain.NOTE, Title: title, TitleHash: hash}
	if p.cache.input.ParentID != "" {
		p.cache.item.ParentID = &p.cache.input.ParentID
	}

	// Not "*": parent_kind is a DB-only column, Item cannot scan it.
	err = tx.NewInsert().Model(&p.cache.item).Returning("id, created_at").Scan(ctx)
	p.cache.item.Title = secret.Text(p.cache.title)
	return toDomainErr(err, p.cache.input.ParentID)
}

func (p *run) insertMetadata(ctx context.Context, tx bun.Tx) error {
	content, err := secret.Seal(domain.UserID(p.ctx), p.cache.input.Content)
	if err != nil {
		return err
	}
	metadata := domain.MetadataNote{
		Metadata: domain.Metadata{ItemID: p.cache.item.ID},
		Content:  content,
	}

	_, err = tx.NewInsert().Model(&metadata).Exec(ctx)
	return err
}

// linkTags creates the unknown tags, then links every given tag to the note.
func (p *run) linkTags(ctx context.Context, tx bun.Tx) error {
	if len(p.cache.input.Tags) == 0 {
		return nil
	}

	create := createtag.Process(ctx, tx, p.cache.input.Tags)
	create.Run()
	if create.HasErr() {
		return create.GetErr()
	}

	// createtag only returns new tags: select again to get the ids of existing ones too.
	hashes, err := domain.BlindTags(p.ctx, p.cache.input.Tags)
	if err != nil {
		return err
	}
	err = tx.NewSelect().
		Model(&p.cache.tags).
		Where("user_id = ? AND value_hash IN (?)", domain.UserID(p.ctx), bun.In(hashes)).
		Scan(ctx)
	if err != nil {
		return err
	}

	links := make([]domain.NoteTag, len(p.cache.tags))
	for i, tag := range p.cache.tags {
		links[i] = domain.NoteTag{TagID: tag.ID, NoteID: p.cache.item.ID}
	}

	_, err = tx.NewInsert().Model(&links).Exec(ctx)
	return err
}

func (p *run) journal(_ context.Context, tx bun.Tx) error {
	return activity.Write(p.ctx, tx, activity.Entry{Kind: activity.Create, ItemID: p.cache.item.ID, Title: p.cache.title})
}

// linkNotes resolves the [[links]] of the note, links it, and resolves the [[links]] waiting for its title.
func (p *run) linkNotes(ctx context.Context, tx bun.Tx) error {
	link := linknotes.Process(ctx, tx, linknotes.Input{ID: p.cache.item.ID, Content: p.cache.input.Content, Title: p.cache.title})
	link.Run()
	return link.GetErr()
}

// Helpers

// toDomainErr turns the parent FK violation into ErrParentNotFound: a missing id, or one that is not a folder.
func toDomainErr(err error, parentID string) error {
	var pgErr pgdriver.Error

	if errors.As(err, &pgErr) && pgErr.Field('C') == foreignKeyViolation {
		return fmt.Errorf("%w: %q", ErrParentNotFound, parentID)
	}

	return err
}
