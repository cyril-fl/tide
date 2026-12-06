package readfile

import (
	"bytes"
	"context"
	"errors"
	"image"
	"image/png"
	"io"
	"testing"

	"github.com/cyril-fl/tide/v2/core/domain"
	"github.com/cyril-fl/tide/v2/core/services/postgrey"
	"github.com/cyril-fl/tide/v2/core/services/process/createfile"
	"github.com/cyril-fl/tide/v2/core/services/process/createschema"
	"github.com/cyril-fl/tide/v2/core/services/silo"
	"github.com/cyril-fl/tide/v2/core/services/testaccount"
)

func TestReadFile(t *testing.T) {
	ctx := context.Background()
	env := postgrey.NewEnvironment()
	env.ReadEnv()
	db := env.Connect()
	defer db.Close()
	schema := createschema.Process(ctx, db)
	schema.Run()
	if schema.HasErr() {
		t.Fatalf("create schema: %v", schema.GetErr())
	}
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback()
	ctx, tx = testaccount.New(t, ctx, tx)
	store := silo.NewMemory()

	var wide bytes.Buffer
	if err := png.Encode(&wide, image.NewRGBA(image.Rect(0, 0, 600, 300))); err != nil {
		t.Fatal(err)
	}
	files := map[string]domain.File{}
	for name, data := range map[string][]byte{"wide": wide.Bytes(), "pdf": []byte("%PDF-1.7\n")} {
		create := createfile.Process(ctx, tx, store, createfile.Input{Name: name, Data: data})
		create.Run()
		if create.HasErr() {
			t.Fatal(create.GetErr())
		}
		files[name] = create.GetResult()
	}

	read := func(id, width string) (domain.File, []byte, error) {
		process := Process(ctx, tx, store, id, width)
		process.Run()
		if process.HasErr() {
			return domain.File{}, nil, process.GetErr()
		}
		defer process.GetBody().Close()
		data, err := io.ReadAll(process.GetBody())
		return process.GetResult(), data, err
	}

	// The first ask makes the thumbnail and keeps it, the next reads it back.
	for range 2 {
		file, data, err := read(files["wide"].ID, "256")
		config, _, _ := image.DecodeConfig(bytes.NewReader(data))
		if err != nil || config.Width != 256 || file.Size != int64(len(data)) {
			t.Errorf("thumbnail = %d px, size %d of %d, %v, want 256 px", config.Width, file.Size, len(data), err)
		}
		if _, ok := store.Objects[files["wide"].ThumbnailKey()]; !ok {
			t.Error("thumbnail not kept in Silo")
		}
	}
	if _, data, err := read(files["wide"].ID, ""); err != nil || !bytes.Equal(data, wide.Bytes()) {
		t.Errorf("original = %d bytes, %v, want the upload", len(data), err)
	}
	// Not an image: the file as it is.
	if file, data, err := read(files["pdf"].ID, "256"); err != nil || file.ContentType != "application/pdf" || string(data) != "%PDF-1.7\n" {
		t.Errorf("pdf = %s %q, %v, want the file", file.ContentType, data, err)
	}
	if _, _, err := read(files["wide"].ID, "1024"); !errors.Is(err, ErrInvalidWidth) {
		t.Errorf("w=1024: err = %v, want ErrInvalidWidth", err)
	}
}
