package crypto

import (
	"bytes"
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"os"
	"strings"
)

const streamChunkSize = 64 * 1024

var (
	MagicHeader       = []byte("PPLX:ENC:1\n")
	MagicHeaderV2     = []byte("PPLX:ENC:2\n")
	VaultMagicHeader  = []byte("PPLX:VAULT:1\n")
	ErrInvalidHeader  = errors.New("file is not encrypted or header is invalid")
	ErrDecryptionFail = errors.New("decryption failed: incorrect key or corrupted file")
)

// DeriveKey derives a consistent 32-byte AES-256 key from any secret string using SHA-256
func DeriveKey(secret string) []byte {
	h := sha256.Sum256([]byte(secret))
	return h[:]
}

// IsEncryptedFile checks if the file begins with the Paperless encryption magic header (v1 or v2)
func IsEncryptedFile(path string) (bool, error) {
	f, err := os.Open(path)
	if err != nil {
		return false, err
	}
	defer f.Close()

	header := make([]byte, len(MagicHeader))
	n, err := io.ReadFull(f, header)
	if err != nil && err != io.ErrUnexpectedEOF && err != io.EOF {
		return false, err
	}
	if n < len(MagicHeader) {
		return false, nil
	}
	return bytes.Equal(header, MagicHeader) || bytes.Equal(header, MagicHeaderV2), nil
}

// EncryptFile encrypts src to dst using AES-256-GCM atomically
func EncryptFile(src, dst, secret string) error {
	inData, err := os.ReadFile(src)
	if err != nil {
		return fmt.Errorf("failed to read source file for encryption: %w", err)
	}

	key := DeriveKey(secret)
	block, err := aes.NewCipher(key)
	if err != nil {
		return err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return err
	}

	nonce := make([]byte, gcm.NonceSize())
	if _, err := io.ReadFull(rand.Reader, nonce); err != nil {
		return err
	}

	// Encrypt with nonce as prefix
	ciphertext := gcm.Seal(nil, nonce, inData, nil)

	var buf bytes.Buffer
	buf.Write(MagicHeader)
	buf.Write(nonce)
	buf.Write(ciphertext)

	return AtomicWrite(dst, &buf)
}

// DecryptFile decrypts src to dst using AES-256-GCM atomically
func DecryptFile(src, dst, secret string) error {
	inData, err := os.ReadFile(src)
	if err != nil {
		return err
	}

	headerLen := len(MagicHeader)
	if len(inData) < headerLen || !bytes.Equal(inData[:headerLen], MagicHeader) {
		return ErrInvalidHeader
	}

	key := DeriveKey(secret)
	block, err := aes.NewCipher(key)
	if err != nil {
		return err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return err
	}

	nonceSize := gcm.NonceSize()
	if len(inData) < headerLen+nonceSize {
		return ErrInvalidHeader
	}

	nonce := inData[headerLen : headerLen+nonceSize]
	ciphertext := inData[headerLen+nonceSize:]

	plaintext, err := gcm.Open(nil, nonce, ciphertext, nil)
	if err != nil {
		return ErrDecryptionFail
	}

	return AtomicWrite(dst, bytes.NewReader(plaintext))
}

// OpenDecryptedStream returns an io.ReadCloser for the file.
// Supports v2 chunked streaming AEAD (constant memory) and v1 single-block AEAD.
// If not encrypted, it returns a normal os.File reader.
func OpenDecryptedStream(path, secret string) (io.ReadCloser, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}

	header := make([]byte, len(MagicHeader))
	n, err := io.ReadFull(f, header)
	if err != nil && err != io.ErrUnexpectedEOF && err != io.EOF {
		_ = f.Close()
		return nil, err
	}

	if n == len(MagicHeaderV2) && bytes.Equal(header, MagicHeaderV2) {
		key := DeriveKey(secret)
		block, err := aes.NewCipher(key)
		if err != nil {
			_ = f.Close()
			return nil, err
		}
		gcm, err := cipher.NewGCM(block)
		if err != nil {
			_ = f.Close()
			return nil, err
		}
		return &chunkedDecryptReader{
			f:   f,
			gcm: gcm,
		}, nil
	}

	if n < len(MagicHeader) || !bytes.Equal(header, MagicHeader) {
		if _, seekErr := f.Seek(0, io.SeekStart); seekErr != nil {
			_ = f.Close()
			return os.Open(path)
		}
		return f, nil
	}
	_ = f.Close()

	inData, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}

	key := DeriveKey(secret)
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return nil, err
	}

	headerLen := len(MagicHeader)
	nonceSize := gcm.NonceSize()
	if len(inData) < headerLen+nonceSize {
		return nil, ErrInvalidHeader
	}

	nonce := inData[headerLen : headerLen+nonceSize]
	ciphertext := inData[headerLen+nonceSize:]

	plaintext, err := gcm.Open(nil, nonce, ciphertext, nil)
	if err != nil {
		return nil, ErrDecryptionFail
	}

	return io.NopCloser(bytes.NewReader(plaintext)), nil
}

// EncryptFileStream encrypts src to dst in 64KB AEAD chunks (PPLX:ENC:2) with constant memory usage.
func EncryptFileStream(src, dst, secret string) error {
	inFile, err := os.Open(src)
	if err != nil {
		return fmt.Errorf("failed to open source file for streaming encryption: %w", err)
	}
	defer inFile.Close()

	key := DeriveKey(secret)
	block, err := aes.NewCipher(key)
	if err != nil {
		return err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return err
	}

	pr, pw := io.Pipe()
	errCh := make(chan error, 1)

	go func() {
		defer pw.Close()
		if _, err := pw.Write(MagicHeaderV2); err != nil {
			errCh <- err
			return
		}

		buf := make([]byte, streamChunkSize)
		var chunkIdx uint64
		for {
			n, readErr := io.ReadFull(inFile, buf)
			isFinal := byte(0)
			if readErr == io.EOF || readErr == io.ErrUnexpectedEOF {
				isFinal = 1
			} else if readErr != nil {
				errCh <- readErr
				return
			}

			nonce := make([]byte, gcm.NonceSize())
			if _, err := io.ReadFull(rand.Reader, nonce); err != nil {
				errCh <- err
				return
			}

			var aad [9]byte
			binary.BigEndian.PutUint64(aad[:8], chunkIdx)
			aad[8] = isFinal

			ct := gcm.Seal(nil, nonce, buf[:n], aad[:])
			var frameHdr [5]byte
			binary.BigEndian.PutUint32(frameHdr[:4], uint32(len(ct)))
			frameHdr[4] = isFinal

			if _, err := pw.Write(frameHdr[:]); err != nil {
				errCh <- err
				return
			}
			if _, err := pw.Write(nonce); err != nil {
				errCh <- err
				return
			}
			if _, err := pw.Write(ct); err != nil {
				errCh <- err
				return
			}

			chunkIdx++
			if isFinal == 1 {
				break
			}
		}
		errCh <- nil
	}()

	writeErr := AtomicWrite(dst, pr)
	_ = pr.Close()
	if encErr := <-errCh; encErr != nil {
		return encErr
	}
	return writeErr
}

type chunkedDecryptReader struct {
	f        *os.File
	gcm      cipher.AEAD
	buf      []byte
	offset   int
	chunkIdx uint64
	done     bool
}

func (r *chunkedDecryptReader) Read(p []byte) (int, error) {
	if r.offset < len(r.buf) {
		n := copy(p, r.buf[r.offset:])
		r.offset += n
		return n, nil
	}
	if r.done {
		return 0, io.EOF
	}

	var frameHdr [5]byte
	if _, err := io.ReadFull(r.f, frameHdr[:]); err != nil {
		if err == io.EOF {
			return 0, io.ErrUnexpectedEOF
		}
		return 0, err
	}

	ctLen := binary.BigEndian.Uint32(frameHdr[:4])
	isFinal := frameHdr[4]
	if ctLen > uint32(streamChunkSize+r.gcm.Overhead()+1024) {
		return 0, ErrInvalidHeader
	}

	nonce := make([]byte, r.gcm.NonceSize())
	if _, err := io.ReadFull(r.f, nonce); err != nil {
		return 0, err
	}

	ct := make([]byte, ctLen)
	if _, err := io.ReadFull(r.f, ct); err != nil {
		return 0, err
	}

	var aad [9]byte
	binary.BigEndian.PutUint64(aad[:8], r.chunkIdx)
	aad[8] = isFinal

	plain, err := r.gcm.Open(nil, nonce, ct, aad[:])
	if err != nil {
		return 0, ErrDecryptionFail
	}

	r.chunkIdx++
	if isFinal == 1 {
		r.done = true
	}
	r.buf = plain
	r.offset = 0

	if len(r.buf) == 0 && r.done {
		return 0, io.EOF
	}
	n := copy(p, r.buf)
	r.offset = n
	return n, nil
}

func (r *chunkedDecryptReader) Close() error {
	return r.f.Close()
}

// IsVaultEncryptedFile checks if the file begins with the Paperless vault magic header
func IsVaultEncryptedFile(path string) (bool, error) {
	f, err := os.Open(path)
	if err != nil {
		return false, err
	}
	defer f.Close()

	header := make([]byte, len(VaultMagicHeader))
	n, err := io.ReadFull(f, header)
	if err != nil && err != io.ErrUnexpectedEOF && err != io.EOF {
		return false, err
	}
	if n < len(VaultMagicHeader) {
		return false, nil
	}
	return bytes.Equal(header, VaultMagicHeader), nil
}

// EncryptVaultFile encrypts src to dst using AES-256-GCM with the vault master encryption key (VMEK) atomically
func EncryptVaultFile(src, dst string, vmek []byte) error {
	inData, err := os.ReadFile(src)
	if err != nil {
		return fmt.Errorf("failed to read source file for vault encryption: %w", err)
	}

	block, err := aes.NewCipher(vmek)
	if err != nil {
		return err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return err
	}

	nonce := make([]byte, gcm.NonceSize())
	if _, err := io.ReadFull(rand.Reader, nonce); err != nil {
		return err
	}

	ciphertext := gcm.Seal(nil, nonce, inData, nil)

	var buf bytes.Buffer
	buf.Write(VaultMagicHeader)
	buf.Write(nonce)
	buf.Write(ciphertext)

	return AtomicWrite(dst, &buf)
}

// DecryptVaultFile decrypts src to dst using AES-256-GCM with the vault master encryption key (VMEK) atomically
func DecryptVaultFile(src, dst string, vmek []byte) error {
	inData, err := os.ReadFile(src)
	if err != nil {
		return err
	}

	headerLen := len(VaultMagicHeader)
	if len(inData) < headerLen || !bytes.Equal(inData[:headerLen], VaultMagicHeader) {
		return ErrInvalidHeader
	}

	block, err := aes.NewCipher(vmek)
	if err != nil {
		return err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return err
	}

	nonceSize := gcm.NonceSize()
	if len(inData) < headerLen+nonceSize {
		return ErrInvalidHeader
	}

	nonce := inData[headerLen : headerLen+nonceSize]
	ciphertext := inData[headerLen+nonceSize:]

	plaintext, err := gcm.Open(nil, nonce, ciphertext, nil)
	if err != nil {
		return ErrDecryptionFail
	}

	return AtomicWrite(dst, bytes.NewReader(plaintext))
}

// OpenVaultDecryptedStream returns an io.ReadCloser for a vault-encrypted file.
// If the file is encrypted with VaultMagicHeader, it decrypts it in memory with vmek.
// If not, it opens the normal file.
func OpenVaultDecryptedStream(path string, vmek []byte) (io.ReadCloser, error) {
	encrypted, err := IsVaultEncryptedFile(path)
	if err != nil {
		return nil, err
	}
	if !encrypted {
		return os.Open(path)
	}

	inData, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}

	headerLen := len(VaultMagicHeader)
	block, err := aes.NewCipher(vmek)
	if err != nil {
		return nil, err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return nil, err
	}

	nonceSize := gcm.NonceSize()
	if len(inData) < headerLen+nonceSize {
		return nil, ErrInvalidHeader
	}

	nonce := inData[headerLen : headerLen+nonceSize]
	ciphertext := inData[headerLen+nonceSize:]

	plaintext, err := gcm.Open(nil, nonce, ciphertext, nil)
	if err != nil {
		return nil, ErrDecryptionFail
	}

	return io.NopCloser(bytes.NewReader(plaintext)), nil
}

// EncryptString encrypts a sensitive string (e.g. mail account password) using AES-256-GCM
func EncryptString(plaintext, secret string) (string, error) {
	if plaintext == "" {
		return "", nil
	}
	key := DeriveKey(secret)
	block, err := aes.NewCipher(key)
	if err != nil {
		return "", err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return "", err
	}
	nonce := make([]byte, gcm.NonceSize())
	if _, err := io.ReadFull(rand.Reader, nonce); err != nil {
		return "", err
	}
	ciphertext := gcm.Seal(nonce, nonce, []byte(plaintext), nil)
	return "ENC:" + hex.EncodeToString(ciphertext), nil
}

// DecryptString decrypts an encrypted string produced by EncryptString.
// If the string does not have the "ENC:" prefix, it is returned as-is (backward compatible).
func DecryptString(encoded, secret string) (string, error) {
	if !strings.HasPrefix(encoded, "ENC:") {
		return encoded, nil
	}
	rawHex := strings.TrimPrefix(encoded, "ENC:")
	data, err := hex.DecodeString(rawHex)
	if err != nil {
		return "", fmt.Errorf("invalid hex ciphertext: %w", err)
	}
	key := DeriveKey(secret)
	block, err := aes.NewCipher(key)
	if err != nil {
		return "", err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return "", err
	}
	nonceSize := gcm.NonceSize()
	if len(data) < nonceSize {
		return "", errors.New("ciphertext too short")
	}
	nonce, ciphertext := data[:nonceSize], data[nonceSize:]
	plaintext, err := gcm.Open(nil, nonce, ciphertext, nil)
	if err != nil {
		return "", ErrDecryptionFail
	}
	return string(plaintext), nil
}

