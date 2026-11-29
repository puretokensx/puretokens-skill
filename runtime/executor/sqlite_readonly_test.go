package main

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// Pure-Go SQLite 3 + WAL test fixture builder so credential adapter tests need
// neither modernc.org/sqlite nor an external sqlite3 binary on Windows CI.

type sqliteFixtureTable struct {
	name string
	sql  string
	rows [][]any
}

type sqliteFixtureDB struct {
	path   string
	wal    bool
	tables []sqliteFixtureTable
}

func newSQLiteFixtureDB(path string, wal bool) *sqliteFixtureDB {
	return &sqliteFixtureDB{path: path, wal: wal}
}

func (db *sqliteFixtureDB) createTable(name, createSQL string) {
	db.tables = append(db.tables, sqliteFixtureTable{name: name, sql: createSQL})
}

func (db *sqliteFixtureDB) findTable(name string) *sqliteFixtureTable {
	for i := range db.tables {
		if strings.EqualFold(db.tables[i].name, name) {
			return &db.tables[i]
		}
	}
	return nil
}

func (db *sqliteFixtureDB) insertRow(table string, values ...any) error {
	tbl := db.findTable(table)
	if tbl == nil {
		return fmt.Errorf("missing fixture table %s", table)
	}
	tbl.rows = append(tbl.rows, values)
	return db.flush(false)
}

func (db *sqliteFixtureDB) replaceTableRows(table string, rows [][]any, viaWALOnly bool) error {
	tbl := db.findTable(table)
	if tbl == nil {
		return fmt.Errorf("missing fixture table %s", table)
	}
	tbl.rows = rows
	return db.flush(viaWALOnly)
}

func (db *sqliteFixtureDB) flush(viaWALOnly bool) error {
	const pageSize = 4096
	pages := [][]byte{make([]byte, pageSize)} // Page 1 reserved for sqlite_schema

	allocOverflow := func(extra []byte) uint32 {
		var first uint32
		prevIdx := -1
		for len(extra) > 0 {
			chunk := pageSize - 4
			if len(extra) < chunk {
				chunk = len(extra)
			}
			pg := make([]byte, pageSize)
			copy(pg[4:], extra[:chunk])
			extra = extra[chunk:]
			pageNo := uint32(len(pages) + 1)
			pages = append(pages, pg)
			if first == 0 {
				first = pageNo
			}
			if prevIdx >= 0 {
				binary.BigEndian.PutUint32(pages[prevIdx][0:4], pageNo)
			}
			prevIdx = int(pageNo - 1)
		}
		return first
	}

	buildLeafOrTree := func(cells [][]byte) uint32 {
		// Pack cells into one or more leaf pages; if >1 leaf, create an interior root.
		var leafPageNos []uint32
		var leafMaxRowIDs []uint64
		cur := make([]byte, pageSize)
		cur[0] = 0x0d
		contentPos := pageSize
		count := 0
		flushLeaf := func(lastRowID uint64) {
			binary.BigEndian.PutUint16(cur[3:5], uint16(count))
			binary.BigEndian.PutUint16(cur[5:7], uint16(contentPos))
			pageNo := uint32(len(pages) + 1)
			pages = append(pages, cur)
			leafPageNos = append(leafPageNos, pageNo)
			leafMaxRowIDs = append(leafMaxRowIDs, lastRowID)
			cur = make([]byte, pageSize)
			cur[0] = 0x0d
			contentPos = pageSize
			count = 0
		}
		for idx, cell := range cells {
			if 8+(count+1)*2+len(cell) > contentPos && count > 0 {
				flushLeaf(uint64(idx))
			}
			contentPos -= len(cell)
			copy(cur[contentPos:], cell)
			binary.BigEndian.PutUint16(cur[8+count*2:8+count*2+2], uint16(contentPos))
			count++
		}
		flushLeaf(uint64(len(cells)))
		if len(leafPageNos) == 1 {
			return leafPageNos[0]
		}
		root := make([]byte, pageSize)
		root[0] = 0x05
		rcPos := pageSize
		ic := len(leafPageNos) - 1
		binary.BigEndian.PutUint16(root[3:5], uint16(ic))
		binary.BigEndian.PutUint32(root[8:12], leafPageNos[ic])
		for i := 0; i < ic; i++ {
			var cell bytes.Buffer
			var b4 [4]byte
			binary.BigEndian.PutUint32(b4[:], leafPageNos[i])
			cell.Write(b4[:])
			cell.Write(encodeSQLiteVarint(leafMaxRowIDs[i]))
			raw := cell.Bytes()
			rcPos -= len(raw)
			copy(root[rcPos:], raw)
			binary.BigEndian.PutUint16(root[12+i*2:12+i*2+2], uint16(rcPos))
		}
		binary.BigEndian.PutUint16(root[5:7], uint16(rcPos))
		rootNo := uint32(len(pages) + 1)
		pages = append(pages, root)
		return rootNo
	}

	makeLeafCell := func(rowID uint64, payload []byte) []byte {
		const x = pageSize - 35
		const m = ((pageSize-12)*32/255) - 23
		total := len(payload)
		local := total
		if total > x {
			k := m + ((total - m) % (pageSize - 4))
			if k <= x {
				local = k
			} else {
				local = m
			}
		}
		var buf bytes.Buffer
		buf.Write(encodeSQLiteVarint(uint64(total)))
		buf.Write(encodeSQLiteVarint(rowID))
		buf.Write(payload[:local])
		if total > local {
			ov := allocOverflow(payload[local:])
			var b4 [4]byte
			binary.BigEndian.PutUint32(b4[:], ov)
			buf.Write(b4[:])
		}
		return buf.Bytes()
	}

	var schemaCells [][]byte
	for idx, tbl := range db.tables {
		var tableCells [][]byte
		cols, err := parseSQLiteCreateTableColumns(tbl.sql)
		if err != nil {
			return err
		}
		for rIdx, row := range tbl.rows {
			rowID := uint64(rIdx + 1)
			encodedRow := make([]any, len(row))
			copy(encodedRow, row)
			for cIdx, col := range cols {
				if col.isRowIDAlias && cIdx < len(encodedRow) {
					switch v := encodedRow[cIdx].(type) {
					case int:
						rowID = uint64(v)
						encodedRow[cIdx] = nil
					case int64:
						rowID = uint64(v)
						encodedRow[cIdx] = nil
					}
				}
			}
			payload := encodeSQLiteRecord(encodedRow)
			tableCells = append(tableCells, makeLeafCell(rowID, payload))
		}
		rootNo := buildLeafOrTree(tableCells)
		schemaPayload := encodeSQLiteRecord([]any{"table", tbl.name, tbl.name, int64(rootNo), tbl.sql})
		schemaCells = append(schemaCells, makeLeafCell(uint64(idx+1), schemaPayload))
	}

	// Populate page 1 header + sqlite_schema leaf at offset 100.
	p1 := pages[0]
	copy(p1[0:16], sqliteMagicHeader)
	binary.BigEndian.PutUint16(p1[16:18], pageSize)
	p1[18], p1[19] = 1, 1
	binary.BigEndian.PutUint32(p1[28:32], uint32(len(pages)))
	binary.BigEndian.PutUint32(p1[40:44], 1)
	binary.BigEndian.PutUint32(p1[44:48], 4)
	p1[100] = 0x0d
	pos := pageSize
	for i, cell := range schemaCells {
		pos -= len(cell)
		copy(p1[pos:], cell)
		binary.BigEndian.PutUint16(p1[108+i*2:108+i*2+2], uint16(pos))
	}
	binary.BigEndian.PutUint16(p1[103:105], uint16(len(schemaCells)))
	binary.BigEndian.PutUint16(p1[105:107], uint16(pos))

	if viaWALOnly || (db.wal && fileExists(db.path)) {
		return writeSQLiteWALFile(db.path+"-wal", pageSize, pages)
	}
	var out bytes.Buffer
	for _, pg := range pages {
		out.Write(pg)
	}
	if err := os.WriteFile(db.path, out.Bytes(), 0600); err != nil {
		return err
	}
	if db.wal {
		return writeSQLiteWALFile(db.path+"-wal", pageSize, pages)
	}
	return nil
}

func fileExists(path string) bool {
	_, err := os.Lstat(path)
	return err == nil
}

func writeSQLiteWALFile(walPath string, pageSize int, pages [][]byte) error {
	var wal bytes.Buffer
	hdr := make([]byte, 32)
	binary.BigEndian.PutUint32(hdr[0:4], 0x377f0682)
	binary.BigEndian.PutUint32(hdr[4:8], 3007000)
	binary.BigEndian.PutUint32(hdr[8:12], uint32(pageSize))
	binary.BigEndian.PutUint32(hdr[16:20], 0x11223344)
	binary.BigEndian.PutUint32(hdr[20:24], 0x55667788)
	s0, s1 := sqliteWALChecksum(hdr[0:24], 0, 0, true)
	binary.BigEndian.PutUint32(hdr[24:28], s0)
	binary.BigEndian.PutUint32(hdr[28:32], s1)
	wal.Write(hdr)
	for i, pg := range pages {
		fhdr := make([]byte, 24)
		binary.BigEndian.PutUint32(fhdr[0:4], uint32(i+1))
		if i == len(pages)-1 {
			binary.BigEndian.PutUint32(fhdr[4:8], uint32(len(pages)))
		}
		copy(fhdr[8:16], hdr[16:24])
		s0, s1 = sqliteWALChecksum(fhdr[0:8], s0, s1, true)
		s0, s1 = sqliteWALChecksum(pg, s0, s1, true)
		binary.BigEndian.PutUint32(fhdr[16:20], s0)
		binary.BigEndian.PutUint32(fhdr[20:24], s1)
		wal.Write(fhdr)
		wal.Write(pg)
	}
	return os.WriteFile(walPath, wal.Bytes(), 0600)
}

func encodeSQLiteVarint(v uint64) []byte {
	if v <= 0x7f {
		return []byte{byte(v)}
	}
	var rev [9]byte
	n := 0
	if v > 0x00ffffffffffffff {
		rev[0] = byte(v)
		v >>= 8
		n = 1
		for i := 0; i < 8; i++ {
			rev[n] = byte(v&0x7f) | 0x80
			v >>= 7
			n++
		}
	} else {
		rev[0] = byte(v & 0x7f)
		v >>= 7
		n = 1
		for v > 0 {
			rev[n] = byte(v&0x7f) | 0x80
			v >>= 7
			n++
		}
	}
	out := make([]byte, n)
	for i := 0; i < n; i++ {
		out[i] = rev[n-1-i]
	}
	return out
}

func encodeSQLiteRecord(values []any) []byte {
	var serials [][]byte
	var body bytes.Buffer
	for _, val := range values {
		switch v := val.(type) {
		case nil:
			serials = append(serials, encodeSQLiteVarint(0))
		case int:
			encodeIntField(&serials, &body, int64(v))
		case int64:
			encodeIntField(&serials, &body, v)
		case string:
			b := []byte(v)
			serials = append(serials, encodeSQLiteVarint(uint64(len(b)*2+13)))
			body.Write(b)
		case []byte:
			serials = append(serials, encodeSQLiteVarint(uint64(len(v)*2+12)))
			body.Write(v)
		default:
			panic(fmt.Sprintf("unsupported fixture sqlite type %T", val))
		}
	}
	serBytes := bytes.Join(serials, nil)
	hdrLen := len(serBytes) + 1
	if len(encodeSQLiteVarint(uint64(hdrLen))) > 1 {
		hdrLen = len(serBytes) + len(encodeSQLiteVarint(uint64(len(serBytes)+2)))
	}
	var out bytes.Buffer
	out.Write(encodeSQLiteVarint(uint64(hdrLen)))
	out.Write(serBytes)
	out.Write(body.Bytes())
	return out.Bytes()
}

func encodeIntField(serials *[][]byte, body *bytes.Buffer, v int64) {
	if v == 0 {
		*serials = append(*serials, encodeSQLiteVarint(8))
		return
	}
	if v == 1 {
		*serials = append(*serials, encodeSQLiteVarint(9))
		return
	}
	if v >= -128 && v <= 127 {
		*serials = append(*serials, encodeSQLiteVarint(1))
		body.WriteByte(byte(v))
		return
	}
	if v >= -32768 && v <= 32767 {
		*serials = append(*serials, encodeSQLiteVarint(2))
		var b [2]byte
		binary.BigEndian.PutUint16(b[:], uint16(v))
		body.Write(b[:])
		return
	}
	if v >= -2147483648 && v <= 2147483647 {
		*serials = append(*serials, encodeSQLiteVarint(4))
		var b [4]byte
		binary.BigEndian.PutUint32(b[:], uint32(v))
		body.Write(b[:])
		return
	}
	*serials = append(*serials, encodeSQLiteVarint(6))
	var b [8]byte
	binary.BigEndian.PutUint64(b[:], uint64(v))
	body.Write(b[:])
}

func TestPureGoSQLiteReaderMatchesSystemSQLiteCLIWithWALAndOverflow(t *testing.T) {
	cli, err := exec.LookPath("sqlite3")
	if err != nil {
		t.Skip("system sqlite3 CLI unavailable; pure-Go fixture tests still cover B-tree/WAL/overflow")
	}
	dir := t.TempDir()
	dbPath := filepath.Join(dir, "cli.db")
	large := strings.Repeat("Z", 20000)
	script := fmt.Sprintf(`
PRAGMA page_size=4096;
PRAGMA journal_mode=WAL;
PRAGMA wal_autocheckpoint=0;
CREATE TABLE ItemTable (key TEXT PRIMARY KEY, value BLOB);
INSERT INTO ItemTable VALUES ('k1', 'initial');
INSERT INTO ItemTable VALUES ('big', '%s');
UPDATE ItemTable SET value='updated-in-wal' WHERE key='k1';
`, large)
	cmd := exec.Command(cli, dbPath)
	cmd.Stdin = strings.NewReader(script)
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("sqlite3 failed: %v %s", err, out)
	}
	snap, err := openSQLiteSnapshot(dbPath)
	if err != nil {
		t.Fatalf("openSQLiteSnapshot failed on real sqlite3 WAL DB: %v", err)
	}
	defer snap.close()
	got := map[string]string{}
	if err := snap.scanTable("ItemTable", 0, func(row map[string]sqliteValue) (bool, error) {
		k, _ := row["key"].text()
		v, _ := row["value"].blobOrTextBytes()
		got[k] = string(v)
		return true, nil
	}); err != nil {
		t.Fatal(err)
	}
	if got["k1"] != "updated-in-wal" || got["big"] != large {
		t.Fatalf("unexpected WAL/overflow values: k1=%q len(big)=%d", got["k1"], len(got["big"]))
	}
	// Oversized unrelated row (>1 MiB) must be skipped by scanTableByTextKey without failing lookup.
	huge := strings.Repeat("H", (1<<20)+(128<<10))
	insertCmd := exec.Command(cli, dbPath)
	insertCmd.Stdin = strings.NewReader(fmt.Sprintf("INSERT INTO ItemTable VALUES ('unrelated.huge', '%s');\n", huge))
	if out, err := insertCmd.CombinedOutput(); err != nil {
		t.Fatalf("insert huge row failed: %v %s", err, out)
	}
	snap2, err := openSQLiteSnapshot(dbPath)
	if err != nil {
		t.Fatalf("openSQLiteSnapshot failed with huge row: %v", err)
	}
	defer snap2.close()
	var foundVal string
	if err := snap2.scanTableByTextKey("ItemTable", "key", "k1", func(row map[string]sqliteValue) (bool, error) {
		b, _ := row["value"].blobOrTextBytes()
		foundVal = string(b)
		return true, nil
	}); err != nil || foundVal != "updated-in-wal" {
		t.Fatalf("scanTableByTextKey failed with huge unrelated row: val=%q err=%v", foundVal, err)
	}
	if err := snap2.verifyStable(); err != nil {
		t.Fatalf("verifyStable failed on unchanged DB: %v", err)
	}
	// Active rollback journal must fail closed.
	journal := dbPath + "-journal"
	if err := os.WriteFile(journal, []byte("journal"), 0600); err != nil {
		t.Fatal(err)
	}
	defer os.Remove(journal)
	if _, err := openSQLiteSnapshot(dbPath); err == nil {
		t.Fatal("accepted database with active rollback journal")
	}
}
