package adapters

import (
	"os"

	"ezgrs/quinteto/server/internal/editorial"
)

func LoadCatalog(path string) (*editorial.Catalog, error) {
	file, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer file.Close()
	return editorial.Load(file)
}
