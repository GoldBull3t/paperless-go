package consumer

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"image"
	_ "image/jpeg"
	_ "image/png"
	"io"
	"mime"
	"os"
	"path/filepath"
	"strings"
	"time"

	"context"
	"encoding/json"
	"log"

	"paperless-go/internal/ai"
	"paperless-go/internal/barcode"
	"paperless-go/internal/classifier"
	"paperless-go/internal/compress"
	"paperless-go/internal/config"
	"paperless-go/internal/crypto"
	"paperless-go/internal/database"
	"paperless-go/internal/models"
	"paperless-go/internal/workflow"
)

type Consumer struct {
	db             *database.DB
	cfg            *config.Config
	clf            *classifier.Classifier
	wfEngine       *workflow.Engine
	barcodeScanner *barcode.Scanner
	aiProvider     ai.Provider
	ragSvc         *ai.RAGService
	extractor      *ai.ExtractorService
}

func NewConsumer(db *database.DB, cfg *config.Config) *Consumer {
	c := &Consumer{
		db:       db,
		cfg:      cfg,
		clf:      classifier.NewClassifier(db),
		wfEngine: workflow.NewEngine(db),
	}
	c.wfEngine.SetPasswordRemover(func(docID int, password string) error {
		var origName, mimeType string
		if err := db.QueryRow("SELECT original_filename, mime_type FROM documents WHERE id = ?", docID).Scan(&origName, &mimeType); err != nil {
			return err
		}
		if !strings.Contains(mimeType, "pdf") && !strings.HasSuffix(strings.ToLower(origName), ".pdf") {
			return nil
		}
		ext := strings.ToLower(filepath.Ext(origName))
		if ext == "" {
			ext = ".pdf"
		}
		origPath := filepath.Join(cfg.MediaDir, "documents", "originals", fmt.Sprintf("%07d%s", docID, ext))
		if err := NewPDFProcessor().DecryptPDF(origPath, origPath, password); err != nil {
			return err
		}
		if newSum, err := CalculateChecksum(origPath); err == nil {
			_, _ = db.Exec("UPDATE documents SET checksum = ?, modified = CURRENT_TIMESTAMP WHERE id = ?", newSum, docID)
		}
		return nil
	})

	if cfg != nil {
		barcodeCfg := barcode.Config{
			Enabled:             cfg.EnableBarcodes,
			SeparatorString:     cfg.BarcodeSeparator,
			EnableASN:           cfg.BarcodeEnableASN,
			ASNPrefix:           cfg.BarcodeASNPrefix,
			RemoveSeparatorPage: true,
		}
		c.barcodeScanner = barcode.NewScanner(barcodeCfg)
	}

	if cfg.AIEnabled {
		prov := ai.NewProvider(ai.ProviderConfig{
			Provider:       cfg.AIProvider,
			BaseURL:        cfg.AIAPIURL,
			APIKey:         cfg.AIAPIKey,
			Model:          cfg.AIModel,
			EmbeddingModel: cfg.AIEmbeddingModel,
		})
		c.aiProvider = prov
		c.ragSvc = ai.NewRAGService(prov)
		c.extractor = ai.NewExtractorService(prov)
	}

	return c
}

func (c *Consumer) SetAI(provider ai.Provider, rag *ai.RAGService, extractor *ai.ExtractorService) {
	c.aiProvider = provider
	c.ragSvc = rag
	c.extractor = extractor
}

func (c *Consumer) GetRAGService() *ai.RAGService {
	return c.ragSvc
}

func (c *Consumer) GetExtractorService() *ai.ExtractorService {
	return c.extractor
}

func (c *Consumer) GetAIProvider() ai.Provider {
	return c.aiProvider
}

func (c *Consumer) GetClassifier() *classifier.Classifier {
	return c.clf
}

func (c *Consumer) GetWorkflowEngine() *workflow.Engine {
	return c.wfEngine
}

type ConsumeOptions struct {
	Title               string
	Created             *time.Time
	Correspondent       *int
	DocumentType        *int
	StoragePath         *int
	ArchiveSerialNumber *int
	Tags                []int
	Owner               *int
}

type ErrDuplicateDocument struct {
	ExistingID    int
	ExistingTitle string
	Checksum      string
	FileName      string
}

func (e *ErrDuplicateDocument) Error() string {
	return fmt.Sprintf("Not consuming %s: It is a duplicate of %s (#%d)", e.FileName, e.ExistingTitle, e.ExistingID)
}

func (c *Consumer) ConsumeFile(srcPath, originalFileName string, opts *ConsumeOptions) (int, error) {
	return c.ConsumeFileWithContext(context.Background(), srcPath, originalFileName, opts)
}

func (c *Consumer) ConsumeFileWithContext(ctx context.Context, srcPath, originalFileName string, opts *ConsumeOptions) (int, error) {
	if ctx == nil {
		ctx = context.Background()
	}

	// 1. Calculate SHA256 checksum
	checksum, err := CalculateChecksum(srcPath)
	if err != nil {
		return 0, fmt.Errorf("failed to calculate checksum: %w", err)
	}

	// Check if already consumed (SHA-256 Deduplication)
	var existingID int
	var existingTitle string
	err = c.db.QueryRow("SELECT id, title FROM documents WHERE checksum = ?", checksum).Scan(&existingID, &existingTitle)
	if err == nil {
		return existingID, &ErrDuplicateDocument{
			ExistingID:    existingID,
			ExistingTitle: existingTitle,
			Checksum:      checksum,
			FileName:      originalFileName,
		}
	}

	// 2. Detect mime type (including Office formats)
	ext := strings.ToLower(filepath.Ext(originalFileName))
	mimeType := mime.TypeByExtension(ext)
	if mimeType == "" {
		switch ext {
		case ".pdf":
			mimeType = "application/pdf"
		case ".docx":
			mimeType = "application/vnd.openxmlformats-officedocument.wordprocessingml.document"
		case ".xlsx":
			mimeType = "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet"
		case ".pptx":
			mimeType = "application/vnd.openxmlformats-officedocument.presentationml.presentation"
		case ".odt":
			mimeType = "application/vnd.oasis.opendocument.text"
		case ".ods":
			mimeType = "application/vnd.oasis.opendocument.spreadsheet"
		default:
			mimeType = "application/octet-stream"
		}
	}

	// 2.5 Batch Splitting via Barcodes / Patch-Code
	if ext == ".pdf" && c.cfg != nil && c.cfg.EnableBarcodes && c.barcodeScanner != nil {
		slices, err := c.barcodeScanner.SplitPDFByBarcodes(ctx, srcPath, filepath.Dir(srcPath))
		if err == nil && len(slices) > 1 {
			log.Printf("[Consumer] Batch document %q split into %d separate documents via barcode/patch-code", originalFileName, len(slices))
			var firstID int
			for i, sl := range slices {
				sliceOpts := &ConsumeOptions{}
				if opts != nil {
					*sliceOpts = *opts
				}
				if sl.ASN != nil {
					sliceOpts.ArchiveSerialNumber = sl.ASN
				}
				if sl.Title != "" {
					sliceOpts.Title = sl.Title
				}
				for _, tName := range sl.Tags {
					var tagID int
					if err := c.db.QueryRow("SELECT id FROM tags WHERE LOWER(name) = LOWER(?)", tName).Scan(&tagID); err == nil {
						sliceOpts.Tags = append(sliceOpts.Tags, tagID)
					}
				}
				partName := fmt.Sprintf("%s_part%d.pdf", strings.TrimSuffix(originalFileName, ext), i+1)
				if sl.Title != "" {
					partName = sl.Title + ".pdf"
				}
				subID, err := c.ConsumeFileWithContext(ctx, sl.FilePath, partName, sliceOpts)
				if err == nil && firstID == 0 {
					firstID = subID
				}
			}
			return firstID, nil
		}
	}

	// 3. Extract text (supports PDF native, pdftotext, OCR multi-page, and Office OOXML)
	content, _ := ExtractTextWithContext(ctx, srcPath, mimeType)

	// 4. Determine Title
	title := originalFileName
	if opts != nil && opts.Title != "" {
		title = opts.Title
	} else {
		// Clean filename as default title
		title = strings.TrimSuffix(originalFileName, ext)
	}

	// 5. Determine Created date (check user option, then scan document text, fallback to now)
	created := time.Now()
	if opts != nil && opts.Created != nil {
		created = *opts.Created
	} else if detectedDate := ExtractDocumentDate(content); detectedDate != nil {
		created = *detectedDate
	}

	// 6. Matching rules evaluation
	var correspondentID *int
	var documentTypeID *int
	var storagePathID *int
	var archiveSerialNumber *int
	var ownerID *int
	matchedTags := make(map[int]bool)

	if opts != nil {
		correspondentID = opts.Correspondent
		documentTypeID = opts.DocumentType
		storagePathID = opts.StoragePath
		archiveSerialNumber = opts.ArchiveSerialNumber
		ownerID = opts.Owner
		for _, t := range opts.Tags {
			matchedTags[t] = true
		}
	}

	// Barcode inspection on single image documents
	if strings.HasPrefix(mimeType, "image/") && c.cfg != nil && c.cfg.EnableBarcodes && c.barcodeScanner != nil {
		if f, err := os.Open(srcPath); err == nil {
			if img, _, err := image.Decode(f); err == nil {
				bcs, _ := c.barcodeScanner.ScanImage(img, 1)
				for _, b := range bcs {
					if archiveSerialNumber == nil && b.ASN != nil {
						archiveSerialNumber = b.ASN
					}
					if title == strings.TrimSuffix(originalFileName, ext) && b.Title != "" {
						title = b.Title
					}
					for _, tName := range b.Tags {
						var tagID int
						if err := c.db.QueryRow("SELECT id FROM tags WHERE LOWER(name) = LOWER(?)", tName).Scan(&tagID); err == nil {
							matchedTags[tagID] = true
						}
					}
				}
			}
			_ = f.Close()
		}
	}

	// Auto-match tags
	c.matchTags(content, title, matchedTags)

	// Auto-match correspondent if not set
	if correspondentID == nil {
		correspondentID = c.matchCorrespondent(content, title)
	}

	// Auto-match document type if not set
	if documentTypeID == nil {
		documentTypeID = c.matchDocumentType(content, title)
	}

	// Auto-match storage path if not set
	if storagePathID == nil {
		storagePathID = c.matchStoragePath(content, title)
	}

	// Auto-detect ASN via barcode/text
	if archiveSerialNumber == nil {
		archiveSerialNumber = DetectASNFromBarcode(content, "ASN")
	}

	// Machine learning vector classification fallback (Feature #6)
	if c.clf != nil {
		pred := c.clf.Classify(content + " " + title)
		if len(matchedTags) == 0 && len(pred.SuggestedTags) > 0 {
			for _, st := range pred.SuggestedTags {
				matchedTags[st] = true
			}
		}
		if correspondentID == nil && pred.SuggestedCorrespondent != nil {
			correspondentID = pred.SuggestedCorrespondent
		}
		if documentTypeID == nil && pred.SuggestedDocType != nil {
			documentTypeID = pred.SuggestedDocType
		}
		if storagePathID == nil && pred.SuggestedStoragePath != nil {
			storagePathID = pred.SuggestedStoragePath
		}
	}

	// Ensure Inbox tag is applied if no tags matched and an inbox tag exists
	var inboxTagID int
	if err := c.db.QueryRow("SELECT id FROM tags WHERE is_inbox_tag = 1 LIMIT 1").Scan(&inboxTagID); err == nil {
		matchedTags[inboxTagID] = true
	}

	// Detect accurate page count (Feature #3)
	pageCount := DetectPageCount(srcPath, mimeType)

	// Format storage path template if storage path is set
	var archiveFileName *string
	if storagePathID != nil {
		var pathTmpl string
		_ = c.db.QueryRow("SELECT path FROM storage_paths WHERE id = ?", *storagePathID).Scan(&pathTmpl)
		if pathTmpl != "" {
			var corrName, docTypeName string
			if correspondentID != nil {
				_ = c.db.QueryRow("SELECT name FROM correspondents WHERE id = ?", *correspondentID).Scan(&corrName)
			}
			if documentTypeID != nil {
				_ = c.db.QueryRow("SELECT name FROM document_types WHERE id = ?", *documentTypeID).Scan(&docTypeName)
			}
			formatted := FormatStoragePath(pathTmpl, title, corrName, docTypeName, created, time.Now(), archiveSerialNumber)
			if formatted != "" {
				ext := filepath.Ext(originalFileName)
				if ext == "" {
					ext = ".pdf"
				}
				fn := formatted + ext
				archiveFileName = &fn
			}
		}
	}

	// 7. Atomic Transactional Insert with Zstandard compression
	compressedContent := compress.CompressText(content)
	tx, err := c.db.Begin()
	if err != nil {
		return 0, fmt.Errorf("failed to begin atomic database transaction: %w", err)
	}
	defer tx.Rollback()

	res, err := tx.Exec(`
		INSERT INTO documents (
			title, content, correspondent_id, document_type_id, storage_path_id,
			created, modified, added, original_filename, archive_filename, checksum, mime_type, page_count, owner_id, archive_serial_number
		) VALUES (?, ?, ?, ?, ?, ?, CURRENT_TIMESTAMP, CURRENT_TIMESTAMP, ?, ?, ?, ?, ?, ?, ?)
	`, title, compressedContent, correspondentID, documentTypeID, storagePathID, created, originalFileName, archiveFileName, checksum, mimeType, pageCount, ownerID, archiveSerialNumber)
	if err != nil {
		return 0, fmt.Errorf("failed to insert document: %w", err)
	}

	docID64, _ := res.LastInsertId()
	docID := int(docID64)

	// Index full uncompressed text in SQLite FTS5 within same transaction
	if _, err := tx.Exec("INSERT OR REPLACE INTO documents_fts (rowid, title, content) VALUES (?, ?, ?)", docID, title, content); err != nil {
		return 0, fmt.Errorf("failed to index in FTS5: %w", err)
	}

	// 8. Associate tags within same transaction
	for tagID := range matchedTags {
		if _, err := tx.Exec("INSERT OR IGNORE INTO document_tags (document_id, tag_id) VALUES (?, ?)", docID, tagID); err != nil {
			return 0, fmt.Errorf("failed to associate tag: %w", err)
		}
	}

	// 9. Store original file ATOMICALLY with fsync staging and optional AES-256-GCM encryption at rest
	destFileName := fmt.Sprintf("%07d%s", docID, ext)
	destPath := filepath.Join(c.cfg.MediaDir, "documents", "originals", destFileName)

	var writeErr error
	if c.cfg.EncryptionAtRest {
		writeErr = crypto.EncryptFileStream(srcPath, destPath, c.cfg.EncryptionKey)
	} else {
		writeErr = crypto.AtomicCopy(srcPath, destPath)
	}
	if writeErr != nil {
		return 0, fmt.Errorf("failed to store document file atomically on disk: %w", writeErr)
	}

	// Commit database transaction ONLY AFTER file is safely and atomically flushed to physical disk!
	if err := tx.Commit(); err != nil {
		_ = os.Remove(destPath)
		return 0, fmt.Errorf("failed to commit document transaction: %w", err)
	}

	// 8b. Execute Native Workflows (Feature #10)
	docObj := &models.Document{
		ID:               docID,
		Title:            title,
		Content:          content,
		OriginalFileName: originalFileName,
		Correspondent:    correspondentID,
		DocumentType:     documentTypeID,
		StoragePath:      storagePathID,
		Owner:            ownerID,
		PageCount:        pageCount,
		Created:          created,
		CreatedDate:      created.Format("2006-01-02"),
		MimeType:         mimeType,
	}
	for tagID := range matchedTags {
		docObj.Tags = append(docObj.Tags, tagID)
	}
	if c.wfEngine != nil {
		_ = c.wfEngine.ExecuteWorkflows(docObj, workflow.TriggerDocumentAdded, workflow.SourceConsumeFolder)
	}

	// Asynchronously update vector classifier model with timeout and error handling
	if c.clf != nil {
		go func() {
			if err := c.clf.Train(); err != nil {
				log.Printf("[WARN] Classifier background training failed: %v", err)
			}
		}()
	}

	// Asynchronously execute AI Embeddings & Metadata Extraction (Features 1.A, 1.B, 1.C)
	if c.aiProvider != nil && c.cfg.AIEnabled {
		go func(id int, docTitle, docContent string) {
			ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
			defer cancel()

			// 1. Generate & store embeddings for semantic vector search (1. C)
			embs, err := c.aiProvider.Embed(ctx, []string{docTitle + " " + docContent})
			if err == nil && len(embs) > 0 {
				if embJSON, err := ai.EncodeEmbedding(embs[0]); err == nil {
					if _, err := c.db.Exec(`
						INSERT OR REPLACE INTO document_embeddings (document_id, embedding_json, model, updated_at)
						VALUES (?, ?, ?, CURRENT_TIMESTAMP)
					`, id, embJSON, c.cfg.AIEmbeddingModel); err != nil {
						log.Printf("[ERROR] Failed saving embeddings for doc %d: %v", id, err)
					}
				}
			}

			// 2. Extract structured metadata (1. B)
			if c.extractor != nil && c.cfg.AIExtractOnConsume {
				meta, err := c.extractor.ExtractMetadata(ctx, docTitle, docContent)
				if err == nil && meta != nil {
					metaJSON, err := json.Marshal(meta)
					if err == nil {
						if _, err := c.db.Exec("UPDATE documents SET extracted_metadata_json = ? WHERE id = ?", string(metaJSON), id); err != nil {
							log.Printf("[ERROR] Failed updating extracted metadata for doc %d: %v", id, err)
						}
					}
				}
			}
		}(docID, title, content)
	}

	// 10. Attempt to generate searchable PDF/A archive version or convert Office to PDF (Features #1 & #3)
	// Always read from plaintext srcPath (destPath may already be encrypted at rest!).
	archivePath := filepath.Join(c.cfg.MediaDir, "documents", "archive", fmt.Sprintf("%07d.pdf", docID))
	_ = os.MkdirAll(filepath.Dir(archivePath), 0755)
	archiveGenerated := false

	if strings.Contains(mimeType, "pdf") {
		archiveFileName := fmt.Sprintf("%07d.pdf", docID)
		if GenerateArchivePDFWithContext(ctx, srcPath, archivePath) {
			if _, err := c.db.Exec("UPDATE documents SET archive_filename = ? WHERE id = ?", archiveFileName, docID); err != nil {
				log.Printf("[ERROR] Failed updating archive_filename for doc %d: %v", docID, err)
			}
			archiveGenerated = true
		}
	} else if IsOfficeDocument(srcPath, mimeType) {
		archiveFileName := fmt.Sprintf("%07d.pdf", docID)
		if ConvertOfficeToPDF(srcPath, archivePath) {
			if _, err := c.db.Exec("UPDATE documents SET archive_filename = ? WHERE id = ?", archiveFileName, docID); err != nil {
				log.Printf("[ERROR] Failed updating archive_filename for doc %d: %v", docID, err)
			}
			archiveGenerated = true
		}
	}

	// 11. Generate and store thumbnail (always from plaintext archive/srcPath)
	thumbFileName := fmt.Sprintf("%07d.png", docID)
	thumbPath := filepath.Join(c.cfg.MediaDir, "documents", "thumbnails", thumbFileName)
	_ = os.MkdirAll(filepath.Dir(thumbPath), 0755)
	if archiveGenerated {
		_ = GenerateThumbnail(archivePath, thumbPath, "application/pdf")
	} else {
		_ = GenerateThumbnail(srcPath, thumbPath, mimeType)
	}

	// If encryption at rest is enabled, encrypt the newly generated archive PDF as well.
	if archiveGenerated && c.cfg.EncryptionAtRest {
		tmpEnc := archivePath + ".enc.tmp"
		if err := crypto.EncryptFileStream(archivePath, tmpEnc, c.cfg.EncryptionKey); err == nil {
			if err := os.Rename(tmpEnc, archivePath); err != nil {
				_ = os.Remove(tmpEnc)
				log.Printf("[ERROR] Failed replacing archive with encrypted version for doc %d: %v", docID, err)
			}
		} else {
			_ = os.Remove(tmpEnc)
			log.Printf("[ERROR] Failed encrypting archive PDF for doc %d: %v", docID, err)
		}
	}

	// Compute perceptual hash (dHash) for visual duplicate detection
	if dHash, err := CalculateImageDHashFromFile(thumbPath); err == nil && dHash != "" {
		_, _ = c.db.Exec("UPDATE documents SET phash = ? WHERE id = ?", dHash, docID)
	}

	return docID, nil
}

func (c *Consumer) matchTags(content, title string, matchedTags map[int]bool) {
	rows, err := c.db.Query("SELECT id, name, match, matching_algorithm, is_insensitive FROM tags WHERE match != ''")
	if err != nil {
		return
	}
	defer rows.Close()

	for rows.Next() {
		var id, algo int
		var name, match string
		var insensitive bool
		if err := rows.Scan(&id, &name, &match, &algo, &insensitive); err == nil {
			if matchesRule(content, title, match, algo, insensitive) {
				matchedTags[id] = true
			}
		}
	}
	if err := rows.Err(); err != nil {
		log.Printf("[WARN] matchRules tags cursor error: %v", err)
	}
}

func (c *Consumer) matchCorrespondent(content, title string) *int {
	rows, err := c.db.Query("SELECT id, match, matching_algorithm, is_insensitive FROM correspondents WHERE match != ''")
	if err != nil {
		return nil
	}
	defer rows.Close()

	for rows.Next() {
		var id, algo int
		var match string
		var insensitive bool
		if err := rows.Scan(&id, &match, &algo, &insensitive); err == nil {
			if matchesRule(content, title, match, algo, insensitive) {
				return &id
			}
		}
	}
	if err := rows.Err(); err != nil {
		log.Printf("[WARN] matchCorrespondent cursor error: %v", err)
	}
	return nil
}

func (c *Consumer) matchDocumentType(content, title string) *int {
	rows, err := c.db.Query("SELECT id, match, matching_algorithm, is_insensitive FROM document_types WHERE match != ''")
	if err != nil {
		return nil
	}
	defer rows.Close()

	for rows.Next() {
		var id, algo int
		var match string
		var insensitive bool
		if err := rows.Scan(&id, &match, &algo, &insensitive); err == nil {
			if matchesRule(content, title, match, algo, insensitive) {
				return &id
			}
		}
	}
	if err := rows.Err(); err != nil {
		log.Printf("[WARN] matchDocumentType cursor error: %v", err)
	}
	return nil
}

func (c *Consumer) matchStoragePath(content, title string) *int {
	rows, err := c.db.Query("SELECT id, match, matching_algorithm, is_insensitive FROM storage_paths WHERE match != ''")
	if err != nil {
		return nil
	}
	defer rows.Close()

	for rows.Next() {
		var id, algo int
		var match string
		var insensitive bool
		if err := rows.Scan(&id, &match, &algo, &insensitive); err == nil {
			if matchesRule(content, title, match, algo, insensitive) {
				return &id
			}
		}
	}
	if err := rows.Err(); err != nil {
		log.Printf("[WARN] matchStoragePath cursor error: %v", err)
	}
	return nil
}

func MatchesRule(content, title, match string, algo int, insensitive bool) bool {
	return workflow.MatchesRule(content, title, match, algo, insensitive)
}

func matchesRule(content, title, match string, algo int, insensitive bool) bool {
	return workflow.MatchesRule(content, title, match, algo, insensitive)
}

func CalculateChecksum(path string) (string, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer f.Close()

	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return "", err
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}

func copyFile(src, dst string) error {
	return crypto.AtomicCopy(src, dst)
}

// ConsumeFileWithFallback consumes a file and handles duplicate / failure preservation in consume directory (with background context)
func (c *Consumer) ConsumeFileWithFallback(filePath, fileName, consumeDir string) (int, error) {
	return c.ConsumeFileWithFallbackContext(context.Background(), filePath, fileName, consumeDir)
}

// ConsumeFileWithFallbackContext consumes a file honoring context cancellation
func (c *Consumer) ConsumeFileWithFallbackContext(ctx context.Context, filePath, fileName, consumeDir string) (int, error) {
	docID, err := c.ConsumeFileWithContext(ctx, filePath, fileName, nil)
	if err != nil {
		var dupErr *ErrDuplicateDocument
		if errors.As(err, &dupErr) {
			if consumeDir != "" && os.Getenv("PAPERLESS_CONSUMER_DELETE_DUPLICATES") != "true" {
				dupDir := filepath.Join(consumeDir, ".duplicates")
				_ = os.MkdirAll(dupDir, 0755)
				_ = copyFile(filePath, filepath.Join(dupDir, fileName))
			}
			return docID, err
		}
		if consumeDir != "" {
			failedDir := filepath.Join(consumeDir, ".failed")
			_ = os.MkdirAll(failedDir, 0755)
			_ = copyFile(filePath, filepath.Join(failedDir, fileName))
		}
		return 0, err
	}
	return docID, nil
}
