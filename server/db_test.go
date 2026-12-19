package main

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/spf13/viper"
	"github.com/stretchr/testify/assert"
)

func TestCreateDB(t *testing.T) {
	dataDir := viper.GetString("data.dir")
	dataSrc := filepath.Join(dataDir, DB_SOURCE)
	exists, err := fileExists(dataSrc)
	assert.NoError(t, err)
	assert.True(t, exists)
}

func TestFileExists(t *testing.T) {
	dir := t.TempDir()
	exists, err := fileExists(filepath.Join(dir, DB_SOURCE))
	assert.NoError(t, err)
	assert.False(t, exists)

	_, err = fileExists(dir)
	assert.ErrorContains(t, err, "not a regular file")

	// A NUL byte reliably makes Stat fail even when the tests run as root.
	_, err = fileExists("invalid\x00path")
	var pathErr *os.PathError
	assert.ErrorAs(t, err, &pathErr)
}
