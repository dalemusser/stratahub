package mhsbuilds

import (
	"archive/zip"
	"bytes"
	"context"
	"strings"
	"testing"

	"github.com/dalemusser/stratahub/internal/domain/models"
	"github.com/dalemusser/waffle/pantry/storage"
)

// An uploaded zip's large file is stored whole and as pieces of
// MHSPieceBytes (the last shorter) that join to the original bytes; small
// files get no pieces; piecesPresent sees them.
func TestStoreZipFile(t *testing.T) {
	ctx := context.Background()
	st := storage.NewMemory(storage.MemoryConfig{})
	size := 2*models.MHSPieceBytes + 12345 + models.MHSPieceMinFileBytes
	big := make([]byte, size)
	for i := range big {
		big[i] = byte(i * 7)
	}
	var zb bytes.Buffer
	zw := zip.NewWriter(&zb)
	for name, data := range map[string][]byte{"unit4/Build/unit4.data.unityweb": big, "unit4/Build/unit4.loader.js": []byte("abc")} {
		w, err := zw.CreateHeader(&zip.FileHeader{Name: name, Method: zip.Store})
		if err != nil {
			t.Fatal(err)
		}
		if _, err := w.Write(data); err != nil {
			t.Fatal(err)
		}
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	zr, err := zip.NewReader(bytes.NewReader(zb.Bytes()), int64(zb.Len()))
	if err != nil {
		t.Fatal(err)
	}
	files := make([]models.MHSBuildFile, 2)
	for _, f := range zr.File {
		i, key := 0, "unit4/v1/Build/unit4.data.unityweb"
		if strings.HasSuffix(f.Name, ".js") {
			i, key = 1, "unit4/v1/Build/unit4.loader.js"
		}
		if i == 0 && piecesPresent(ctx, st, models.MHSBuildFile{Path: key, Size: int64(size)}) {
			t.Fatal("pieces present before the upload")
		}
		if files[i], err = storeZipFile(ctx, st, f, key); err != nil {
			t.Fatal(err)
		}
	}
	if files[0].Size != int64(size) || files[1].Size != 3 {
		t.Fatalf("sizes %d/%d", files[0].Size, files[1].Size)
	}
	for i, want := range [][]byte{big, []byte("abc")} {
		got, err := st.GetBytes(ctx, files[i].Path)
		if err != nil || !bytes.Equal(got, want) {
			t.Fatalf("whole file %s not stored as uploaded (%v)", files[i].Path, err)
		}
	}
	want := models.MHSPieceCount(int64(size))
	if files[0].Pieces != want || files[1].Pieces != 0 {
		t.Fatalf("pieces %d/%d, want %d/0", files[0].Pieces, files[1].Pieces, want)
	}
	var joined []byte
	for i := 0; i < want; i++ {
		b, err := st.GetBytes(ctx, models.MHSPiecePath(files[0].Path, i))
		if err != nil {
			t.Fatal(err)
		}
		if i < want-1 && len(b) != models.MHSPieceBytes {
			t.Fatalf("piece %d is %d bytes", i, len(b))
		}
		joined = append(joined, b...)
	}
	if !bytes.Equal(joined, big) {
		t.Fatal("the pieces do not join to the file")
	}
	if !piecesPresent(ctx, st, files[0]) {
		t.Fatal("pieces not seen after the split")
	}
	if got := models.MHSPiecePath("a/b.data", 7); got != "a/b.data.pieces/007" {
		t.Errorf("piece path %q", got)
	}
}
