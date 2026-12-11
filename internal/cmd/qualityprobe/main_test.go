package main

import (
	"bytes"
	"compress/gzip"
	"io"
	"os"
	"path/filepath"
	"testing"

	"github.com/retroenv/retrodisasm/internal/quality"
	"github.com/retroenv/retrogolib/assert"
)

func TestReadJSONChecksTrailer(t *testing.T) {
	path := filepath.Join(t.TempDir(), "sample.gz")
	sample := quality.Sample{
		Frames: 600,
	}
	assert.NoError(t, writeJSON(path, sample))
	got, err := readJSON[quality.Sample](path)
	assert.NoError(t, err)
	assert.Equal(t, sample, got)

	data, err := os.ReadFile(path)
	assert.NoError(t, err)
	data[len(data)-8] ^= 1
	for _, damaged := range [][]byte{data, data[:len(data)-8]} {
		assert.NoError(t, os.WriteFile(path, damaged, 0600))
		_, err := readJSON[quality.Sample](path)
		assert.Error(t, err)
	}
}

// A valid first value used to hide a second value or damage at the end.
func TestCompareRejectsInvalidReports(t *testing.T) {
	path := filepath.Join(t.TempDir(), "report.gz")
	for _, payload := range []string{`{"Version":4}{}`, `{"Version":`, `{"Version":4}!`} {
		var data bytes.Buffer
		compressed := gzip.NewWriter(&data)
		_, err := compressed.Write([]byte(payload))
		assert.NoError(t, err)
		assert.NoError(t, compressed.Close())
		assert.NoError(t, os.WriteFile(path, data.Bytes(), 0600))
		var output bytes.Buffer
		err = runCompare([]string{path, path}, &output)
		assert.ErrorContains(t, err, path)
		assert.Equal(t, "", output.String())
	}
}

// A partial or unrelated sample must not supply evidence for a corpus case.
func TestCorpusSample(t *testing.T) {
	dir := t.TempDir()
	rom := filepath.Join(dir, "test.nes")
	path := filepath.Join(dir, "sample.gz")
	data := make([]byte, 16+0x8000)
	copy(data, "NES\x1a\x02")
	copy(data[16:], []byte{0x4c, 0, 0x80})
	copy(data[16+0x7ffc:], []byte{0, 0x80})
	assert.NoError(t, os.WriteFile(rom, data, 0600))

	err := runSample(t.Context(), []string{"-timeout", "1ns", rom, path}, io.Discard)
	assert.ErrorContains(t, err, "timeout")
	_, err = os.Stat(path)
	assert.ErrorIs(t, err, os.ErrNotExist)

	assert.NoError(t, runSample(t.Context(), []string{"-frames", "2", rom, path}, io.Discard))
	sample, err := readJSON[savedSample](path)
	assert.NoError(t, err)
	assert.NoError(t, sample.validate(rom, 2))
	assert.ErrorContains(t, sample.validate(rom, 3), "frames")
	oldArgs := os.Args
	t.Cleanup(func() { os.Args = oldArgs })
	report := filepath.Join(dir, "report.gz")
	output := filepath.Join(dir, "test.asm")
	args := []string{"-frames", "2", path, report, "--", "-q", "-a", "ca65", "-o", output, rom}
	assert.NoError(t, runMeasure(t.Context(), args, io.Discard))
	assert.NoError(t, runShow([]string{report}, io.Discard))
	assert.NoError(t, runCompare([]string{"-frames", "2", report, report}, io.Discard))
	assert.ErrorContains(t, runCompare([]string{"-frames", "3", report, report}, io.Discard), "frames")

	assert.NoError(t, os.WriteFile(rom, data[:16], 0600))
	assert.ErrorContains(t, sample.validate(rom, 2), "checksum")
}
