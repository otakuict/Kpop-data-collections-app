package gallery

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"log"
	"net/http"
	"strconv"
	"strings"
	"sync/atomic"
	"time"
	"unicode/utf8"

	"github.com/gin-gonic/gin"
)

func registerTeraBox(admin *gin.RouterGroup, store *Store, key string, sheet *SheetSync, sheetActive *atomic.Bool) {
	service := &teraService{store: store, key: key, provider: newTeraClient(), ai: exampleFinderFromEnv(), now: time.Now}
	if store != nil && store.db != nil {
		if err := store.pauseInterruptedCopyJobs(context.Background()); err != nil {
			log.Printf("TeraBox copy job recovery failed: %v", err)
		}
		if err := store.failInterruptedRecounts(context.Background()); err != nil {
			log.Printf("TeraBox recount recovery failed: %v", err)
		}
	}
	slot := make(chan struct{}, 1)
	exclusive := func(c *gin.Context) bool {
		select {
		case slot <- struct{}{}:
			return true
		default:
			c.JSON(409, gin.H{"error": "Another TeraBox operation is running; wait for it to finish"})
			return false
		}
	}
	admin.GET("/artists", func(c *gin.Context) {
		groups, err := store.artistCatalog(c.Request.Context())
		if err != nil {
			c.JSON(500, gin.H{"error": "Cannot load artist catalog"})
			return
		}
		c.JSON(200, gin.H{"groups": groups})
	})
	admin.POST("/artists", func(c *gin.Context) {
		var member artistMember
		c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, 16000)
		if c.ShouldBindJSON(&member) != nil {
			c.JSON(400, gin.H{"error": "Invalid artist JSON"})
			return
		}
		if err := store.saveArtistMember(c.Request.Context(), member); err != nil {
			c.JSON(400, gin.H{"error": err.Error()})
			return
		}
		c.JSON(200, gin.H{"saved": true})
	})
	admin.GET("/terabox/accounts", func(c *gin.Context) {
		accounts, err := store.teraAccounts(c.Request.Context())
		if err != nil {
			c.JSON(500, gin.H{"error": "Cannot load TeraBox accounts"})
			return
		}
		for i := range accounts {
			session, sessionErr := store.teraSession(c.Request.Context(), key, accounts[i].ID)
			if sessionErr != nil {
				accounts[i].Configured = false
				continue
			}
			accounts[i].Host = session.Host
			if accounts[i].Host == "" {
				accounts[i].Host = "www.terabox.com"
			}
		}
		c.JSON(200, gin.H{"accounts": accounts, "jevConfigured": service.ai.apiKey != "", "sheetSyncEnabled": sheetActive.Load()})
	})
	admin.GET("/terabox/accounts/:account/status", func(c *gin.Context) {
		id, err := strconv.Atoi(c.Param("account"))
		if err != nil || id < 1 {
			c.JSON(400, gin.H{"error": "Choose a valid account"})
			return
		}
		c.JSON(200, service.accountStatus(c.Request.Context(), id))
	})
	admin.GET("/terabox/title-check", func(c *gin.Context) {
		title, group, setDate := c.Query("title"), c.Query("group"), c.Query("setDate")
		if utf8.RuneCountInString(title) > 500 || utf8.RuneCountInString(group) > 150 || strings.TrimSpace(title) == "" || strings.TrimSpace(group) == "" {
			c.JSON(400, gin.H{"error": "Choose a final title and group"})
			return
		}
		date, err := time.Parse("2006-01-02", setDate)
		if err != nil || date.Year() < 2000 || date.Year() > 2099 {
			c.JSON(400, gin.H{"error": "Choose a valid photographed date"})
			return
		}
		normalized, _ := buildSetTitle(date, title)
		exists, err := store.teraTitleExists(c.Request.Context(), normalized, group)
		if err != nil {
			c.JSON(500, gin.H{"error": "Cannot check the gallery title"})
			return
		}
		c.JSON(200, gin.H{"duplicate": exists})
	})
	admin.PUT("/terabox/accounts/:account", func(c *gin.Context) {
		if !exclusive(c) {
			return
		}
		defer func() { <-slot }()
		id, err := strconv.Atoi(c.Param("account"))
		if err != nil || id < 1 {
			c.JSON(400, gin.H{"error": "Choose a valid account"})
			return
		}
		var input struct {
			Label  string `json:"label"`
			Root   string `json:"root"`
			Source string `json:"source"`
			teraSession
		}
		c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, 24000)
		if c.ShouldBindJSON(&input) != nil {
			c.JSON(400, gin.H{"error": "Invalid session JSON"})
			return
		}
		validateTeraSessionInput(&input.teraSession)
		a := teraAccount{ID: id, Label: input.Label, Root: input.Root, Source: input.Source}
		if err = store.saveTeraAccount(c.Request.Context(), key, a, input.teraSession); err != nil {
			c.JSON(400, gin.H{"error": err.Error()})
			return
		}
		c.JSON(200, gin.H{"saved": true})
	})
	admin.PATCH("/terabox/accounts/:account/bdstoken", func(c *gin.Context) {
		if !exclusive(c) {
			return
		}
		defer func() { <-slot }()
		id, err := strconv.Atoi(c.Param("account"))
		if err != nil || id < 1 {
			c.JSON(400, gin.H{"error": "Choose a valid account"})
			return
		}
		var input struct {
			BDSToken string `json:"bdstoken"`
		}
		c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, 4096)
		decoder := json.NewDecoder(c.Request.Body)
		decoder.DisallowUnknownFields()
		if decoder.Decode(&input) != nil || input.BDSToken == "" || len(input.BDSToken) > 2000 || strings.ContainsAny(input.BDSToken, "\r\n\x00") {
			c.JSON(400, gin.H{"error": "Provide a valid bdstoken"})
			return
		}
		if err := store.updateTeraBDSToken(c.Request.Context(), key, id, input.BDSToken); err != nil {
			if errors.Is(err, sql.ErrNoRows) {
				c.JSON(404, gin.H{"error": "TeraBox account is not connected"})
				return
			}
			c.JSON(500, gin.H{"error": "Cannot update saved TeraBox session"})
			return
		}
		c.JSON(200, gin.H{"saved": true})
	})
	admin.POST("/terabox/names", func(c *gin.Context) {
		if !exclusive(c) {
			return
		}
		defer func() { <-slot }()
		var input struct {
			AccountID int `json:"accountId"`
			Days      int `json:"days"`
		}
		c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, 1024)
		if c.ShouldBindJSON(&input) != nil || input.AccountID < 1 {
			c.JSON(400, gin.H{"error": "Choose a valid account"})
			return
		}
		if input.Days < 0 || input.Days > 10 {
			c.JSON(400, gin.H{"error": "Choose all dates or a lookback period from 1 to 10 days"})
			return
		}
		names, err := service.names(c.Request.Context(), input.AccountID, input.Days)
		if err != nil {
			var rejected *teraSessionError
			if errors.As(err, &rejected) {
				c.JSON(422, gin.H{"error": err.Error(), "code": "TERABOX_SESSION_REJECTED", "upstreamErrno": -6})
				return
			}
			c.JSON(502, gin.H{"error": err.Error()})
			return
		}
		c.JSON(200, names)
	})
	admin.POST("/terabox/drive/recount", func(c *gin.Context) {
		var input struct {
			AccountID int `json:"accountId"`
		}
		c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, 1024)
		decoder := json.NewDecoder(c.Request.Body)
		decoder.DisallowUnknownFields()
		if decoder.Decode(&input) != nil || input.AccountID < 1 {
			c.JSON(400, gin.H{"error": "Choose a valid account"})
			return
		}
		status, err := service.startFolderRecount(c.Request.Context(), input.AccountID)
		if err != nil {
			c.JSON(409, gin.H{"error": err.Error()})
			return
		}
		c.JSON(202, status)
	})
	admin.GET("/terabox/drive/recount/:account", func(c *gin.Context) {
		accountID, err := strconv.Atoi(c.Param("account"))
		if err != nil || accountID < 1 {
			c.JSON(400, gin.H{"error": "Choose a valid account"})
			return
		}
		status, err := service.folderScanStatus(c.Request.Context(), accountID)
		if err != nil {
			c.JSON(500, gin.H{"error": "Cannot read Re-count status"})
			return
		}
		c.JSON(200, status)
	})
	admin.POST("/terabox/drive/rename", func(c *gin.Context) {
		if !exclusive(c) {
			return
		}
		defer func() { <-slot }()
		var input struct {
			AccountID int    `json:"accountId"`
			FileID    int64  `json:"fileId"`
			Name      string `json:"name"`
		}
		c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, 2048)
		decoder := json.NewDecoder(c.Request.Body)
		decoder.DisallowUnknownFields()
		if decoder.Decode(&input) != nil || input.AccountID < 1 || input.FileID <= 0 || !validTeraFolderName(input.Name) {
			c.JSON(400, gin.H{"error": "Choose a folder and a valid new name"})
			return
		}
		if err := service.renameDriveFolder(c.Request.Context(), input.AccountID, input.FileID, input.Name); err != nil {
			if errors.Is(err, errTeraWriteCredentials) {
				c.JSON(422, gin.H{"error": err.Error(), "code": "TERABOX_WRITE_CREDENTIALS_MISSING"})
				return
			}
			c.JSON(502, gin.H{"error": err.Error()})
			return
		}
		c.JSON(200, gin.H{"renamed": true})
	})
	admin.POST("/terabox/drive/delete", func(c *gin.Context) {
		if !exclusive(c) {
			return
		}
		defer func() { <-slot }()
		var input struct {
			AccountID int     `json:"accountId"`
			FileIDs   []int64 `json:"fileIds"`
		}
		c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, 4096)
		decoder := json.NewDecoder(c.Request.Body)
		decoder.DisallowUnknownFields()
		if decoder.Decode(&input) != nil || input.AccountID < 1 || len(input.FileIDs) == 0 || len(input.FileIDs) > 100 {
			c.JSON(400, gin.H{"error": "Choose 1–100 folders to delete"})
			return
		}
		if err := service.deleteDriveFolders(c.Request.Context(), input.AccountID, input.FileIDs); err != nil {
			if errors.Is(err, errTeraWriteCredentials) {
				c.JSON(422, gin.H{"error": err.Error(), "code": "TERABOX_WRITE_CREDENTIALS_MISSING"})
				return
			}
			c.JSON(502, gin.H{"error": err.Error()})
			return
		}
		c.JSON(200, gin.H{"deleted": len(input.FileIDs)})
	})
	admin.POST("/terabox/drive/copy", func(c *gin.Context) {
		if !exclusive(c) {
			return
		}
		defer func() { <-slot }()
		var input struct {
			AccountID       int     `json:"accountId"`
			TargetAccountID int     `json:"targetAccountId"`
			FileIDs         []int64 `json:"fileIds"`
		}
		c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, 2048)
		decoder := json.NewDecoder(c.Request.Body)
		decoder.DisallowUnknownFields()
		if decoder.Decode(&input) != nil || input.AccountID < 1 || input.TargetAccountID < 1 || input.TargetAccountID == input.AccountID || len(input.FileIDs) == 0 || len(input.FileIDs) > 20 {
			c.JSON(400, gin.H{"error": "Choose different source and destination accounts and 1–20 folders"})
			return
		}
		result, err := service.copyDriveFolders(c.Request.Context(), input.AccountID, input.TargetAccountID, input.FileIDs)
		if err != nil {
			if errors.Is(err, errTeraWriteCredentials) {
				c.JSON(422, gin.H{"error": err.Error(), "code": "TERABOX_WRITE_CREDENTIALS_MISSING", "copied": result.Copied})
				return
			}
			var apiErr *teraAPIError
			if errors.As(err, &apiErr) && apiErr.errno == 105 {
				c.JSON(422, gin.H{"error": "TeraBox could not open the new share link. Refresh both accounts before retrying.", "code": "TERABOX_SHARE_UNAVAILABLE", "copied": result.Copied})
				return
			}
			c.JSON(424, gin.H{"error": err.Error(), "code": "TERABOX_COPY_FAILED", "copied": result.Copied})
			return
		}
		c.JSON(200, result)
	})
	admin.POST("/terabox/drive/copy-jobs", func(c *gin.Context) {
		var input struct {
			AccountID       int   `json:"accountId"`
			TargetAccountID int   `json:"targetAccountId"`
			FileID          int64 `json:"fileId"`
		}
		c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, 2048)
		if c.ShouldBindJSON(&input) != nil {
			c.JSON(400, gin.H{"error": "Choose one folder and two accounts"})
			return
		}
		job, err := service.newCopyJob(c.Request.Context(), input.AccountID, input.TargetAccountID, input.FileID)
		if err != nil {
			c.JSON(422, gin.H{"error": err.Error()})
			return
		}
		c.JSON(202, job)
	})
	admin.GET("/terabox/drive/copy-jobs", func(c *gin.Context) {
		rows, err := store.db.QueryContext(c.Request.Context(), `SELECT id FROM terabox_copy_jobs ORDER BY updated_at DESC LIMIT 20`)
		if err != nil {
			c.JSON(500, gin.H{"error": "Cannot list copy jobs"})
			return
		}
		ids := []string{}
		for rows.Next() {
			var id string
			if rows.Scan(&id) == nil {
				ids = append(ids, id)
			}
		}
		rows.Close()
		jobs := []teraCopyJob{}
		for _, id := range ids {
			if job, err := service.getCopyJob(c.Request.Context(), id); err == nil {
				jobs = append(jobs, job)
			}
		}
		c.JSON(200, gin.H{"jobs": jobs})
	})
	admin.GET("/terabox/drive/copy-jobs/:id", func(c *gin.Context) {
		job, err := service.getCopyJob(c.Request.Context(), c.Param("id"))
		if errors.Is(err, sql.ErrNoRows) {
			c.JSON(404, gin.H{"error": "Copy job not found"})
			return
		}
		if err != nil {
			c.JSON(500, gin.H{"error": "Cannot read copy job"})
			return
		}
		c.JSON(200, job)
	})
	admin.POST("/terabox/drive/copy-jobs/:id/:action", func(c *gin.Context) {
		job, err := service.setCopyJobStatus(c.Request.Context(), c.Param("id"), c.Param("action"))
		if errors.Is(err, sql.ErrNoRows) {
			c.JSON(404, gin.H{"error": "Copy job not found"})
			return
		}
		if err != nil {
			c.JSON(409, gin.H{"error": err.Error()})
			return
		}
		c.JSON(200, job)
	})
	admin.POST("/terabox/share-latest", func(c *gin.Context) {
		if !exclusive(c) {
			return
		}
		defer func() { <-slot }()
		var input struct {
			AccountID int `json:"accountId"`
			Period    int `json:"period"`
		}
		c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, 1024)
		decoder := json.NewDecoder(c.Request.Body)
		decoder.DisallowUnknownFields()
		if decoder.Decode(&input) != nil || input.AccountID < 1 || (input.Period != 0 && input.Period != 1 && input.Period != 7) {
			c.JSON(400, gin.H{"error": "Choose a valid account and a share duration of 24 hours, 7 days, or forever"})
			return
		}
		shared, err := service.shareLatestFolder(c.Request.Context(), input.AccountID, input.Period)
		if err != nil {
			var rejected *teraSessionError
			if errors.As(err, &rejected) {
				c.JSON(422, gin.H{"error": err.Error(), "code": "TERABOX_SESSION_REJECTED", "upstreamErrno": -6})
				return
			}
			c.JSON(502, gin.H{"error": err.Error()})
			return
		}
		c.JSON(200, shared)
	})
	shareError := func(c *gin.Context, err error) {
		var rejected *teraSessionError
		if errors.As(err, &rejected) {
			c.JSON(422, gin.H{"error": err.Error(), "code": "TERABOX_SESSION_REJECTED", "upstreamErrno": -6})
		} else if errors.Is(err, sql.ErrNoRows) {
			c.JSON(404, gin.H{"error": "Image set not found"})
		} else {
			c.JSON(502, gin.H{"error": err.Error()})
		}
	}
	admin.POST("/sets/:id/terabox/share", func(c *gin.Context) {
		if !exclusive(c) {
			return
		}
		defer func() { <-slot }()
		id, err := strconv.ParseInt(c.Param("id"), 10, 64)
		if err != nil || id < 1 {
			c.JSON(400, gin.H{"error": "Choose a valid image set"})
			return
		}
		result, err := service.prepareSetShare(c.Request.Context(), SetID(id))
		if err != nil {
			shareError(c, err)
			return
		}
		c.JSON(200, result)
	})
	admin.POST("/sets/:id/terabox/share-confirm", func(c *gin.Context) {
		if !exclusive(c) {
			return
		}
		defer func() { <-slot }()
		id, err := strconv.ParseInt(c.Param("id"), 10, 64)
		if err != nil || id < 1 {
			c.JSON(400, gin.H{"error": "Choose a valid image set"})
			return
		}
		var choice teraFolderChoice
		c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, 1024)
		decoder := json.NewDecoder(c.Request.Body)
		decoder.DisallowUnknownFields()
		if decoder.Decode(&choice) != nil || choice.AccountID < 1 || choice.FileID < 1 {
			c.JSON(400, gin.H{"error": "Choose a TeraBox folder"})
			return
		}
		result, err := service.shareSetFolder(c.Request.Context(), SetID(id), choice)
		if err != nil {
			shareError(c, err)
			return
		}
		c.JSON(200, result)
	})
	admin.POST("/terabox/preview", func(c *gin.Context) {
		if !exclusive(c) {
			return
		}
		defer func() { <-slot }()
		var input struct {
			AccountID int  `json:"accountId"`
			Days      *int `json:"days"`
		}
		c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, 1024)
		if c.ShouldBindJSON(&input) != nil || input.AccountID < 1 {
			c.JSON(400, gin.H{"error": "Choose a valid account"})
			return
		}
		days := 5
		if input.Days != nil {
			days = *input.Days
		}
		if days < 1 || days > 10 {
			c.JSON(400, gin.H{"error": "Choose a lookback period from 1 to 10 days"})
			return
		}
		if err := store.reconcileTeraImports(c.Request.Context()); err != nil {
			c.JSON(500, gin.H{"error": "Cannot reconcile previous imports"})
			return
		}
		preview, err := service.preview(c.Request.Context(), input.AccountID, days)
		if err != nil {
			log.Printf("terabox.preview.failed id=%s account=%d error=%q", requestID(c.Request.Context()), input.AccountID, err.Error())
			var rejected *teraSessionError
			if errors.As(err, &rejected) {
				c.JSON(422, gin.H{"error": err.Error(), "code": "TERABOX_SESSION_REJECTED", "upstreamErrno": -6})
				return
			}
			c.JSON(502, gin.H{"error": err.Error()})
			return
		}
		c.JSON(200, preview)
	})
	admin.POST("/terabox/commit", func(c *gin.Context) {
		if !exclusive(c) {
			return
		}
		defer func() { <-slot }()
		var input teraImportRequest
		c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, 512<<10)
		decoder := json.NewDecoder(c.Request.Body)
		decoder.DisallowUnknownFields()
		if decoder.Decode(&input) != nil {
			c.JSON(400, gin.H{"error": "Invalid confirmation JSON"})
			return
		}
		results, err := service.commit(c.Request.Context(), sheet, sheetActive.Load(), input)
		if err != nil {
			c.JSON(409, gin.H{"error": err.Error(), "results": results})
			return
		}
		c.JSON(200, gin.H{"results": results})
	})
	admin.POST("/terabox/recover", func(c *gin.Context) {
		if !exclusive(c) {
			return
		}
		defer func() { <-slot }()
		var input struct {
			AccountID int `json:"accountId"`
		}
		c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, 1024)
		if c.ShouldBindJSON(&input) != nil || input.AccountID < 1 {
			c.JSON(400, gin.H{"error": "Choose a valid account"})
			return
		}
		results, err := service.recover(c.Request.Context(), sheet, sheetActive.Load(), input.AccountID)
		if err != nil {
			c.JSON(502, gin.H{"error": "Cannot verify the live Google Sheet; pending receipts were retained"})
			return
		}
		c.JSON(200, gin.H{"results": results})
	})
}
