package gallery

import (
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/hex"
	"errors"
	"fmt"
	"time"
)

type teraFolderScan struct {
	AccountID int    `json:"accountId"`
	Status    string `json:"status"`
	Total     int    `json:"total"`
	Completed int    `json:"completed"`
	Error     string `json:"error"`
	UpdatedAt string `json:"updatedAt"`
}

func (t *teraService) folderScanStatus(ctx context.Context, accountID int) (teraFolderScan, error) {
	result := teraFolderScan{AccountID: accountID, Status: "idle"}
	err := t.store.db.QueryRowContext(ctx, `SELECT status,total,completed,error,updated_at FROM terabox_folder_scans WHERE account_id=?`, accountID).Scan(&result.Status, &result.Total, &result.Completed, &result.Error, &result.UpdatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return result, nil
	}
	return result, err
}

func (t *teraService) startFolderRecount(ctx context.Context, accountID int) (teraFolderScan, error) {
	var result teraFolderScan
	if accountID < 1 {
		return result, errors.New("Choose a valid account")
	}
	var exists int
	if err := t.store.db.QueryRowContext(ctx, `SELECT 1 FROM terabox_accounts WHERE id=?`, accountID).Scan(&exists); err != nil {
		return result, errors.New("Connect the selected TeraBox account first")
	}
	bytes := make([]byte, 12)
	if _, err := rand.Read(bytes); err != nil {
		return result, err
	}
	id := hex.EncodeToString(bytes)
	stamp := time.Now().UTC().Format(time.RFC3339Nano)
	res, err := t.store.db.ExecContext(ctx, `INSERT INTO terabox_folder_scans(account_id,active_id,status,total,completed,error,updated_at) VALUES(?,?,'running',0,0,'',?) ON CONFLICT(account_id) DO UPDATE SET active_id=excluded.active_id,status='running',total=0,completed=0,error='',updated_at=excluded.updated_at WHERE terabox_folder_scans.status!='running'`, accountID, id, stamp)
	if err != nil {
		return result, err
	}
	changed, _ := res.RowsAffected()
	if changed != 1 {
		return result, errors.New("Re-count is already running for this account")
	}
	if _, err = t.store.db.ExecContext(ctx, `DELETE FROM terabox_folder_snapshots WHERE account_id=? AND scan_id<>(SELECT published_id FROM terabox_folder_scans WHERE account_id=?)`, accountID, accountID); err != nil {
		_, _ = t.store.db.ExecContext(ctx, `UPDATE terabox_folder_scans SET status='failed',error=? WHERE account_id=? AND active_id=?`, err.Error(), accountID, id)
		return result, err
	}
	go t.runFolderRecount(accountID, id)
	return t.folderScanStatus(ctx, accountID)
}

func (t *teraService) runFolderRecount(accountID int, scanID string) {
	ctx := context.Background()
	fail := func(err error) {
		_, _ = t.store.db.ExecContext(ctx, `UPDATE terabox_folder_scans SET status='failed',error=?,updated_at=? WHERE account_id=? AND active_id=?`, err.Error(), time.Now().UTC().Format(time.RFC3339Nano), accountID, scanID)
	}
	listing, err := t.rootNames(ctx, accountID, 0)
	if err != nil {
		fail(err)
		return
	}
	if !listing.complete {
		fail(errors.New("Account root listing is incomplete"))
		return
	}
	session, err := t.store.teraSession(ctx, t.key, accountID)
	if err != nil {
		fail(err)
		return
	}
	folders := []teraFile{}
	for _, f := range listing.files {
		if f.IsDir == 1 {
			folders = append(folders, f)
		}
	}
	_, err = t.store.db.ExecContext(ctx, `UPDATE terabox_folder_scans SET total=?,updated_at=? WHERE account_id=? AND active_id=?`, len(folders), time.Now().UTC().Format(time.RFC3339Nano), accountID, scanID)
	if err != nil {
		fail(err)
		return
	}
	failedCount := 0
	failures := []string{}
	for i, folder := range folders {
		folderCtx, cancel := context.WithTimeout(ctx, 10*time.Minute)
		count, countErr := t.provider.countFiles(folderCtx, session, folder.Path)
		cancel()
		if countErr != nil {
			var sessionErr *teraSessionError
			if errors.As(countErr, &sessionErr) {
				fail(countErr)
				return
			}
			failedCount++
			if len(failures) < 3 {
				failures = append(failures, fmt.Sprintf("%s: %v", folder.Name, countErr))
			}
		} else {
			_, err = t.store.db.ExecContext(ctx, `INSERT INTO terabox_folder_snapshots(account_id,scan_id,file_id,name,path,modified_at,file_count) VALUES(?,?,?,?,?,?,?)`, accountID, scanID, folder.ID, folder.Name, folder.Path, folder.Modified, count)
			if err != nil {
				fail(err)
				return
			}
		}
		_, err = t.store.db.ExecContext(ctx, `UPDATE terabox_folder_scans SET completed=?,updated_at=? WHERE account_id=? AND active_id=?`, i+1, time.Now().UTC().Format(time.RFC3339Nano), accountID, scanID)
		if err != nil {
			fail(err)
			return
		}
	}
	status := "completed"
	message := ""
	if failedCount > 0 {
		message = fmt.Sprintf("%d of %d folders could not be counted: %s", failedCount, len(folders), failures[0])
		for _, detail := range failures[1:] {
			message += "; " + detail
		}
		if failedCount == len(folders) {
			fail(errors.New(message))
			return
		}
		status = "partial"
	}
	tx, err := t.store.db.BeginTx(ctx, nil)
	if err != nil {
		fail(err)
		return
	}
	res, err := tx.ExecContext(ctx, `UPDATE terabox_folder_scans SET status=?,published_id=active_id,error=?,updated_at=? WHERE account_id=? AND active_id=? AND status='running'`, status, message, time.Now().UTC().Format(time.RFC3339Nano), accountID, scanID)
	if err != nil {
		_ = tx.Rollback()
		fail(err)
		return
	}
	changed, _ := res.RowsAffected()
	if changed != 1 {
		_ = tx.Rollback()
		return
	}
	if _, err = tx.ExecContext(ctx, `DELETE FROM terabox_folder_snapshots WHERE account_id=? AND scan_id<>?`, accountID, scanID); err != nil {
		_ = tx.Rollback()
		fail(err)
		return
	}
	if err = tx.Commit(); err != nil {
		fail(err)
	}
}

func (s *Store) failInterruptedRecounts(ctx context.Context) error {
	_, err := s.db.ExecContext(ctx, `UPDATE terabox_folder_scans SET status='failed',error='Backend restarted; start Re-count again' WHERE status='running'`)
	return err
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
		files, complete, err := t.listRoot(ctx, session, dir, 501)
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
