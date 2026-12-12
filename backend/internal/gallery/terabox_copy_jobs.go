package gallery

import (
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"path"
	"sort"
	"strings"
	"sync"
	"time"
)

type teraCopyItem struct {
	Path      string `json:"path"`
	ID        int64  `json:"id"`
	Dir       bool   `json:"dir"`
	Done      bool   `json:"done"`
	Submitted bool   `json:"submitted,omitempty"`
	Size      *int64 `json:"size,omitempty"`
	MD5       string `json:"md5,omitempty"`
}

type teraCopyJob struct {
	ID            string         `json:"id"`
	SourceAccount int            `json:"sourceAccount"`
	TargetAccount int            `json:"targetAccount"`
	SourceFileID  int64          `json:"sourceFileId"`
	SourcePath    string         `json:"sourcePath"`
	SourceName    string         `json:"sourceName"`
	TargetRoot    string         `json:"targetRoot"`
	TempName      string         `json:"tempName"`
	Status        string         `json:"status"`
	Phase         string         `json:"phase"`
	Items         []teraCopyItem `json:"-"`
	Total         int            `json:"total"`
	Completed     int            `json:"completed"`
	Error         string         `json:"error"`
	UpdatedAt     string         `json:"updatedAt"`
}

var teraCopyWorkers sync.Map // one worker per Store; jobs survive server restarts
var teraCopyCancels sync.Map // active job ID -> context.CancelFunc

func (t *teraService) newCopyJob(ctx context.Context, sourceID, targetID int, fileID int64) (teraCopyJob, error) {
	var job teraCopyJob
	if sourceID < 1 || targetID < 1 || sourceID == targetID || fileID < 1 {
		return job, errors.New("Choose one folder and two different accounts")
	}
	source, err := t.rootNames(ctx, sourceID, 0)
	if err != nil {
		return job, err
	}
	target, err := t.rootNames(ctx, targetID, 0)
	if err != nil {
		return job, err
	}
	if !source.complete || !target.complete {
		return job, errors.New("Folder listing is incomplete")
	}
	var folder teraFile
	for _, f := range source.files {
		if f.ID == fileID && f.IsDir == 1 {
			folder = f
			break
		}
	}
	if folder.ID == 0 {
		return job, errors.New("Source folder no longer exists in the account root")
	}
	for _, f := range target.files {
		if f.Name == folder.Name {
			return job, fmt.Errorf("Destination already contains %q", folder.Name)
		}
	}
	var active int
	if err = t.store.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM terabox_copy_jobs WHERE target_account=? AND source_name=? AND status IN ('queued','running','paused','failed')`, targetID, folder.Name).Scan(&active); err != nil {
		return job, err
	}
	if active > 0 {
		return job, fmt.Errorf("A copy job for %q already exists; resume or finish it first", folder.Name)
	}
	session, err := t.store.teraSession(ctx, t.key, targetID)
	if err != nil {
		return job, err
	}
	if session.JSToken == "" {
		return job, fmt.Errorf("%w: reconnect the destination account with jsToken", errTeraWriteCredentials)
	}
	random := make([]byte, 12)
	if _, err = rand.Read(random); err != nil {
		return job, err
	}
	job = teraCopyJob{ID: hex.EncodeToString(random), SourceAccount: sourceID, TargetAccount: targetID, SourceFileID: fileID, SourcePath: folder.Path, SourceName: folder.Name, TargetRoot: target.root, TempName: "TeraBox-copy-" + hex.EncodeToString(random), Status: "queued", Phase: "scan", Items: []teraCopyItem{}, UpdatedAt: time.Now().UTC().Format(time.RFC3339Nano)}
	_, err = t.store.db.ExecContext(ctx, `INSERT INTO terabox_copy_jobs(id,source_account,target_account,source_file_id,source_path,source_name,target_root,temp_name,status,updated_at) VALUES(?,?,?,?,?,?,?,?,?,?)`, job.ID, job.SourceAccount, job.TargetAccount, job.SourceFileID, job.SourcePath, job.SourceName, job.TargetRoot, job.TempName, job.Status, job.UpdatedAt)
	if err == nil {
		go t.runCopyJob(job.ID)
	}
	return job, err
}

func (t *teraService) getCopyJob(ctx context.Context, id string) (teraCopyJob, error) {
	var j teraCopyJob
	var raw string
	err := t.store.db.QueryRowContext(ctx, `SELECT id,source_account,target_account,source_file_id,source_path,source_name,target_root,temp_name,status,phase,items,completed,error,updated_at FROM terabox_copy_jobs WHERE id=?`, id).Scan(&j.ID, &j.SourceAccount, &j.TargetAccount, &j.SourceFileID, &j.SourcePath, &j.SourceName, &j.TargetRoot, &j.TempName, &j.Status, &j.Phase, &raw, &j.Completed, &j.Error, &j.UpdatedAt)
	if err != nil {
		return j, err
	}
	if err = json.Unmarshal([]byte(raw), &j.Items); err != nil {
		return j, err
	}
	for _, item := range j.Items {
		if !item.Dir {
			j.Total++
		}
	}
	return j, nil
}

func (t *teraService) saveCopyJob(ctx context.Context, j teraCopyJob) error {
	raw, err := json.Marshal(j.Items)
	if err != nil {
		return err
	}
	tx, err := t.store.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	var current string
	if err = tx.QueryRowContext(ctx, `SELECT status FROM terabox_copy_jobs WHERE id=?`, j.ID).Scan(&current); err != nil {
		return err
	}
	allowed := current == j.Status || current == "queued" && j.Status == "running" || (current == "queued" || current == "running") && j.Status == "paused" || current == "running" && (j.Status == "failed" || j.Status == "completed") || (current == "paused" || current == "failed") && j.Status == "queued"
	if !allowed {
		return fmt.Errorf("Copy job status changed to %s", current)
	}
	_, err = tx.ExecContext(ctx, `UPDATE terabox_copy_jobs SET status=?,phase=?,items=?,completed=?,error=?,updated_at=? WHERE id=?`, j.Status, j.Phase, string(raw), j.Completed, j.Error, time.Now().UTC().Format(time.RFC3339Nano), j.ID)
	if err != nil {
		return err
	}
	return tx.Commit()
}

func (t *teraService) setCopyJobStatus(ctx context.Context, id, action string) (teraCopyJob, error) {
	j, err := t.getCopyJob(ctx, id)
	if err != nil {
		return j, err
	}
	var result sql.Result
	switch action {
	case "pause":
		result, err = t.store.db.ExecContext(ctx, `UPDATE terabox_copy_jobs SET status='paused',updated_at=? WHERE id=? AND status IN ('running','queued')`, time.Now().UTC().Format(time.RFC3339Nano), id)
	case "cancel":
		result, err = t.store.db.ExecContext(ctx, `UPDATE terabox_copy_jobs SET status='cancelled',error='',updated_at=? WHERE id=? AND status IN ('queued','running','paused','failed')`, time.Now().UTC().Format(time.RFC3339Nano), id)
	case "resume":
		result, err = t.store.db.ExecContext(ctx, `UPDATE terabox_copy_jobs SET status='queued',error='',updated_at=? WHERE id=? AND status IN ('paused','failed')`, time.Now().UTC().Format(time.RFC3339Nano), id)
	default:
		return j, errors.New("Invalid job action")
	}
	if err != nil {
		return j, err
	}
	affected, _ := result.RowsAffected()
	if affected != 1 {
		return j, errors.New("Job cannot be changed in its current state")
	}
	if action == "pause" || action == "cancel" {
		if value, ok := teraCopyCancels.Load(id); ok {
			value.(context.CancelFunc)()
		}
	}
	j, err = t.getCopyJob(ctx, id)
	if err == nil && action == "resume" {
		go t.runCopyJob(id)
	}
	return j, err
}

func (t *teraService) runCopyJob(id string) {
	key := fmt.Sprintf("%p", t.store)
	lockAny, _ := teraCopyWorkers.LoadOrStore(key, &sync.Mutex{})
	lock := lockAny.(*sync.Mutex)
	lock.Lock()
	defer lock.Unlock()
	ctx := context.Background()
	j, err := t.getCopyJob(ctx, id)
	if err != nil || j.Status != "queued" {
		return
	}
	claim, err := t.store.db.ExecContext(ctx, `UPDATE terabox_copy_jobs SET status='running',updated_at=? WHERE id=? AND status='queued'`, time.Now().UTC().Format(time.RFC3339Nano), id)
	if err != nil {
		return
	}
	claimed, _ := claim.RowsAffected()
	if claimed != 1 {
		return
	}
	j.Status = "running"
	ctx, cancel := context.WithCancel(ctx)
	teraCopyCancels.Store(id, cancel)
	defer func() { teraCopyCancels.Delete(id); cancel() }()
	if err = t.checkCopyRunning(ctx, id); err != nil {
		return
	}
	if err = t.executeCopyJob(ctx, &j); err != nil {
		latest, readErr := t.getCopyJob(ctx, id)
		if readErr == nil && (latest.Status == "paused" || latest.Status == "cancelled") {
			return
		}
		j.Status = "failed"
		j.Error = err.Error()
		_ = t.saveCopyJob(ctx, j)
	}
}

func (t *teraService) executeCopyJob(ctx context.Context, j *teraCopyJob) error {
	source, err := t.store.teraSession(ctx, t.key, j.SourceAccount)
	if err != nil {
		return err
	}
	target, err := t.store.teraSession(ctx, t.key, j.TargetAccount)
	if err != nil {
		return err
	}
	if target.JSToken == "" {
		return fmt.Errorf("%w: destination jsToken is missing", errTeraWriteCredentials)
	}
	if j.Phase == "scan" {
		items, err := t.scanCopyFolder(ctx, source, j.SourcePath)
		if err != nil {
			return err
		}
		j.Items = items
		j.Total = 0
		for _, item := range items {
			if !item.Dir {
				j.Total++
			}
		}
		j.Phase = "copy"
		if err = t.saveCopyJob(ctx, *j); err != nil {
			return err
		}
	}
	if j.Phase == "copy" {
		needsMetadata := false
		for _, item := range j.Items {
			if !item.Dir && item.Size == nil && item.MD5 == "" {
				needsMetadata = true
				break
			}
		}
		if needsMetadata {
			fresh, scanErr := t.scanCopyFolder(ctx, source, j.SourcePath)
			if scanErr != nil {
				return scanErr
			}
			byPath := make(map[string]teraCopyItem, len(fresh))
			for _, item := range fresh {
				byPath[item.Path] = item
			}
			if len(byPath) != len(j.Items) {
				return errors.New("Source folder changed since this copy job started; inspect it before resuming")
			}
			for i, item := range j.Items {
				current, found := byPath[item.Path]
				if !found || current.ID != item.ID || current.Dir != item.Dir {
					return errors.New("Source folder changed since this copy job started; inspect it before resuming")
				}
				j.Items[i].Size = current.Size
				j.Items[i].MD5 = current.MD5
			}
			if err = t.saveCopyJob(ctx, *j); err != nil {
				return err
			}
		}
	}
	link, err := t.provider.shareFolder(ctx, source, j.SourcePath, 7)
	if err != nil {
		return fmt.Errorf("Create source share: %w", err)
	}
	shareID, owner, _, err := t.provider.sharedFolderWithRefresh(ctx, &target, link, j.SourceName)
	var apiErr *teraAPIError
	if errors.As(err, &apiErr) && apiErr.errno == 4000020 {
		return fmt.Errorf("Account %d could not verify the source share with a refreshed jsToken; reconnect the destination account in TeraBox auth and resume", j.TargetAccount)
	}
	if err != nil {
		return fmt.Errorf("Open source share from destination account: %w", err)
	}
	base := path.Join(j.TargetRoot, j.TempName)
	rootFiles, rootComplete, rootErr := t.provider.listRoot(ctx, target, j.TargetRoot, 100)
	if rootErr != nil {
		return rootErr
	}
	if !rootComplete {
		return errors.New("Destination root listing is incomplete")
	}
	finalExists, tempExists := false, false
	for _, f := range rootFiles {
		if f.Name == j.SourceName && f.IsDir == 1 {
			finalExists = true
		}
		if f.Name == j.TempName && f.IsDir == 1 {
			tempExists = true
		}
	}
	if finalExists && !tempExists {
		allDone := true
		for _, item := range j.Items {
			if !item.Dir && !item.Done {
				allDone = false
				break
			}
		}
		if allDone {
			j.Status = "completed"
			j.Phase = "done"
			j.Error = ""
			return t.saveCopyJob(ctx, *j)
		}
		return errors.New("Final folder exists while copy is incomplete; inspect the destination before resuming")
	}
	if err = t.ensureCopyDir(ctx, target, base); err != nil {
		return err
	}
	// Directories are prepared in depth order so every parent exists.
	for i := range j.Items {
		if !j.Items[i].Dir {
			continue
		}
		if err = t.checkCopyRunning(ctx, j.ID); err != nil {
			return err
		}
		if err = t.ensureCopyDir(ctx, target, path.Join(base, j.Items[i].Path)); err != nil {
			return err
		}
	}
	parents := map[string]bool{}
	for _, item := range j.Items {
		if !item.Dir {
			parents[path.Dir(item.Path)] = true
		}
	}
	parentList := make([]string, 0, len(parents))
	for p := range parents {
		parentList = append(parentList, p)
	}
	sort.Strings(parentList)
	type copyTask struct {
		destination string
		indices     []int
	}
	tasks := []copyTask{}
	for _, parent := range parentList {
		indices := []int{}
		for i, item := range j.Items {
			if !item.Dir && path.Dir(item.Path) == parent {
				indices = append(indices, i)
			}
		}
		for start := 0; start < len(indices); start += 20 {
			end := min(start+20, len(indices))
			destination := base
			if parent != "." {
				destination = path.Join(base, parent)
			}
			tasks = append(tasks, copyTask{destination: destination, indices: indices[start:end]})
		}
	}
	var progressMu sync.Mutex
	runPass := func() error {
		queue := make(chan copyTask, len(tasks))
		for _, task := range tasks {
			queue <- task
		}
		close(queue)
		failures := make(chan error, len(tasks))
		var workers sync.WaitGroup
		for worker := 0; worker < min(5, len(tasks)); worker++ {
			workers.Add(1)
			go func(stagger int) {
				defer workers.Done()
				if stagger > 0 {
					select {
					case <-ctx.Done():
						return
					case <-time.After(time.Duration(stagger) * 100 * time.Millisecond):
					}
				}
				for task := range queue {
					if err := t.checkCopyRunning(ctx, j.ID); err != nil {
						failures <- err
						return
					}
					if err := t.copyBatch(ctx, j, &progressMu, target, shareID, owner, task.destination, task.indices); err != nil {
						failures <- err
					}
				}
			}(worker)
		}
		workers.Wait()
		close(failures)
		if ctx.Err() != nil {
			return ctx.Err()
		}
		var first error
		for failure := range failures {
			if first == nil {
				first = failure
			}
		}
		return first
	}
	// Each batch verifies its files after transfer. Only revisit batches when
	// some files are still missing; a full second pass repeats costly listings.
	firstErr := runPass()
	if err = t.checkCopyRunning(ctx, j.ID); err != nil {
		return err
	}
	if firstErr != nil && j.Completed == j.Total {
		return fmt.Errorf("Copy pass verification failed: %w", firstErr)
	}
	if j.Completed != j.Total {
		if err = runPass(); err != nil {
			return fmt.Errorf("Repair pass failed: %w", err)
		}
	}
	if firstErr != nil && j.Completed < j.Total {
		return fmt.Errorf("Copy pass failed: %w", firstErr)
	}
	if j.Completed != j.Total {
		return fmt.Errorf("Destination has %d of %d verified files", j.Completed, j.Total)
	}
	if err = t.checkCopyRunning(ctx, j.ID); err != nil {
		return err
	}
	rootFiles, complete, err := t.provider.listRoot(ctx, target, j.TargetRoot, 100)
	if err != nil {
		return err
	}
	if !complete {
		return errors.New("Destination root listing is incomplete")
	}
	for _, f := range rootFiles {
		if f.Name == j.SourceName {
			return fmt.Errorf("Destination already contains %q; copied files remain in temporary folder %q", j.SourceName, j.TempName)
		}
	}
	if err = t.provider.renameFolder(ctx, target, base, j.SourceName); err != nil {
		return err
	}
	rootFiles, complete, err = t.provider.listRoot(ctx, target, j.TargetRoot, 100)
	if err != nil {
		return err
	}
	if !complete {
		return errors.New("Destination root listing is incomplete after rename")
	}
	verified := false
	for _, f := range rootFiles {
		if f.Name == j.SourceName && f.IsDir == 1 {
			verified = true
			break
		}
	}
	if !verified {
		return errors.New("Final folder rename was submitted but could not be verified")
	}
	j.Status = "completed"
	j.Phase = "done"
	j.Error = ""
	return t.saveCopyJob(ctx, *j)
}

func (t *teraService) scanCopyFolder(ctx context.Context, session teraSession, root string) ([]teraCopyItem, error) {
	items := []teraCopyItem{}
	var walk func(string) error
	walk = func(dir string) error {
		files, complete, err := t.provider.listRoot(ctx, session, dir, 100)
		if err != nil {
			return err
		}
		if !complete {
			return fmt.Errorf("Folder listing is incomplete: %s", dir)
		}
		sort.Slice(files, func(i, k int) bool { return files[i].Path < files[k].Path })
		for _, f := range files {
			if !validTeraFolderName(f.Name) {
				return fmt.Errorf("Invalid TeraBox file name in %s", dir)
			}
			rel := strings.TrimPrefix(f.Path, root+"/")
			if rel == f.Path || len(rel) > 1800 {
				return errors.New("Invalid source folder path")
			}
			item := teraCopyItem{Path: rel, ID: f.ID, Dir: f.IsDir == 1, MD5: f.MD5}
			if f.Size != nil {
				size := int64(*f.Size)
				item.Size = &size
			}
			items = append(items, item)
			if len(items) > 50000 {
				return errors.New("Folder exceeds the 50,000-item job limit")
			}
			if f.IsDir == 1 {
				if err = walk(f.Path); err != nil {
					return err
				}
			}
		}
		return nil
	}
	if err := walk(root); err != nil {
		return nil, err
	}
	sort.SliceStable(items, func(i, k int) bool { return strings.Count(items[i].Path, "/") < strings.Count(items[k].Path, "/") })
	return items, nil
}

func (t *teraService) ensureCopyDir(ctx context.Context, session teraSession, dir string) error {
	files, complete, err := t.provider.listRoot(ctx, session, path.Dir(dir), 100)
	if err != nil {
		return err
	}
	if !complete {
		return errors.New("Destination folder listing is incomplete")
	}
	for _, f := range files {
		if f.Path == dir {
			if f.IsDir == 1 {
				return nil
			}
			return fmt.Errorf("Destination path is a file: %s", dir)
		}
	}
	if err := t.provider.createDir(ctx, session, dir); err != nil {
		return fmt.Errorf("Create destination folder %q: %w", dir, err)
	}
	return nil
}

func (t *teraService) checkCopyRunning(ctx context.Context, id string) error {
	j, err := t.getCopyJob(ctx, id)
	if err != nil {
		return err
	}
	if j.Status != "running" {
		return errors.New("Copy job paused")
	}
	return nil
}

func (t *teraService) copyBatch(ctx context.Context, j *teraCopyJob, progressMu *sync.Mutex, target teraSession, shareID, owner int64, destination string, indices []int) error {
	verify := func() ([]int, error) {
		files, complete, err := t.provider.listRoot(ctx, target, destination, 100)
		if err != nil {
			return nil, err
		}
		if !complete {
			return nil, errors.New("Destination listing is incomplete")
		}
		existing := map[string]teraFile{}
		for _, f := range files {
			existing[f.Name] = f
		}
		missing := []int{}
		verified := make(map[int]bool, len(indices))
		for _, i := range indices {
			item := j.Items[i]
			file, found := existing[path.Base(item.Path)]
			valid := found && file.IsDir == 0
			if item.Size != nil {
				valid = valid && file.Size != nil && int64(*file.Size) == *item.Size
			}
			if item.MD5 != "" {
				valid = valid && file.MD5 != "" && strings.EqualFold(file.MD5, item.MD5)
			}
			if found && !valid {
				return nil, fmt.Errorf("Destination file %q does not match source metadata; inspect it before retrying", path.Join(destination, path.Base(item.Path)))
			}
			verified[i] = valid
			if !valid {
				missing = append(missing, i)
			}
		}
		progressMu.Lock()
		defer progressMu.Unlock()
		for i, valid := range verified {
			j.Items[i].Done = valid
		}
		j.Completed = 0
		for _, item := range j.Items {
			if !item.Dir && item.Done {
				j.Completed++
			}
		}
		if err = t.saveCopyJob(ctx, *j); err != nil {
			return nil, err
		}
		return missing, nil
	}
	missing, err := verify()
	if err != nil {
		return err
	}
	if len(missing) == 0 {
		return nil
	}
	ids := make([]int64, 0, len(missing))
	toSend := make([]int, 0, len(missing))
	progressMu.Lock()
	for _, i := range missing {
		if !j.Items[i].Submitted {
			ids = append(ids, j.Items[i].ID)
			toSend = append(toSend, i)
			j.Items[i].Submitted = true
		}
	}
	if len(ids) > 0 {
		err = t.saveCopyJob(ctx, *j)
	}
	progressMu.Unlock()
	if err != nil {
		return err
	}
	if len(ids) == 0 {
		return fmt.Errorf("Transfer result is still pending for %d files in %q; no duplicate request was sent", len(missing), destination)
	}
	if err = t.provider.transferFiles(ctx, target, shareID, owner, ids, destination); err != nil {
		var rejected *teraAPIError
		if errors.As(err, &rejected) {
			progressMu.Lock()
			for _, i := range toSend {
				j.Items[i].Submitted = false
			}
			saveErr := t.saveCopyJob(ctx, *j)
			progressMu.Unlock()
			if saveErr != nil {
				return saveErr
			}
		}
		return fmt.Errorf("Transfer %d files into %q: %w", len(ids), destination, err)
	}
	for attempt := 0; attempt < 20; attempt++ {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(2 * time.Second):
		}
		missing, err = verify()
		if err != nil {
			return err
		}
		if len(missing) == 0 {
			return nil
		}
	}
	return fmt.Errorf("TeraBox accepted transfer, but %d files are not visible yet in %s; wait and resume", len(missing), destination)
}

func (s *Store) pauseInterruptedCopyJobs(ctx context.Context) error {
	_, err := s.db.ExecContext(ctx, `UPDATE terabox_copy_jobs SET status='paused',error='Backend restarted; resume to continue' WHERE status IN ('queued','running')`)
	return err
}
