package gallery

import (
	"context"
	"errors"
	"time"
)

type teraNameEntry struct {
	ModifiedAt string `json:"modifiedAt"`
	FileID     int64  `json:"fileId"`
	Name       string `json:"name"`
	Path       string `json:"path"`
	IsDir      bool   `json:"isDir"`
	FileCount  *int   `json:"fileCount,omitempty"`
}

type teraNames struct {
	AccountID int             `json:"accountId"`
	Root      string          `json:"root"`
	Days      int             `json:"days"`
	Entries   []teraNameEntry `json:"entries"`
	Scanned   int             `json:"scanned"`
	Complete  bool            `json:"complete"`
	Warnings  []string        `json:"warnings"`
}

type teraShareResult struct {
	AccountID int    `json:"accountId"`
	Period    int    `json:"period"`
	Name      string `json:"name"`
	Path      string `json:"path"`
	Link      string `json:"link"`
}

type teraRootListing struct {
	root     string
	revision string
	files    []teraFile
	scanned  int
	complete bool
	warnings []string
}

func (t *teraService) rootNames(ctx context.Context, accountID, days int) (teraRootListing, error) {
	result := teraRootListing{files: []teraFile{}, warnings: []string{}}
	if accountID < 1 {
		return result, errors.New("Choose a valid account")
	}
	if days < 0 || days > 10 {
		return result, errors.New("Choose all dates or a lookback period from 1 to 10 days")
	}
	if err := t.store.db.QueryRowContext(ctx, "SELECT root,updated_at FROM terabox_accounts WHERE id=?", accountID).Scan(&result.root, &result.revision); err != nil {
		return result, errors.New("Connect the selected TeraBox account first")
	}
	session, err := t.store.teraSession(ctx, t.key, accountID)
	if err != nil {
		return result, err
	}
	ctx, cancel := context.WithTimeout(ctx, 3*time.Minute)
	defer cancel()
	files, complete, err := t.provider.listRoot(ctx, session, result.root, 100)
	if err != nil {
		return result, err
	}
	result.complete = complete
	result.scanned = len(files)
	if !complete {
		result.warnings = append(result.warnings, "Request limit reached. Results are partial; narrow the account root folder for full coverage.")
	}
	recent, warnings := recentTeraEntries(files, t.now(), days)
	result.files = recent
	result.warnings = append(result.warnings, warnings...)
	return result, nil
}

func (t *teraService) names(ctx context.Context, accountID, days int) (teraNames, error) {
	result := teraNames{AccountID: accountID, Days: days, Entries: []teraNameEntry{}, Warnings: []string{}}
	listing, err := t.rootNames(ctx, accountID, days)
	if err != nil {
		return result, err
	}
	result.Root = listing.root
	result.Scanned = listing.scanned
	result.Complete = listing.complete
	result.Warnings = listing.warnings
	type cachedCount struct {
		path  string
		count int
	}
	counts := map[int64]cachedCount{}
	rows, err := t.store.db.QueryContext(ctx, `SELECT f.file_id,f.path,f.file_count FROM terabox_folder_snapshots f JOIN terabox_folder_scans s ON s.account_id=f.account_id AND s.published_id=f.scan_id WHERE f.account_id=?`, accountID)
	if err != nil {
		return result, err
	}
	for rows.Next() {
		var id int64
		var item cachedCount
		if err = rows.Scan(&id, &item.path, &item.count); err != nil {
			rows.Close()
			return result, err
		}
		counts[id] = item
	}
	err = rows.Err()
	rows.Close()
	if err != nil {
		return result, err
	}
	for _, file := range listing.files {
		entry := teraNameEntry{FileID: file.ID, Name: file.Name, Path: file.Path, IsDir: file.IsDir == 1}
		if cached, ok := counts[file.ID]; ok && cached.path == file.Path {
			value := cached.count
			entry.FileCount = &value
		}
		if file.Modified > 0 {
			entry.ModifiedAt = time.Unix(file.Modified, 0).UTC().Format(time.RFC3339)
		}
		result.Entries = append(result.Entries, entry)
	}
	return result, nil
}

func (t *teraService) shareLatestFolder(ctx context.Context, accountID, period int) (teraShareResult, error) {
	result := teraShareResult{AccountID: accountID, Period: period}
	if period != 0 && period != 1 && period != 7 {
		return result, errors.New("Choose 24 hours, 7 days, or forever for the share duration")
	}
	listing, err := t.rootNames(ctx, accountID, 0)
	if err != nil {
		return result, err
	}
	if !listing.complete {
		return result, errors.New("TeraBox folder listing is incomplete; narrow the account root before sharing")
	}
	var latest *teraFile
	for i := range listing.files {
		file := &listing.files[i]
		if file.IsDir == 1 && file.activityTime() > 0 && (latest == nil || file.activityTime() > latest.activityTime()) {
			latest = file
		}
	}
	if latest == nil {
		return result, errors.New("No dated folder found directly inside this account root")
	}
	session, err := t.store.teraSession(ctx, t.key, accountID)
	if err != nil {
		return result, err
	}
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	link, err := t.provider.shareFolder(ctx, session, latest.Path, period)
	if err != nil {
		return result, err
	}
	result.Name, result.Path, result.Link = latest.Name, latest.Path, link
	return result, nil
}
