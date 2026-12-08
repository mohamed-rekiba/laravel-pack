package targets

import (
	"archive/tar"
	"archive/zip"
	"bytes"
	"compress/gzip"
	"io"
	"testing"
	"time"
)

var mtime = time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)

var archiveFiles = []File{
	{Name: "notes/notes", Mode: 0o755, Data: []byte("binary")},
	{Name: "notes/a.txt", Mode: 0o644, Data: []byte("text")},
}

func TestTarGzIsTheSameForTheSameFiles(t *testing.T) {
	first, err := TarGz(archiveFiles, mtime)
	if err != nil {
		t.Fatal(err)
	}
	reversed := []File{archiveFiles[1], archiveFiles[0]}
	second, err := TarGz(reversed, mtime)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(first, second) {
		t.Error("two archives of the same files differ")
	}

	gz, err := gzip.NewReader(bytes.NewReader(first))
	if err != nil {
		t.Fatal(err)
	}
	tr := tar.NewReader(gz)
	var got []string
	for {
		h, err := tr.Next()
		if err == io.EOF {
			break
		}
		if err != nil {
			t.Fatal(err)
		}
		if !h.ModTime.Equal(mtime) {
			t.Errorf("%s time = %v, want %v", h.Name, h.ModTime, mtime)
		}
		got = append(got, h.Name+" "+h.FileInfo().Mode().String())
	}
	want := []string{"notes/ drwxr-xr-x", "notes/a.txt -rw-r--r--", "notes/notes -rwxr-xr-x"}
	if len(got) != len(want) {
		t.Fatalf("entries = %q, want %q", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("entry %d = %q, want %q", i, got[i], want[i])
		}
	}
}

func TestZipKeepsTheModeOfEachFile(t *testing.T) {
	data, err := Zip(archiveFiles, mtime)
	if err != nil {
		t.Fatal(err)
	}
	again, err := Zip(archiveFiles, mtime)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(data, again) {
		t.Error("two zips of the same files differ")
	}
	zr, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		t.Fatal(err)
	}
	modes := map[string]string{}
	for _, f := range zr.File {
		modes[f.Name] = f.Mode().String()
	}
	if modes["notes/notes"] != "-rwxr-xr-x" {
		t.Errorf("notes/notes mode = %q, want -rwxr-xr-x", modes["notes/notes"])
	}
}

func TestWriteTreeThenReadTree(t *testing.T) {
	root := t.TempDir()
	if err := WriteTree(root, archiveFiles); err != nil {
		t.Fatal(err)
	}
	files, err := ReadTree(root, "x")
	if err != nil {
		t.Fatal(err)
	}
	if len(files) != 2 || files[0].Name != "x/notes/a.txt" || string(files[1].Data) != "binary" {
		t.Errorf("ReadTree = %+v", files)
	}
}
