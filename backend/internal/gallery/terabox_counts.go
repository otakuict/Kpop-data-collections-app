package gallery

import (
	"context"
	"errors"
	"fmt"
	"path"
	"time"
)

func (t *teraService) folderFileCount(ctx context.Context, accountID int, folderPath string) (int, error) {
	if accountID < 1 || folderPath == "" || path.Clean(folderPath) != folderPath {
		return 0, errors.New("Choose a valid account and folder")
	}
	var root string
	if err := t.store.db.QueryRowContext(ctx, `SELECT root FROM terabox_accounts WHERE id=?`, accountID).Scan(&root); err != nil {
		return 0, errors.New("Connect the selected TeraBox account first")
	}
	if path.Dir(folderPath) != path.Clean(root) {
		return 0, errors.New("Choose a folder directly inside the configured root")
	}
	session, err := t.store.teraSession(ctx, t.key, accountID)
	if err != nil {
		return 0, err
	}
	ctx, cancel := context.WithTimeout(ctx, 2*time.Minute)
	defer cancel()
	return t.provider.countFiles(ctx, session, folderPath)
}

func (t teraClient) countFiles(ctx context.Context, session teraSession, folderPath string) (int, error) {
	queue := []string{folderPath}
	count, scanned := 0, 0
	for len(queue) > 0 {
		if err := ctx.Err(); err != nil {
			return 0, err
		}
		dir := queue[0]
		queue = queue[1:]
		files, complete, err := t.listRoot(ctx, session, dir, 100)
		if err != nil {
			return 0, fmt.Errorf("Count files in %q: %w", dir, err)
		}
		if !complete {
			return 0, fmt.Errorf("Folder listing is incomplete: %s", dir)
		}
		for _, file := range files {
			scanned++
			if scanned > 50000 {
				return 0, errors.New("Folder exceeds the 50,000-item count limit")
			}
			if file.IsDir == 1 {
				queue = append(queue, file.Path)
			} else {
				count++
			}
		}
	}
	return count, nil
}
