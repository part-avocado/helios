package main

import (
	"encoding/binary"
	"errors"
	"os"
	"regexp"
	"strings"
)

// Zed keeps its own agent's threads in threads.db, a SQLite file, with each
// thread's project folders in a column. helios needs only those folders, so
// rather than bring in a SQLite library it reads the one index that holds
// them, threads_list_metadata, which Zed keeps so that listing threads never
// touches their text. Nothing else in the file is read: not a thread's
// title, and not the table with its messages.
//
// The file format is https://www.sqlite.org/fileformat2.html. Zed opens
// this database without a write-ahead log, so the file is whole between
// writes; a read that a write changed under it is tried again.

const zedThreadsIndex = "threads_list_metadata"

var errNotSQLite = errors.New("not a SQLite database helios can read")

// zedThreadFolders returns the first project folder of each of Zed's own
// agent's threads, by thread ID, from the threads.db at path.
func zedThreadFolders(path string) (map[string]string, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	var out map[string]string
	for range 3 {
		var before, after uint32
		if out, before, err = readThreadFolders(f); err != nil {
			return nil, err
		}
		// The change counter moves with every write to the file.
		var head [28]byte
		if _, err := f.ReadAt(head[:], 0); err != nil {
			return nil, err
		}
		if after = binary.BigEndian.Uint32(head[24:]); after == before {
			break
		}
	}
	return out, nil
}

func readThreadFolders(f *os.File) (out map[string]string, counter uint32, err error) {
	// A page that changes mid-read may hold anything; none of it may crash helios.
	defer func() {
		if recover() != nil {
			out, err = nil, errNotSQLite
		}
	}()
	db, err := openSQLite(f)
	if err != nil {
		return nil, 0, err
	}
	root, columns := 0, []string(nil)
	// sqlite_schema's rows are type, name, tbl_name, rootpage, sql.
	db.walk(1, func(row []any) {
		if len(row) < 5 || row[0] != "index" || row[1] != zedThreadsIndex {
			return
		}
		page, _ := row[3].(int64)
		sql, _ := row[4].(string)
		root, columns = int(page), indexColumns(sql)
	})
	if db.err != nil {
		return nil, 0, db.err
	}
	col := func(name string) int {
		for i, c := range columns {
			if c == name {
				return i
			}
		}
		return -1
	}
	id, paths, order := col("id"), col("folder_paths"), col("folder_paths_order")
	out = map[string]string{}
	if root == 0 || id < 0 || paths < 0 {
		return out, db.counter, nil // a Zed from before the index
	}
	db.walk(root, func(row []any) {
		if len(row) <= max(id, paths, order) {
			return
		}
		thread, _ := row[id].(string)
		list, _ := row[paths].(string)
		first := ""
		if order >= 0 {
			first, _ = row[order].(string)
		}
		if folder := firstFolder(list, first); thread != "" && folder != "" {
			out[thread] = folder
		}
	})
	return out, db.counter, db.err
}

var indexColumnList = regexp.MustCompile(`\(([^()]*)\)\s*$`)

// indexColumns returns the columns a CREATE INDEX statement names, in order.
func indexColumns(sql string) []string {
	m := indexColumnList.FindStringSubmatch(strings.TrimSpace(sql))
	if m == nil {
		return nil
	}
	var out []string
	for _, c := range strings.Split(m[1], ",") {
		out = append(out, strings.Trim(strings.TrimSpace(c), "\"`[]"))
	}
	return out
}

// firstFolder is the folder a person put first in a Zed window: paths holds
// the window's folders sorted, a line each, and order says where each
// belongs, as in "1,0".
func firstFolder(paths, order string) string {
	list := strings.Split(paths, "\n")
	for i, at := range strings.Split(order, ",") {
		if strings.TrimSpace(at) == "0" && i < len(list) {
			return list[i]
		}
	}
	return list[0]
}

// sqliteFile reads the b-trees of a SQLite file.
type sqliteFile struct {
	f        *os.File
	pageSize int
	usable   int // of each page, less the bytes an extension reserves at its end
	counter  uint32
	err      error
	pages    int // read so far, to stop at a file that loops
}

func openSQLite(f *os.File) (*sqliteFile, error) {
	var head [100]byte
	if _, err := f.ReadAt(head[:], 0); err != nil || string(head[:16]) != "SQLite format 3\x00" {
		return nil, errNotSQLite
	}
	size := int(binary.BigEndian.Uint16(head[16:]))
	if size == 1 {
		size = 65536
	}
	// Text must be UTF-8, which is all SQLite writes unless asked otherwise.
	if enc := binary.BigEndian.Uint32(head[56:]); size < 512 || enc > 1 {
		return nil, errNotSQLite
	}
	return &sqliteFile{f: f, pageSize: size, usable: size - int(head[20]), counter: binary.BigEndian.Uint32(head[24:])}, nil
}

// maxSQLitePages bounds one read of the file: far more than the index of
// any real threads.db, and few enough to finish at once on a broken one.
const maxSQLitePages = 1 << 16

func (db *sqliteFile) page(n int) []byte {
	if db.pages++; n < 1 || db.pages > maxSQLitePages {
		db.err = errNotSQLite
		return nil
	}
	b := make([]byte, db.pageSize)
	if _, err := db.f.ReadAt(b, int64(n-1)*int64(db.pageSize)); err != nil {
		db.err = errNotSQLite
		return nil
	}
	return b
}

// walk calls row with each row of the table or index whose b-tree starts at
// page n. An index's rows end with the row ID of the table row they index.
func (db *sqliteFile) walk(n int, row func([]any)) {
	b := db.page(n)
	if b == nil {
		return
	}
	h := b
	if n == 1 {
		h = b[100:] // the file's header comes first on page 1
	}
	kind, cells := h[0], int(binary.BigEndian.Uint16(h[3:]))
	interior := kind == 2 || kind == 5
	pointers := h[8:]
	if interior {
		pointers = h[12:]
	}
	for i := range cells {
		c := b[binary.BigEndian.Uint16(pointers[2*i:]):]
		if interior {
			db.walk(int(binary.BigEndian.Uint32(c)), row)
			c = c[4:]
		}
		switch kind {
		case 2, 10: // an index's cell is one of its rows, even on an interior page
			size, used := varint(c)
			row(decodeRecord(db.payload(c[used:], int(size), db.maxLocal(false))))
		case 13: // a table's leaf: size, row ID, row
			size, used := varint(c)
			_, more := varint(c[used:])
			row(decodeRecord(db.payload(c[used+more:], int(size), db.maxLocal(true))))
		}
		if db.err != nil {
			return
		}
	}
	if interior {
		db.walk(int(binary.BigEndian.Uint32(h[8:])), row)
	}
}

// maxLocal is the most of a row that a page holds itself.
func (db *sqliteFile) maxLocal(tableLeaf bool) int {
	if tableLeaf {
		return db.usable - 35
	}
	return (db.usable-12)*64/255 - 23
}

// payload returns a row's size bytes: the part in its cell, c, and the rest
// from the chain of overflow pages the cell points to.
func (db *sqliteFile) payload(c []byte, size, maxLocal int) []byte {
	local := size
	if size > maxLocal {
		minLocal := (db.usable-12)*32/255 - 23
		if local = minLocal + (size-minLocal)%(db.usable-4); local > maxLocal {
			local = minLocal
		}
	}
	out := append(make([]byte, 0, size), c[:local]...)
	next := 0
	if local < size {
		next = int(binary.BigEndian.Uint32(c[local:]))
	}
	for len(out) < size && next != 0 {
		p := db.page(next)
		if p == nil {
			return nil
		}
		next = int(binary.BigEndian.Uint32(p))
		out = append(out, p[4:min(db.usable, 4+size-len(out))]...)
	}
	return out
}

// decodeRecord returns a row's values: nil, int64, float64 (never read here,
// so left as nil), string, or []byte.
func decodeRecord(b []byte) []any {
	if len(b) == 0 {
		return nil
	}
	headSize, used := varint(b)
	head, body := b[used:headSize], b[headSize:]
	var out []any
	for len(head) > 0 {
		t, used := varint(head)
		head = head[used:]
		size := 0
		switch {
		case t >= 1 && t <= 4:
			size = int(t)
		case t == 5:
			size = 6
		case t == 6 || t == 7:
			size = 8
		case t >= 12:
			size = int(t-12) / 2
		}
		v := body[:size]
		body = body[size:]
		switch {
		case t == 0 || t == 7:
			out = append(out, nil)
		case t == 8 || t == 9:
			out = append(out, int64(t-8))
		case t <= 6:
			n := int64(int8(v[0])) // big-endian, two's complement
			for _, x := range v[1:] {
				n = n<<8 | int64(x)
			}
			out = append(out, n)
		case t%2 == 1:
			out = append(out, string(v))
		default:
			out = append(out, v)
		}
	}
	return out
}

// varint reads SQLite's variable-length integer: 7 bits a byte, most
// significant first, with all 8 bits of a ninth byte.
func varint(b []byte) (v int64, used int) {
	for i := 0; i < 8; i++ {
		v = v<<7 | int64(b[i]&0x7f)
		if b[i] < 0x80 {
			return v, i + 1
		}
	}
	return v<<8 | int64(b[8]), 9
}
