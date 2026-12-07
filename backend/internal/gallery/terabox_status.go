package gallery

import (
	"context"
	"database/sql"
	"errors"
	"time"
)

type teraAccountStatus struct {
	AccountID   int    `json:"accountId"`
	OK          bool   `json:"ok"`
	RenameReady bool   `json:"renameReady"`
	WriteReady  bool   `json:"writeReady"`
	Message     string `json:"message"`
}

// accountStatus tests the saved root with the same browser session used by scans.
// It does not return credentials or mutate the TeraBox account.
func (t *teraService) accountStatus(ctx context.Context, accountID int) teraAccountStatus {
	result := teraAccountStatus{AccountID: accountID}
	var root string
	if err := t.store.db.QueryRowContext(ctx, "SELECT root FROM terabox_accounts WHERE id=?", accountID).Scan(&root); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			result.Message = "Account is not connected"
		} else {
			result.Message = "Could not load the account"
		}
		return result
	}
	session, err := t.store.teraSession(ctx, t.key, accountID)
	if err != nil {
		result.Message = "Saved session is unavailable; reconnect this account"
		return result
	}
	checkCtx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	if _, err := t.provider.list(checkCtx, session, root, 1); err != nil {
		var rejected *teraSessionError
		if errors.As(err, &rejected) {
			result.Message = "TeraBox rejected this session; reconnect this account"
		} else {
			result.Message = "Could not read the saved root folder; check the API host, session, and root path"
		}
		return result
	}
	result.OK = true
	result.RenameReady = session.JSToken != ""
	result.WriteReady = session.BDSToken != "" && session.JSToken != ""
	if result.WriteReady {
		result.Message = "Connected"
	} else if result.RenameReady {
		result.Message = "Folder listing works; rename can be attempted with jsToken. Copying into this account needs bdstoken"
	} else {
		result.Message = "Folder listing works; jsToken is needed for rename and jsToken plus bdstoken for copy"
	}
	return result
}
