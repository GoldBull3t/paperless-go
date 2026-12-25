package api

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"paperless-go/internal/compress"
	"paperless-go/internal/consumer"
	"paperless-go/internal/crypto"
	"paperless-go/internal/models"
)

// withDecryptedPDFFile transparently decrypts vault/at-rest encrypted PDFs to a 0600 temp file,
// executes fn(workPath), re-encrypts atomically back to filePath on success, and shreds the temp file.
func (h *DocumentsHandler) withDecryptedPDFFile(docID int, filePath string, fn func(workPath string) error) error {
	isVaultEnc, _ := crypto.IsVaultEncryptedFile(filePath)
	isAtRestEnc, _ := crypto.IsEncryptedFile(filePath)
	if !isVaultEnc && !isAtRestEnc {
		return fn(filePath)
	}

	tmpPlain, err := os.CreateTemp("", fmt.Sprintf("paperless-pdfwork-%d-*.pdf", docID))
	if err != nil {
		return fmt.Errorf("failed creating temp file: %w", err)
	}
	tmpPath := tmpPlain.Name()
	_ = tmpPlain.Close()
	defer func() { _ = crypto.ShredFile(tmpPath) }()

	var vmek []byte
	if isVaultEnc {
		if h.vm == nil {
			return fmt.Errorf("vault manager unavailable for encrypted document %d", docID)
		}
		vmek, err = h.vm.GetActiveVMEK()
		if err != nil {
			return err
		}
		defer func() {
			for i := range vmek {
				vmek[i] = 0
			}
		}()
		if err := crypto.DecryptVaultFile(filePath, tmpPath, vmek); err != nil {
			return fmt.Errorf("failed decrypting vault PDF %d: %w", docID, err)
		}
	} else {
		stream, sErr := crypto.OpenDecryptedStream(filePath, h.cfg.EncryptionKey)
		if sErr != nil {
			return fmt.Errorf("failed decrypting at-rest PDF %d: %w", docID, sErr)
		}
		outF, oErr := os.OpenFile(tmpPath, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0600)
		if oErr != nil {
			_ = stream.Close()
			return oErr
		}
		_, copyErr := io.Copy(outF, stream)
		_ = stream.Close()
		_ = outF.Close()
		if copyErr != nil {
			return copyErr
		}
	}

	if err := fn(tmpPath); err != nil {
		return err
	}

	if isVaultEnc {
		return crypto.EncryptVaultFile(tmpPath, filePath, vmek)
	}
	return crypto.EncryptFileStream(tmpPath, filePath, h.cfg.EncryptionKey)
}

// decryptPDFReadCopy returns a readable plaintext path for docID.
// If the file is encrypted (vault or at-rest), it decrypts to a 0600 temp file and returns isTemp=true
// so the caller can shred it when done.
func (h *DocumentsHandler) decryptPDFReadCopy(docID int, filePath string) (path string, isTemp bool, err error) {
	isVaultEnc, _ := crypto.IsVaultEncryptedFile(filePath)
	isAtRestEnc, _ := crypto.IsEncryptedFile(filePath)
	if !isVaultEnc && !isAtRestEnc {
		return filePath, false, nil
	}

	tmpPlain, err := os.CreateTemp("", fmt.Sprintf("paperless-pdfread-%d-*.pdf", docID))
	if err != nil {
		return "", false, fmt.Errorf("failed creating temp file: %w", err)
	}
	tmpPath := tmpPlain.Name()
	_ = tmpPlain.Close()

	if isVaultEnc {
		if h.vm == nil {
			_ = crypto.ShredFile(tmpPath)
			return "", false, fmt.Errorf("vault manager unavailable for encrypted document %d", docID)
		}
		vmek, vErr := h.vm.GetActiveVMEK()
		if vErr != nil {
			_ = crypto.ShredFile(tmpPath)
			return "", false, vErr
		}
		defer func() {
			for i := range vmek {
				vmek[i] = 0
			}
		}()
		if err := crypto.DecryptVaultFile(filePath, tmpPath, vmek); err != nil {
			_ = crypto.ShredFile(tmpPath)
			return "", false, fmt.Errorf("failed decrypting vault PDF %d: %w", docID, err)
		}
		return tmpPath, true, nil
	}

	stream, sErr := crypto.OpenDecryptedStream(filePath, h.cfg.EncryptionKey)
	if sErr != nil {
		_ = crypto.ShredFile(tmpPath)
		return "", false, fmt.Errorf("failed decrypting at-rest PDF %d: %w", docID, sErr)
	}
	outF, oErr := os.OpenFile(tmpPath, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0600)
	if oErr != nil {
		_ = stream.Close()
		_ = crypto.ShredFile(tmpPath)
		return "", false, oErr
	}
	_, copyErr := io.Copy(outF, stream)
	_ = stream.Close()
	_ = outF.Close()
	if copyErr != nil {
		_ = crypto.ShredFile(tmpPath)
		return "", false, copyErr
	}
	return tmpPath, true, nil
}

// calculateLogicalChecksum computes SHA-256 of the plaintext bytes (even if stored encrypted on disk).
func (h *DocumentsHandler) calculateLogicalChecksum(docID int, filePath string) (string, error) {
	var sum string
	err := h.withDecryptedPDFFile(docID, filePath, func(workPath string) error {
		var cErr error
		sum, cErr = consumer.CalculateChecksum(workPath)
		return cErr
	})
	return sum, err
}

func (h *DocumentsHandler) hasLockedVaultDoc(docIDs []int, user *models.User) bool {
	if !h.isVaultLockedFor(user) {
		return false
	}
	for _, id := range docIDs {
		var isVault int
		if err := h.db.QueryRow("SELECT is_vault FROM documents WHERE id = ?", id).Scan(&isVault); err == nil && isVault == 1 {
			return true
		}
	}
	return false
}

// validatePDFDocsAccess checks ownership and vault lock status for all target documents.
func (h *DocumentsHandler) validatePDFDocsAccess(w http.ResponseWriter, r *http.Request, docIDs []int) (*models.User, bool) {
	user := GetUserFromContext(r.Context())
	allowedDocs := h.filterAllowedDocuments(docIDs, user)
	if len(allowedDocs) != len(docIDs) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusForbidden)
		_, _ = w.Write([]byte(`{"detail": "You do not have permission to perform this action."}`))
		return nil, false
	}
	if h.hasLockedVaultDoc(allowedDocs, user) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusLocked)
		_, _ = w.Write([]byte(`{"detail": "One or more documents are in the locked vault."}`))
		return nil, false
	}
	return user, true
}

// Rotate (/api/documents/rotate/)
func (h *DocumentsHandler) Rotate(w http.ResponseWriter, r *http.Request) {
	var input struct {
		Documents []int `json:"documents"`
		Degrees   int   `json:"degrees"`
	}
	_ = json.NewDecoder(r.Body).Decode(&input)
	if input.Degrees == 0 {
		input.Degrees = 90
	}
	user, ok := h.validatePDFDocsAccess(w, r, input.Documents)
	if !ok {
		return
	}
	var uID *int
	if user != nil {
		uID = &user.ID
	}
	pdfProc := consumer.NewPDFProcessor()
	for _, id := range input.Documents {
		filePath, mimeType, err := h.getOriginalFilePath(id)
		if err != nil {
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusNotFound)
			_ = json.NewEncoder(w).Encode(map[string]string{"detail": fmt.Sprintf("Document %d file not found.", id)})
			return
		}
		if strings.Contains(mimeType, "pdf") || strings.HasSuffix(strings.ToLower(filePath), ".pdf") {
			if rotErr := h.withDecryptedPDFFile(id, filePath, func(workPath string) error {
				return pdfProc.RotatePDF(workPath, workPath, input.Degrees, nil)
			}); rotErr != nil {
				w.Header().Set("Content-Type", "application/json")
				w.WriteHeader(http.StatusInternalServerError)
				_ = json.NewEncoder(w).Encode(map[string]string{"detail": fmt.Sprintf("Failed rotating document %d: %v", id, rotErr)})
				return
			}
			if newSum, err := h.calculateLogicalChecksum(id, filePath); err == nil {
				_, _ = h.db.Exec("UPDATE documents SET checksum = ?, modified = CURRENT_TIMESTAMP WHERE id = ?", newSum, id)
			}
		}
		var isVault int
		_ = h.db.QueryRow("SELECT is_vault FROM documents WHERE id = ?", id).Scan(&isVault)
		if isVault == 0 {
			thumbPath := filepath.Join(h.cfg.MediaDir, "documents", "thumbnails", fmt.Sprintf("%07d.png", id))
			_ = consumer.GenerateThumbnail(filePath, thumbPath, mimeType)
		}
		h.logHistory(id, "rotate", map[string]interface{}{"rotation": input.Degrees}, uID)
	}
	w.Header().Set("Content-Type", "application/json")
	_, _ = w.Write([]byte(`{"result": "OK"}`))
}

// Merge (/api/documents/merge/)
func (h *DocumentsHandler) Merge(w http.ResponseWriter, r *http.Request) {
	var input struct {
		Documents       []int `json:"documents"`
		DeleteOriginals bool  `json:"delete_originals"`
	}
	_ = json.NewDecoder(r.Body).Decode(&input)
	if len(input.Documents) < 2 {
		http.Error(w, "At least 2 documents required to merge", http.StatusBadRequest)
		return
	}
	user, ok := h.validatePDFDocsAccess(w, r, input.Documents)
	if !ok {
		return
	}
	var uID *int
	if user != nil {
		uID = &user.ID
	}
	targetID := input.Documents[0]
	pdfProc := consumer.NewPDFProcessor()

	targetPath, targetMime, errTarget := h.getOriginalFilePath(targetID)
	if errTarget != nil || (!strings.Contains(targetMime, "pdf") && !strings.HasSuffix(strings.ToLower(targetPath), ".pdf")) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusBadRequest)
		_, _ = w.Write([]byte(`{"detail": "Target document must be a valid PDF to merge."}`))
		return
	}

	pdfFiles := []string{targetPath}
	for i := 1; i < len(input.Documents); i++ {
		sourceID := input.Documents[i]
		srcPath, srcMime, errSrc := h.getOriginalFilePath(sourceID)
		if errSrc != nil || (!strings.Contains(srcMime, "pdf") && !strings.HasSuffix(strings.ToLower(srcPath), ".pdf")) {
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusBadRequest)
			_ = json.NewEncoder(w).Encode(map[string]string{"detail": fmt.Sprintf("Document %d must be a valid PDF to merge (originals preserved).", sourceID)})
			return
		}
		pdfFiles = append(pdfFiles, srcPath)
	}

	if err := h.withDecryptedPDFFile(targetID, targetPath, func(workTarget string) error {
		tmpMerged := workTarget + ".merge.pdf"
		workFiles := make([]string, len(pdfFiles))
		copy(workFiles, pdfFiles)
		workFiles[0] = workTarget
		var tempCleanups []string
		defer func() {
			for _, tp := range tempCleanups {
				_ = crypto.ShredFile(tp)
			}
		}()
		for i := 1; i < len(pdfFiles); i++ {
			srcID := input.Documents[i]
			srcPath := pdfFiles[i]
			decPath, isTemp, decErr := h.decryptPDFReadCopy(srcID, srcPath)
			if decErr != nil {
				return decErr
			}
			if isTemp {
				tempCleanups = append(tempCleanups, decPath)
			}
			workFiles[i] = decPath
		}
		if err := pdfProc.MergePDFs(workFiles, tmpMerged); err != nil {
			_ = os.Remove(tmpMerged)
			return err
		}
		if err := os.Rename(tmpMerged, workTarget); err != nil {
			_ = os.Remove(tmpMerged)
			return err
		}
		if pc, err := pdfProc.GetPageCount(workTarget); err == nil && pc > 0 {
			_, _ = h.db.Exec("UPDATE documents SET page_count = ? WHERE id = ?", pc, targetID)
		}
		return nil
	}); err != nil {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusInternalServerError)
		_ = json.NewEncoder(w).Encode(map[string]string{"detail": "PDF merge failed (originals preserved): " + err.Error()})
		return
	}

	// Safely decompress zstd content before concatenating
	var parts []string
	for _, docID := range input.Documents {
		var rawContent string
		_ = h.db.QueryRow("SELECT content FROM documents WHERE id = ?", docID).Scan(&rawContent)
		if dec := strings.TrimSpace(compress.DecompressText(rawContent)); dec != "" {
			parts = append(parts, dec)
		}
	}
	combinedText := strings.Join(parts, "\n\n")
	compressedCombined := compress.CompressText(combinedText)
	_, _ = h.db.Exec("UPDATE documents SET content = ?, modified = CURRENT_TIMESTAMP WHERE id = ?", compressedCombined, targetID)
	_, _ = h.db.Exec("INSERT OR REPLACE INTO documents_fts (rowid, title, content) VALUES (?, (SELECT title FROM documents WHERE id = ?), ?)", targetID, targetID, combinedText)
	if newSum, err := h.calculateLogicalChecksum(targetID, targetPath); err == nil {
		_, _ = h.db.Exec("UPDATE documents SET checksum = ? WHERE id = ?", newSum, targetID)
	}
	var targetIsVault int
	_ = h.db.QueryRow("SELECT is_vault FROM documents WHERE id = ?", targetID).Scan(&targetIsVault)
	if targetIsVault == 0 {
		thumbPath := filepath.Join(h.cfg.MediaDir, "documents", "thumbnails", fmt.Sprintf("%07d.png", targetID))
		_ = consumer.GenerateThumbnail(targetPath, thumbPath, targetMime)
	}

	// Only soft-delete source documents AFTER the merged PDF is safely committed
	if input.DeleteOriginals {
		for i := 1; i < len(input.Documents); i++ {
			sourceID := input.Documents[i]
			_, _ = h.db.Exec("UPDATE documents SET deleted_at = CURRENT_TIMESTAMP WHERE id = ?", sourceID)
			h.logHistory(sourceID, "delete", map[string]interface{}{"reason": "merged into document " + strconv.Itoa(targetID)}, uID)
		}
	}

	h.logHistory(targetID, "merge", map[string]interface{}{"merged_documents": input.Documents[1:]}, uID)

	w.Header().Set("Content-Type", "application/json")
	_, _ = w.Write([]byte(`{"result": "OK"}`))
}

// MergeAsVersions (/api/documents/merge_as_versions/)
func (h *DocumentsHandler) MergeAsVersions(w http.ResponseWriter, r *http.Request) {
	var input struct {
		Documents      []int `json:"documents"`
		RootDocumentID int   `json:"root_document_id"`
	}
	_ = json.NewDecoder(r.Body).Decode(&input)
	if input.RootDocumentID <= 0 && len(input.Documents) > 0 {
		input.RootDocumentID = input.Documents[0]
	}
	toCheck := make([]int, 0, len(input.Documents)+1)
	if input.RootDocumentID > 0 {
		toCheck = append(toCheck, input.RootDocumentID)
	}
	toCheck = append(toCheck, input.Documents...)
	user, ok := h.validatePDFDocsAccess(w, r, toCheck)
	if !ok {
		return
	}
	var uID *int
	if user != nil {
		uID = &user.ID
	}
	for _, id := range input.Documents {
		if id != input.RootDocumentID {
			_, _ = h.db.Exec("UPDATE documents SET root_document_id = ? WHERE id = ?", input.RootDocumentID, id)
			h.logHistory(id, "update_version", map[string]interface{}{"root_document_id": input.RootDocumentID}, uID)
		}
	}
	h.logHistory(input.RootDocumentID, "update_version", map[string]interface{}{"added_versions": input.Documents}, uID)

	w.Header().Set("Content-Type", "application/json")
	_, _ = w.Write([]byte(`{"result": "OK"}`))
}

// EditPDF (/api/documents/edit_pdf/)
func (h *DocumentsHandler) EditPDF(w http.ResponseWriter, r *http.Request) {
	var input struct {
		Documents  []int                    `json:"documents"`
		Operations []map[string]interface{} `json:"operations"`
	}
	_ = json.NewDecoder(r.Body).Decode(&input)
	user, ok := h.validatePDFDocsAccess(w, r, input.Documents)
	if !ok {
		return
	}
	var uID *int
	if user != nil {
		uID = &user.ID
	}
	pdfProc := consumer.NewPDFProcessor()
	for _, id := range input.Documents {
		filePath, mimeType, err := h.getOriginalFilePath(id)
		if err != nil {
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusNotFound)
			_ = json.NewEncoder(w).Encode(map[string]string{"detail": fmt.Sprintf("Document %d file not found.", id)})
			return
		}
		if strings.Contains(mimeType, "pdf") || strings.HasSuffix(strings.ToLower(filePath), ".pdf") {
			if editErr := h.withDecryptedPDFFile(id, filePath, func(workPath string) error {
				var pagesToRemove []string
				for _, op := range input.Operations {
					if isDel, ok := op["delete"].(bool); ok && isDel {
						if pageNum, ok := op["page"].(float64); ok {
							pagesToRemove = append(pagesToRemove, strconv.Itoa(int(pageNum)))
						} else if pageStr, ok := op["page"].(string); ok {
							pagesToRemove = append(pagesToRemove, pageStr)
						}
					}
					if rotVal, ok := op["rotate"].(float64); ok && int(rotVal) != 0 {
						var targetPages []string
						if pageNum, ok := op["page"].(float64); ok {
							targetPages = []string{strconv.Itoa(int(pageNum))}
						} else if pageStr, ok := op["page"].(string); ok {
							targetPages = []string{pageStr}
						}
						if err := pdfProc.RotatePDF(workPath, workPath, int(rotVal), targetPages); err != nil {
							return err
						}
					}
				}
				if len(pagesToRemove) > 0 {
					if err := pdfProc.RemovePages(workPath, workPath, pagesToRemove); err != nil {
						return err
					}
				}
				if pc, err := pdfProc.GetPageCount(workPath); err == nil && pc > 0 {
					_, _ = h.db.Exec("UPDATE documents SET page_count = ? WHERE id = ?", pc, id)
				}
				return nil
			}); editErr != nil {
				w.Header().Set("Content-Type", "application/json")
				w.WriteHeader(http.StatusInternalServerError)
				_ = json.NewEncoder(w).Encode(map[string]string{"detail": fmt.Sprintf("Failed editing PDF document %d: %v", id, editErr)})
				return
			}
			if newSum, err := h.calculateLogicalChecksum(id, filePath); err == nil {
				_, _ = h.db.Exec("UPDATE documents SET checksum = ?, modified = CURRENT_TIMESTAMP WHERE id = ?", newSum, id)
			}
			var isVault int
			_ = h.db.QueryRow("SELECT is_vault FROM documents WHERE id = ?", id).Scan(&isVault)
			if isVault == 0 {
				thumbPath := filepath.Join(h.cfg.MediaDir, "documents", "thumbnails", fmt.Sprintf("%07d.png", id))
				_ = consumer.GenerateThumbnail(filePath, thumbPath, mimeType)
			}
		}
		h.logHistory(id, "edit_pdf", map[string]interface{}{"operations": input.Operations}, uID)
	}
	w.Header().Set("Content-Type", "application/json")
	_, _ = w.Write([]byte(`{"result": "OK"}`))
}

// RemovePassword (/api/documents/remove_password/)
func (h *DocumentsHandler) RemovePassword(w http.ResponseWriter, r *http.Request) {
	var input struct {
		Documents []int  `json:"documents"`
		Password  string `json:"password"`
	}
	_ = json.NewDecoder(r.Body).Decode(&input)
	user, ok := h.validatePDFDocsAccess(w, r, input.Documents)
	if !ok {
		return
	}
	var uID *int
	if user != nil {
		uID = &user.ID
	}
	pdfProc := consumer.NewPDFProcessor()
	for _, id := range input.Documents {
		filePath, mimeType, err := h.getOriginalFilePath(id)
		if err != nil {
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusNotFound)
			_ = json.NewEncoder(w).Encode(map[string]string{"detail": fmt.Sprintf("Document %d file not found.", id)})
			return
		}
		if strings.Contains(mimeType, "pdf") || strings.HasSuffix(strings.ToLower(filePath), ".pdf") {
			if decErr := h.withDecryptedPDFFile(id, filePath, func(workPath string) error {
				if err := pdfProc.DecryptPDF(workPath, workPath, input.Password); err != nil {
					return err
				}
				if pc, err := pdfProc.GetPageCount(workPath); err == nil && pc > 0 {
					_, _ = h.db.Exec("UPDATE documents SET page_count = ? WHERE id = ?", pc, id)
				}
				return nil
			}); decErr != nil {
				w.Header().Set("Content-Type", "application/json")
				w.WriteHeader(http.StatusBadRequest)
				_ = json.NewEncoder(w).Encode(map[string]string{"detail": fmt.Sprintf("Failed removing password from document %d: %v", id, decErr)})
				return
			}
			if newSum, err := h.calculateLogicalChecksum(id, filePath); err == nil {
				_, _ = h.db.Exec("UPDATE documents SET checksum = ?, modified = CURRENT_TIMESTAMP WHERE id = ?", newSum, id)
			}
			var isVault int
			_ = h.db.QueryRow("SELECT is_vault FROM documents WHERE id = ?", id).Scan(&isVault)
			if isVault == 0 {
				thumbPath := filepath.Join(h.cfg.MediaDir, "documents", "thumbnails", fmt.Sprintf("%07d.png", id))
				_ = consumer.GenerateThumbnail(filePath, thumbPath, mimeType)
			}
			h.logHistory(id, "remove_password", map[string]interface{}{"status": "unlocked"}, uID)
		}
	}
	w.Header().Set("Content-Type", "application/json")
	_, _ = w.Write([]byte(`{"result": "OK"}`))
}
