// Package setupfile adds join details (Hub address and a one-time code) to the
// end of a Windows rouse.exe, making a double-click setup file. Windows ignores
// data after the program, so the file still runs; at start Rouse reads its own
// tail to find out it is a setup file and what to join.
//
// Layout: <program bytes> <JSON> <8-byte little-endian JSON length> "ROUSESET"
package setupfile

import (
	"encoding/binary"
	"encoding/json"
	"errors"
	"io"
	"os"
)

const magic = "ROUSESET"

// maxJSON bounds the details so a damaged file can't make us read much.
const maxJSON = 4096

// Details are what a setup file carries.
type Details struct {
	Hub  string `json:"hub"`
	Code string `json:"code"`
	// HubName is shown to the person installing ("Joining DESKTOP-ABC").
	HubName string `json:"hubName,omitempty"`
}

// ErrNone means the file has no setup details (an ordinary rouse.exe).
var ErrNone = errors.New("not a setup file")

// Write copies prog to w and appends d.
func Write(w io.Writer, prog io.Reader, d Details) error {
	if d.Hub == "" || d.Code == "" {
		return errors.New("setup file needs a hub and a code")
	}
	j, err := json.Marshal(d)
	if err != nil {
		return err
	}
	if len(j) > maxJSON {
		return errors.New("setup details too long")
	}
	if _, err := io.Copy(w, prog); err != nil {
		return err
	}
	var n [8]byte
	binary.LittleEndian.PutUint64(n[:], uint64(len(j)))
	for _, b := range [][]byte{j, n[:], []byte(magic)} {
		if _, err := w.Write(b); err != nil {
			return err
		}
	}
	return nil
}

// Read returns the details in the file at path and the size of the program
// part (everything before the details). ErrNone if there are none.
func Read(path string) (Details, int64, error) {
	var d Details
	f, err := os.Open(path)
	if err != nil {
		return d, 0, err
	}
	defer f.Close()
	st, err := f.Stat()
	if err != nil {
		return d, 0, err
	}
	size := st.Size()
	if size < 16 {
		return d, size, ErrNone
	}
	var tail [16]byte
	if _, err := f.ReadAt(tail[:], size-16); err != nil {
		return d, size, err
	}
	if string(tail[8:]) != magic {
		return d, size, ErrNone
	}
	n := binary.LittleEndian.Uint64(tail[:8])
	if n == 0 || n > maxJSON || int64(n) > size-16 {
		return d, size, errors.New("setup details are damaged")
	}
	prog := size - 16 - int64(n)
	j := make([]byte, n)
	if _, err := f.ReadAt(j, prog); err != nil {
		return d, size, err
	}
	if err := json.Unmarshal(j, &d); err != nil || d.Hub == "" || d.Code == "" {
		return Details{}, size, errors.New("setup details are damaged")
	}
	return d, prog, nil
}
