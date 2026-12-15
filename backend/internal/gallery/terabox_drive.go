package gallery

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"path"
	"regexp"
	"strconv"
	"strings"
	"time"
)

type teraDriveResult struct {
	SourceAccount int      `json:"sourceAccount"`
	TargetAccount int      `json:"targetAccount"`
	Copied        []string `json:"copied"`
}

var errTeraWriteCredentials = errors.New("TeraBox write credentials are missing")

type teraAPIError struct {
	errno         int
	detail        int
	quantityLimit int
}

func (e *teraAPIError) Error() string {
	if e.errno == 17 && e.detail == 120 && e.quantityLimit > 0 {
		return fmt.Sprintf("TeraBox limits this destination account to %d files per transfer. This folder exceeds the limit (codes 17/120); use an account with a higher transfer limit", e.quantityLimit)
	}
	return fmt.Sprintf("TeraBox error %d", e.errno)
}

func (t teraClient) requestOrigin(session teraSession) (string, error) {
	if session.Host != "" {
		return teraBrowserOrigin(session.Host)
	}
	if t.baseURL != "" {
		return t.baseURL, nil
	}
	return teraBrowserOrigin("")
}

func (t teraClient) browserJSON(ctx context.Context, session teraSession, method, endpoint string, query url.Values, form url.Values) (map[string]json.RawMessage, error) {
	origin, err := t.requestOrigin(session)
	if err != nil {
		return nil, err
	}
	u := origin + endpoint
	if len(query) > 0 {
		u += "?" + query.Encode()
	}
	var body io.Reader
	if form != nil {
		body = strings.NewReader(form.Encode())
	}
	req, err := http.NewRequestWithContext(ctx, method, u, body)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Cookie", session.Cookie)
	req.Header.Set("Referer", origin+"/main")
	req.Header.Set("User-Agent", "Mozilla/5.0")
	req.Header.Set("Accept", "application/json")
	if form != nil {
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	}
	response, err := loggedDo(t.client, req)
	if err != nil {
		return nil, fmt.Errorf("TeraBox %s connection failed; check network and session", endpoint)
	}
	defer response.Body.Close()
	if response.StatusCode != 200 {
		return nil, fmt.Errorf("TeraBox returned HTTP %d", response.StatusCode)
	}
	raw, err := io.ReadAll(io.LimitReader(response.Body, (4<<20)+1))
	if err != nil {
		return nil, fmt.Errorf("TeraBox %s response read failed", endpoint)
	}
	if len(raw) > 4<<20 {
		return nil, fmt.Errorf("TeraBox %s response exceeded 4 MiB limit", endpoint)
	}
	var result map[string]json.RawMessage
	if json.Unmarshal(raw, &result) != nil {
		return nil, errors.New("TeraBox returned invalid JSON")
	}
	var errno int
	if json.Unmarshal(result["errno"], &errno) != nil {
		return nil, errors.New("TeraBox response has no status")
	}
	if errno == -6 {
		return nil, &teraSessionError{}
	}
	if errno != 0 {
		apiErr := &teraAPIError{errno: errno}
		if endpoint == "/share/transfer" && errno == 17 {
			var info []struct {
				Errno int `json:"errno"`
			}
			_ = json.Unmarshal(result["info"], &info)
			if len(info) > 0 {
				apiErr.detail = info[0].Errno
			}
			_ = json.Unmarshal(result["quantity_limit"], &apiErr.quantityLimit)
		}
		return nil, apiErr
	}
	return result, nil
}

func (t teraClient) renameFolder(ctx context.Context, session teraSession, oldPath, newName string) error {
	if session.JSToken == "" {
		return fmt.Errorf("%w: reconnect this account with jsToken to rename folders", errTeraWriteCredentials)
	}
	fileList, _ := json.Marshal([]map[string]string{{"path": oldPath, "newname": newName}})
	if session.BDSToken == "" {
		_, err := t.browserJSON(ctx, session, http.MethodPost, "/api/filemanager", url.Values{"opera": {"rename"}, "onnest": {"fail"}, "app_id": {"250528"}, "web": {"1"}, "channel": {"dubox"}, "clienttype": {"0"}, "jsToken": {session.JSToken}}, url.Values{"filelist": {string(fileList)}, "async": {"0"}, "ondup": {"newcopy"}})
		return err
	}
	_, err := t.browserJSON(ctx, session, http.MethodPost, "/rest/2.0/xpan/file", url.Values{"method": {"filemanager"}, "opera": {"rename"}, "bdstoken": {session.BDSToken}, "jsToken": {session.JSToken}}, url.Values{"filelist": {string(fileList)}})
	return err
}

func (t teraClient) deleteFolders(ctx context.Context, session teraSession, paths []string) error {
	if session.JSToken == "" {
		return fmt.Errorf("%w: reconnect this account with jsToken to delete folders", errTeraWriteCredentials)
	}
	fileList, _ := json.Marshal(paths)
	if session.BDSToken == "" {
		result, err := t.browserJSON(ctx, session, http.MethodPost, "/api/filemanager", url.Values{"opera": {"delete"}, "app_id": {"250528"}, "web": {"1"}, "channel": {"dubox"}, "clienttype": {"0"}, "jsToken": {session.JSToken}}, url.Values{"filelist": {string(fileList)}, "async": {"0"}})
		return teraDeleteResult(result, err)
	}
	result, err := t.browserJSON(ctx, session, http.MethodPost, "/rest/2.0/xpan/file", url.Values{"method": {"filemanager"}, "opera": {"delete"}, "bdstoken": {session.BDSToken}, "jsToken": {session.JSToken}}, url.Values{"filelist": {string(fileList)}, "async": {"0"}})
	return teraDeleteResult(result, err)
}

func teraDeleteResult(result map[string]json.RawMessage, err error) error {
	if err != nil {
		return err
	}
	var info []struct {
		Errno int `json:"errno"`
	}
	if raw := result["info"]; len(raw) > 0 && json.Unmarshal(raw, &info) != nil {
		return errors.New("TeraBox delete result is invalid; refresh the list")
	}
	for _, item := range info {
		if item.Errno != 0 {
			return fmt.Errorf("TeraBox could not delete every folder (error %d); refresh the list", item.Errno)
		}
	}
	return nil
}

type teraSharedItem struct {
	ID    teraJSONInt64 `json:"fs_id"`
	Name  string        `json:"server_filename"`
	IsDir teraJSONInt64 `json:"isdir"`
}

type teraJSONInt64 int64

func (n *teraJSONInt64) UnmarshalJSON(raw []byte) error {
	value := string(raw)
	if len(value) > 0 && value[0] == '"' {
		if err := json.Unmarshal(raw, &value); err != nil {
			return err
		}
	}
	parsed, err := strconv.ParseInt(value, 10, 64)
	if err != nil {
		return err
	}
	*n = teraJSONInt64(parsed)
	return nil
}

func (t teraClient) sharedFolder(ctx context.Context, session teraSession, link, expectedName string) (int64, int64, int64, error) {
	parsed, err := url.Parse(link)
	if err != nil || !strings.HasPrefix(parsed.Path, "/s/") {
		return 0, 0, 0, errors.New("Invalid TeraBox share link")
	}
	short := strings.TrimPrefix(strings.TrimPrefix(parsed.Path, "/s/"), "1")
	if short == "" {
		return 0, 0, 0, errors.New("Invalid TeraBox share link")
	}
	query := url.Values{"shorturl": {short}, "root": {"1"}, "page": {"1"}, "num": {"20000"}, "dir": {""}, "by": {"name"}, "order": {"asc"}, "app_id": {"250528"}, "web": {"1"}, "channel": {"dubox"}, "clienttype": {"0"}, "jsToken": {session.JSToken}}
	var result map[string]json.RawMessage
	for attempt := 0; attempt < 4; attempt++ {
		if attempt > 0 {
			select {
			case <-ctx.Done():
				return 0, 0, 0, ctx.Err()
			case <-time.After(time.Second):
			}
		}
		result, err = t.browserJSON(ctx, session, http.MethodGet, "/share/list", query, nil)
		var apiErr *teraAPIError
		if !errors.As(err, &apiErr) || apiErr.errno != 105 {
			break
		}
	}
	if err != nil {
		return 0, 0, 0, err
	}
	shareIDRaw := result["share_id"]
	if len(shareIDRaw) == 0 {
		shareIDRaw = result["shareid"]
	}
	var shareID, owner teraJSONInt64
	if json.Unmarshal(shareIDRaw, &shareID) != nil || json.Unmarshal(result["uk"], &owner) != nil || shareID <= 0 || owner <= 0 {
		return 0, 0, 0, errors.New("TeraBox share details are incomplete")
	}
	var items []teraSharedItem
	if json.Unmarshal(result["list"], &items) != nil || len(items) != 1 || items[0].ID <= 0 || items[0].IsDir != 1 || items[0].Name != expectedName {
		return 0, 0, 0, errors.New("TeraBox share does not contain exactly one folder")
	}
	return int64(shareID), int64(owner), int64(items[0].ID), nil
}

func (t teraClient) sharedFolderWithRefresh(ctx context.Context, session *teraSession, link, expectedName string) (int64, int64, int64, error) {
	shareID, owner, folderID, err := t.sharedFolder(ctx, *session, link, expectedName)
	var apiErr *teraAPIError
	if !errors.As(err, &apiErr) || apiErr.errno != 4000020 {
		return shareID, owner, folderID, err
	}
	freshToken, refreshErr := t.renewJSToken(ctx, *session)
	if refreshErr != nil {
		return 0, 0, 0, refreshErr
	}
	session.JSToken = freshToken
	return t.sharedFolder(ctx, *session, link, expectedName)
}

var teraEncodedToken = regexp.MustCompile(`\("([^"]+)"\)`)
var teraScriptToken = regexp.MustCompile(`window\.jsToken%20%3D%20a%7D%3Bfn%28%22([^%]+)%22%29`)

func (t teraClient) renewJSToken(ctx context.Context, session teraSession) (string, error) {
	origin, err := t.requestOrigin(session)
	if err != nil {
		return "", err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, origin+"/main", nil)
	if err != nil {
		return "", err
	}
	req.Header.Set("Cookie", session.Cookie)
	req.Header.Set("User-Agent", "Mozilla/5.0")
	req.Header.Set("Accept", "text/html")
	response, err := t.client.Do(req)
	if err != nil {
		return "", errors.New("Could not refresh TeraBox jsToken; reconnect the destination account")
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		return "", errors.New("TeraBox session cannot refresh jsToken; reconnect the destination account")
	}
	raw, err := io.ReadAll(io.LimitReader(response.Body, (2<<20)+1))
	if err != nil || len(raw) > 2<<20 {
		return "", errors.New("TeraBox token page is invalid; reconnect the destination account")
	}
	page := string(raw)
	var token string
	if start := strings.Index(page, "var templateData = "); start >= 0 {
		var data struct {
			JSToken string `json:"jsToken"`
		}
		if json.NewDecoder(strings.NewReader(page[start+len("var templateData = "):])).Decode(&data) == nil {
			token = data.JSToken
		}
	}
	if token != "" {
		if strings.Contains(token, "%") {
			if decoded, decodeErr := url.QueryUnescape(token); decodeErr == nil {
				if match := teraEncodedToken.FindStringSubmatch(decoded); len(match) == 2 {
					token = match[1]
				}
			}
		}
	} else if match := teraScriptToken.FindStringSubmatch(page); len(match) == 2 {
		token = match[1]
	}
	if token == "" || len(token) > 4000 || strings.ContainsAny(token, "\x00\r\n\"' ") {
		return "", errors.New("TeraBox did not provide a usable jsToken; reconnect the destination account")
	}
	return token, nil
}

func (t teraClient) transferFolder(ctx context.Context, session teraSession, shareID, owner, fileID int64, destination string) error {
	return t.transferFiles(ctx, session, shareID, owner, []int64{fileID}, destination)
}

func (t teraClient) transferFiles(ctx context.Context, session teraSession, shareID, owner int64, fileIDs []int64, destination string) error {
	if session.JSToken == "" {
		return fmt.Errorf("%w: reconnect the destination account with jsToken to copy folders", errTeraWriteCredentials)
	}
	if len(fileIDs) == 0 || len(fileIDs) > 20 {
		return errors.New("Choose 1–20 files for each transfer")
	}
	ids, _ := json.Marshal(fileIDs)
	query := url.Values{"shareid": {strconv.FormatInt(shareID, 10)}, "from": {strconv.FormatInt(owner, 10)}, "ondup": {"newcopy"}, "jsToken": {session.JSToken}}
	if session.BDSToken != "" {
		query.Set("bdstoken", session.BDSToken)
	} else {
		query.Set("app_id", "250528")
		query.Set("web", "1")
		query.Set("channel", "dubox")
		query.Set("clienttype", "0")
		query.Set("async", "1")
	}
	_, err := t.browserJSON(ctx, session, http.MethodPost, "/share/transfer", query, url.Values{"fsidlist": {string(ids)}, "path": {destination}})
	return err
}

func (t teraClient) createDir(ctx context.Context, session teraSession, dir string) error {
	_, err := t.browserJSON(ctx, session, http.MethodPost, "/api/create", url.Values{"a": {"commit"}}, url.Values{"path": {dir}, "isdir": {"1"}, "block_list": {"[]"}})
	return err
}

func validTeraFolderName(name string) bool {
	return name != "" && name != "." && name != ".." && len(name) <= 255 && strings.TrimSpace(name) == name && !strings.ContainsAny(name, "/\\\x00\r\n")
}

func (t *teraService) renameDriveFolder(ctx context.Context, accountID int, fileID int64, name string) error {
	if accountID < 1 || fileID <= 0 || !validTeraFolderName(name) {
		return errors.New("Choose a folder and a valid new name")
	}
	listing, err := t.rootNames(ctx, accountID, 0)
	if err != nil {
		return err
	}
	if !listing.complete {
		return errors.New("Folder listing is incomplete; narrow the account root")
	}
	var folder *teraFile
	for i := range listing.files {
		if listing.files[i].ID == fileID && listing.files[i].IsDir == 1 {
			folder = &listing.files[i]
		}
		if listing.files[i].Name == name && listing.files[i].ID != fileID {
			return errors.New("A folder with that name already exists")
		}
	}
	if folder == nil {
		return errors.New("Folder is no longer in the account root")
	}
	if folder.Name == name {
		return nil
	}
	session, err := t.store.teraSession(ctx, t.key, accountID)
	if err != nil {
		return err
	}
	operation, cancel := context.WithTimeout(ctx, 30*time.Second)
	if err := t.provider.renameFolder(operation, session, folder.Path, name); err != nil {
		cancel()
		return err
	}
	cancel()
	verifyCtx, stop := context.WithTimeout(ctx, 3*time.Minute)
	defer stop()
	files, complete, err := t.provider.listRoot(verifyCtx, session, listing.root, 100)
	if err != nil {
		return err
	}
	if !complete {
		return errors.New("Rename was submitted but the folder listing is incomplete; refresh to verify")
	}
	for _, item := range files {
		if item.ID == fileID && item.Name == name && item.Path == path.Join(listing.root, name) {
			return nil
		}
	}
	return errors.New("TeraBox accepted rename but the new name could not be verified; refresh the folder list")
}

func (t *teraService) deleteDriveFolders(ctx context.Context, accountID int, fileIDs []int64) error {
	if accountID < 1 || len(fileIDs) == 0 || len(fileIDs) > 100 {
		return errors.New("Choose 1–100 folders to delete")
	}
	listing, err := t.rootNames(ctx, accountID, 0)
	if err != nil {
		return err
	}
	if !listing.complete {
		return errors.New("Folder listing is incomplete; narrow the account root")
	}
	byID := make(map[int64]string, len(listing.files))
	for _, file := range listing.files {
		if file.IsDir == 1 {
			byID[file.ID] = file.Path
		}
	}
	paths := make([]string, 0, len(fileIDs))
	seen := make(map[int64]bool, len(fileIDs))
	for _, id := range fileIDs {
		folderPath := byID[id]
		if id <= 0 || seen[id] || folderPath == "" || path.Dir(folderPath) != listing.root {
			return errors.New("Selection contains a duplicate or missing root folder; refresh the list")
		}
		seen[id] = true
		paths = append(paths, folderPath)
	}
	session, err := t.store.teraSession(ctx, t.key, accountID)
	if err != nil {
		return err
	}
	operation, cancel := context.WithTimeout(ctx, 90*time.Second)
	defer cancel()
	return t.provider.deleteFolders(operation, session, paths)
}

func (t *teraService) copyDriveFolders(ctx context.Context, sourceID, targetID int, fileIDs []int64) (teraDriveResult, error) {
	result := teraDriveResult{SourceAccount: sourceID, TargetAccount: targetID, Copied: []string{}}
	if sourceID < 1 || targetID < 1 || sourceID == targetID || len(fileIDs) == 0 || len(fileIDs) > 20 {
		return result, errors.New("Choose different source and destination accounts and 1–20 folders")
	}
	source, err := t.rootNames(ctx, sourceID, 0)
	if err != nil {
		return result, err
	}
	target, err := t.rootNames(ctx, targetID, 0)
	if err != nil {
		return result, err
	}
	if !source.complete || !target.complete {
		return result, errors.New("Folder listing is incomplete; narrow both account roots")
	}
	sourceSession, err := t.store.teraSession(ctx, t.key, sourceID)
	if err != nil {
		return result, err
	}
	targetSession, err := t.store.teraSession(ctx, t.key, targetID)
	if err != nil {
		return result, err
	}
	if targetSession.JSToken == "" {
		return result, fmt.Errorf("%w: reconnect the destination account with jsToken to copy folders", errTeraWriteCredentials)
	}
	byID := map[int64]teraFile{}
	targetNames := map[string]bool{}
	for _, f := range source.files {
		if f.IsDir == 1 {
			byID[f.ID] = f
		}
	}
	for _, f := range target.files {
		targetNames[f.Name] = true
	}
	seen := map[int64]bool{}
	for _, id := range fileIDs {
		if seen[id] || byID[id].ID == 0 {
			return result, errors.New("Selection contains a duplicate or missing folder")
		}
		seen[id] = true
		if targetNames[byID[id].Name] {
			return result, fmt.Errorf("Destination already contains %q", byID[id].Name)
		}
	}
	for _, id := range fileIDs {
		folder := byID[id]
		operation, cancel := context.WithTimeout(ctx, 90*time.Second)
		link, stepErr := t.provider.shareFolder(operation, sourceSession, folder.Path, 7)
		if stepErr == nil {
			var shareID, owner, sharedID int64
			shareID, owner, sharedID, stepErr = t.provider.sharedFolder(operation, targetSession, link, folder.Name)
			if stepErr == nil {
				stepErr = t.provider.transferFolder(operation, targetSession, shareID, owner, sharedID, target.root)
			}
		}
		cancel()
		if stepErr != nil {
			return result, fmt.Errorf("%s: %w", folder.Name, stepErr)
		}
		verified := false
		for attempt := 0; attempt < 3 && !verified; attempt++ {
			if attempt > 0 {
				select {
				case <-ctx.Done():
					return result, ctx.Err()
				case <-time.After(time.Second):
				}
			}
			checkCtx, stop := context.WithTimeout(ctx, 3*time.Minute)
			files, complete, listErr := t.provider.listRoot(checkCtx, targetSession, target.root, 100)
			stop()
			if listErr != nil {
				return result, fmt.Errorf("%s: transfer submitted, but destination verification failed: %w", folder.Name, listErr)
			}
			if !complete {
				return result, fmt.Errorf("%s: transfer submitted, but destination listing is incomplete", folder.Name)
			}
			for _, item := range files {
				if item.IsDir == 1 && item.Name == folder.Name {
					verified = true
					break
				}
			}
		}
		if !verified {
			return result, fmt.Errorf("%s: transfer submitted but the folder is not visible yet; refresh both accounts before retrying", folder.Name)
		}
		result.Copied = append(result.Copied, folder.Name)
	}
	return result, nil
}
