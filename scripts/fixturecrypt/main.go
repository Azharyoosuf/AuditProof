// fixturecrypt is bounded synthetic recovery-test tooling, not a product backup format.
package main

import (
	"bytes"
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"encoding/binary"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
)

const maxPlain = 256 << 20
const magic = "AUDITPROOF-TEST-AEAD-1\n"

func privateRead(path string, limit int64) ([]byte, error) {
	info, err := os.Lstat(path)
	if err != nil || !info.Mode().IsRegular() || info.Mode().Perm() != 0600 || info.Size() > limit {
		return nil, errors.New("private bounded regular file required")
	}
	parent, err := os.Stat(filepath.Dir(path))
	if err != nil || !parent.IsDir() || parent.Mode().Perm() != 0700 {
		return nil, errors.New("private parent required")
	}
	f, err := os.Open(path)
	if err != nil {
		return nil, errors.New("private input unavailable")
	}
	defer f.Close()
	now, err := f.Stat()
	if err != nil || !os.SameFile(info, now) {
		return nil, errors.New("input changed")
	}
	b, err := io.ReadAll(io.LimitReader(f, limit+1))
	if err != nil || int64(len(b)) > limit {
		return nil, errors.New("input limit exceeded")
	}
	return b, nil
}
func writePrivate(path string, b []byte) error {
	parent, err := os.Stat(filepath.Dir(path))
	if err != nil || !parent.IsDir() || parent.Mode().Perm() != 0700 {
		return errors.New("private output parent required")
	}
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
	if err != nil {
		return errors.New("fresh output required")
	}
	ok := false
	defer func() {
		f.Close()
		if !ok {
			os.Remove(path)
		}
	}()
	if _, err = f.Write(b); err != nil {
		return errors.New("output failed")
	}
	if err = f.Sync(); err != nil {
		return errors.New("output sync failed")
	}
	if err = f.Close(); err != nil {
		return errors.New("output close failed")
	}
	ok = true
	return nil
}
func transform(mode string, key, input, metadata []byte) ([]byte, error) {
	if len(key) != 32 || len(metadata) == 0 || len(metadata) > 4096 {
		return nil, errors.New("invalid key or metadata")
	}
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, errors.New("cipher unavailable")
	}
	g, err := cipher.NewGCM(block)
	if err != nil {
		return nil, errors.New("cipher unavailable")
	}
	if mode == "encrypt" {
		if len(input) > maxPlain {
			return nil, errors.New("input limit exceeded")
		}
		header := append([]byte(magic), make([]byte, 4)...)
		binary.BigEndian.PutUint32(header[len(magic):], uint32(len(metadata)))
		header = append(header, metadata...)
		nonce := make([]byte, g.NonceSize())
		if _, err = rand.Read(nonce); err != nil {
			return nil, errors.New("random unavailable")
		}
		result := append(append([]byte{}, header...), nonce...)
		return g.Seal(result, nonce, input, header), nil
	}
	if mode != "decrypt" {
		return nil, errors.New("invalid operation")
	}
	if len(input) < len(magic)+4 || !bytes.Equal(input[:len(magic)], []byte(magic)) {
		return nil, errors.New("invalid authenticated envelope")
	}
	n := int(binary.BigEndian.Uint32(input[len(magic):]))
	h := len(magic) + 4 + n
	if n != len(metadata) || n > 4096 || h+g.NonceSize()+g.Overhead() > len(input) || !bytes.Equal(input[len(magic)+4:h], metadata) {
		return nil, errors.New("invalid authenticated envelope")
	}
	if len(input)-h-g.NonceSize()-g.Overhead() > maxPlain {
		return nil, errors.New("input limit exceeded")
	}
	plain, err := g.Open(nil, input[h:h+g.NonceSize()], input[h+g.NonceSize():], input[:h])
	if err != nil {
		return nil, errors.New("authentication failed")
	}
	return plain, nil
}
func run(args []string) error {
	f := flag.NewFlagSet("fixturecrypt", flag.ContinueOnError)
	f.SetOutput(io.Discard)
	mode := f.String("mode", "", "")
	keyPath := f.String("key", "", "")
	inputPath := f.String("input", "", "")
	output := f.String("output", "", "")
	metadata := f.String("metadata", "", "")
	if f.Parse(args) != nil || f.NArg() != 0 {
		return errors.New("invalid arguments")
	}
	if *mode == "keygen" {
		k := make([]byte, 32)
		if _, e := rand.Read(k); e != nil {
			return errors.New("random unavailable")
		}
		return writePrivate(*keyPath, k)
	}
	key, e := privateRead(*keyPath, 32)
	if e != nil {
		return e
	}
	input, e := privateRead(*inputPath, maxPlain+8192)
	if e != nil {
		return e
	}
	data, e := transform(*mode, key, input, []byte(*metadata))
	if e != nil {
		return e
	}
	return writePrivate(*output, data)
}
func main() {
	if err := run(os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
