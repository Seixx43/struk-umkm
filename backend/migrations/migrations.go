// Package migrations menyematkan berkas SQL berversi ke dalam binary,
// sehingga migrasi berjalan otomatis saat server start tanpa tool eksternal.
package migrations

import "embed"

//go:embed *.sql
var FS embed.FS
