package sqlitedb

import (
	"os"
	"path/filepath"
	"strings"

	"github.com/jmoiron/sqlx"
	"github.com/open-cmi/gobase/pkg/eyas"
)

type Config struct {
	File     string
	User     string
	Password string
	Database string
}

// SQLite3Init init
func SQLite3Init(conf *Config) (db *sqlx.DB, err error) {
	dbfile := conf.File
	if !strings.HasPrefix(dbfile, "/") && !strings.HasPrefix(dbfile, ".") {
		dbfile = filepath.Join(eyas.GetWorkingDir(), "data", conf.File)
	}

	if err = os.MkdirAll(filepath.Dir(dbfile), 0755); err != nil {
		return nil, err
	}

	// if filename is absolute path, use file name directly
	_, err = os.Stat(dbfile)
	if err != nil && os.IsNotExist(err) {
		var file *os.File
		// 如果文件不存在，先创建一个
		file, err = os.OpenFile(dbfile, os.O_CREATE|os.O_RDWR, 0640)
		if err != nil {
			return nil, err
		}
		file.Close()
	}

	return openSQLite(dbfile, conf)
}
