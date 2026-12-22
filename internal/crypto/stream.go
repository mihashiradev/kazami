package crypto

import (
	"bytes"
	"crypto/aes"
	"crypto/cipher"
	"crypto/hkdf"
	"crypto/rand"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
)

// Files of backups are encrypted in chunks, so that they never have to fit into memory:
//
//	"KZB1" | id of the master key (4) | salt (16) | chunks of 1 MB, each with a tag of 16 bytes
//
// Every file has its own key made of the salt, so the number of a chunk is its nonce. The last
// chunk is always shorter than 1 MB, maybe empty: a file that was cut at a border is noticed.
const (
	fileMagic  = "KZB1"
	fileSalt   = 16
	headerSize = len(fileMagic) + 4 + fileSalt
	chunkSize  = 1 << 20
	tagSize    = 16
)

// Errors of backup files.
var (
	ErrNotBackup = errors.New("this is not a file of a Kazami backup")
	ErrOtherKey  = errors.New("the backup was made with another KAZAMI_SECRET_KEY")
	ErrDamaged   = errors.New("the file of the backup is damaged")
)

// String is the id as it appears in the names of backup files.
func (id KeyID) String() string { return fmt.Sprintf("%08x", uint32(id)) } //nolint:gosec // it is made of 32 bits

// NewHubID makes a name for a hub: several hubs may keep their backups in one place.
func NewHubID() string {
	b := make([]byte, 8)
	_, _ = rand.Read(b) // never fails
	return hex.EncodeToString(b)
}

// PartName hides the hash of a file: the owner of the storage must not learn what is inside.
func (k *Keys) PartName(sha [sha256.Size]byte) string {
	return hex.EncodeToString(sum(k.backup, "part/"+string(sha[:])))
}

// SealedSize is the size of an encrypted file.
func SealedSize(plain int64) int64 {
	return int64(headerSize) + plain + (plain/chunkSize+1)*tagSize
}

func (k *Keys) fileKey(salt []byte) (cipher.AEAD, error) {
	key, err := hkdf.Key(sha256.New, k.backup, salt, "file", keySize)
	if err != nil {
		return nil, err
	}
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}
	return cipher.NewGCM(block)
}

// SealFile encrypts a file of a backup. The name is a part of the seal: a file put in the place of
// another one does not open.
func (k *Keys) SealFile(name string, src io.Reader) (io.Reader, error) {
	head := make([]byte, 0, headerSize)
	head = append(head, fileMagic...)
	head = binary.BigEndian.AppendUint32(head, uint32(k.id)) //nolint:gosec // it is made of 32 bits
	salt := make([]byte, fileSalt)
	_, _ = rand.Read(salt) // never fails
	head = append(head, salt...)
	aead, err := k.fileKey(salt)
	if err != nil {
		return nil, err
	}
	return io.MultiReader(bytes.NewReader(head), &chunked{src: src, size: chunkSize, buf: make([]byte, chunkSize, chunkSize+tagSize), step: func(nonce, b []byte) ([]byte, error) {
		return aead.Seal(b[:0], nonce, b, []byte(name)), nil
	}}), nil
}

// OpenFile decrypts a file of a backup. Its reader returns ErrDamaged for changed or cut contents.
func (k *Keys) OpenFile(name string, src io.Reader) (io.Reader, error) {
	head := make([]byte, headerSize)
	if _, err := io.ReadFull(src, head); err != nil {
		if errors.Is(err, io.EOF) || errors.Is(err, io.ErrUnexpectedEOF) {
			return nil, ErrNotBackup
		}
		return nil, err
	}
	if string(head[:len(fileMagic)]) != fileMagic {
		return nil, ErrNotBackup
	}
	if KeyID(binary.BigEndian.Uint32(head[len(fileMagic):])) != k.id {
		return nil, ErrOtherKey
	}
	aead, err := k.fileKey(head[headerSize-fileSalt:])
	if err != nil {
		return nil, err
	}
	return &chunked{src: src, size: chunkSize + tagSize, buf: make([]byte, chunkSize+tagSize), step: func(nonce, b []byte) ([]byte, error) {
		out, err := aead.Open(b[:0], nonce, b, []byte(name))
		if err != nil {
			return nil, ErrDamaged
		}
		return out, nil
	}}, nil
}

// chunked turns chunks of one size into chunks of another.
type chunked struct {
	src   io.Reader
	size  int
	buf   []byte
	step  func(nonce, chunk []byte) ([]byte, error)
	count uint64
	rest  []byte
	last  bool
	err   error
}

func (c *chunked) Read(p []byte) (int, error) {
	for len(c.rest) == 0 {
		if c.err != nil {
			return 0, c.err
		}
		if c.last {
			return 0, io.EOF
		}
		n, err := io.ReadFull(c.src, c.buf[:c.size])
		switch {
		case errors.Is(err, io.EOF) || errors.Is(err, io.ErrUnexpectedEOF):
			c.last = true
		case err != nil:
			c.err = err
			continue
		}
		nonce := binary.BigEndian.AppendUint64(make([]byte, 4, 12), c.count)
		c.count++
		c.rest, c.err = c.step(nonce, c.buf[:n])
	}
	n := copy(p, c.rest)
	c.rest = c.rest[n:]
	return n, nil
}
