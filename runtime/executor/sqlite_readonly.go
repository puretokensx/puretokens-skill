package main

import (
	"bytes"
	"encoding/binary"
	"errors"
	"math"
	"os"
	"strings"
)

// Minimal, memory-safe, read-only SQLite 3 + committed WAL B-tree reader for
// the bounded local host credential stores (TRAE ItemTable and Octop
// settings/providers). Eliminates the multi-megabyte C-transpiled SQLite engine
// and never opens write handles, executes SQL triggers/views or creates files.

const (
	sqliteMagicHeader    = "SQLite format 3\x00"
	sqliteMaxWALBytes    = 64 << 20
	sqliteMaxCellPayload = maxConfigBytes + (64 << 10)
	sqliteMaxTreeDepth   = 16
	sqliteMaxTableRows   = 200000
	sqliteMaxCachedPages = 512
)

var errSQLiteFormat = errors.New("unsupported or corrupt sqlite database")

type sqliteValueKind uint8

const (
	sqliteNull sqliteValueKind = iota
	sqliteInt
	sqliteFloat
	sqliteText
	sqliteBlob
)

type sqliteValue struct {
	kind  sqliteValueKind
	i64   int64
	f64   float64
	bytes []byte
}

func (v sqliteValue) isNull() bool { return v.kind == sqliteNull }

func (v sqliteValue) text() (string, bool) {
	if v.kind == sqliteText {
		return string(v.bytes), true
	}
	return "", false
}

func (v sqliteValue) blobOrTextBytes() ([]byte, bool) {
	if v.kind == sqliteText || v.kind == sqliteBlob {
		out := make([]byte, len(v.bytes))
		copy(out, v.bytes)
		return out, true
	}
	return nil, false
}

func (v sqliteValue) integer() (int64, bool) {
	if v.kind == sqliteInt {
		return v.i64, true
	}
	return 0, false
}

type sqliteColumn struct {
	name         string
	isRowIDAlias bool
}

type sqliteTableSchema struct {
	name     string
	rootPage uint32
	sql      string
	columns  []sqliteColumn
}

type sqliteSnapshot struct {
	dbPath     string
	dbFile     *os.File
	dbFileSize int64
	dbModTime  int64
	walPath    string
	walExists  bool
	walSize    int64
	walModTime int64
	walSalt    []byte
	pageSize   int
	usableSize int
	pageCount  uint32
	pageCache  map[uint32][]byte
	walPages   map[uint32][]byte
	tables     map[string]sqliteTableSchema
}

func checkNoActiveRollbackJournal(dbPath string) error {
	info, err := os.Lstat(dbPath + "-journal")
	if os.IsNotExist(err) {
		return nil
	}
	if err != nil || !info.Mode().IsRegular() || info.Size() > 0 {
		return errSQLiteFormat
	}
	return nil
}

func validateSQLiteHeaderUTF8(hdr []byte) error {
	if len(hdr) < 100 || string(hdr[:16]) != sqliteMagicHeader {
		return errSQLiteFormat
	}
	// Bytes 56..60: database text encoding (1 = UTF-8; 0 = unset/UTF-8; 2/3 = UTF-16).
	enc := binary.BigEndian.Uint32(hdr[56:60])
	if enc != 0 && enc != 1 {
		return errSQLiteFormat
	}
	return nil
}

func openSQLiteSnapshot(path string) (*sqliteSnapshot, error) {
	if err := checkNoActiveRollbackJournal(path); err != nil {
		return nil, err
	}
	info, err := os.Lstat(path)
	if err != nil || !info.Mode().IsRegular() || info.Size() < 100 {
		return nil, errSQLiteFormat
	}
	f, err := os.Open(path)
	if err != nil {
		return nil, errSQLiteFormat
	}
	var hdr [100]byte
	if _, err := f.ReadAt(hdr[:], 0); err != nil {
		f.Close()
		return nil, errSQLiteFormat
	}
	if err := validateSQLiteHeaderUTF8(hdr[:]); err != nil {
		f.Close()
		return nil, errSQLiteFormat
	}
	rawPageSize := int(binary.BigEndian.Uint16(hdr[16:18]))
	if rawPageSize == 1 {
		rawPageSize = 65536
	}
	if rawPageSize < 512 || rawPageSize > 65536 || (rawPageSize&(rawPageSize-1)) != 0 {
		f.Close()
		return nil, errSQLiteFormat
	}
	reserved := int(hdr[20])
	usable := rawPageSize - reserved
	if usable < 480 || info.Size()%int64(rawPageSize) != 0 {
		f.Close()
		return nil, errSQLiteFormat
	}
	filePages := uint32(info.Size() / int64(rawPageSize))
	headerPages := binary.BigEndian.Uint32(hdr[28:32])
	pageCount := filePages
	if headerPages > 0 && headerPages <= filePages {
		pageCount = headerPages
	}
	snap := &sqliteSnapshot{
		dbPath:     path,
		dbFile:     f,
		dbFileSize: info.Size(),
		dbModTime:  info.ModTime().UnixNano(),
		walPath:    path + "-wal",
		pageSize:   rawPageSize,
		usableSize: usable,
		pageCount:  pageCount,
		pageCache:  make(map[uint32][]byte),
		tables:     make(map[string]sqliteTableSchema),
	}
	if err := snap.applyCommittedWAL(snap.walPath); err != nil {
		snap.close()
		return nil, err
	}
	if snap.pageCount == 0 {
		snap.close()
		return nil, errSQLiteFormat
	}
	page1, err := snap.page(1)
	if err != nil || validateSQLiteHeaderUTF8(page1) != nil {
		snap.close()
		return nil, errSQLiteFormat
	}
	if err := snap.loadSchema(); err != nil {
		snap.close()
		return nil, err
	}
	return snap, nil
}

func sqliteWALChecksum(data []byte, s0, s1 uint32, bigEndian bool) (uint32, uint32) {
	for i := 0; i+8 <= len(data); i += 8 {
		var x0, x1 uint32
		if bigEndian {
			x0 = binary.BigEndian.Uint32(data[i : i+4])
			x1 = binary.BigEndian.Uint32(data[i+4 : i+8])
		} else {
			x0 = binary.LittleEndian.Uint32(data[i : i+4])
			x1 = binary.LittleEndian.Uint32(data[i+4 : i+8])
		}
		s0 += x0 + s1
		s1 += x1 + s0
	}
	return s0, s1
}

func (s *sqliteSnapshot) applyCommittedWAL(walPath string) error {
	info, err := os.Lstat(walPath)
	if os.IsNotExist(err) {
		return nil
	}
	if err != nil || !info.Mode().IsRegular() || info.Size() > sqliteMaxWALBytes {
		return errSQLiteFormat
	}
	if info.Size() < 32 {
		s.walExists = true
		s.walSize = info.Size()
		s.walModTime = info.ModTime().UnixNano()
		return nil
	}
	s.walExists = true
	s.walSize = info.Size()
	s.walModTime = info.ModTime().UnixNano()
	wal, err := os.ReadFile(walPath)
	if err != nil || int64(len(wal)) > sqliteMaxWALBytes {
		return errSQLiteFormat
	}
	if len(wal) < 32 {
		return nil
	}
	magic := binary.BigEndian.Uint32(wal[0:4])
	if magic != 0x377f0682 && magic != 0x377f0683 {
		return errSQLiteFormat
	}
	bigEndian := magic == 0x377f0682
	if binary.BigEndian.Uint32(wal[4:8]) != 3007000 {
		return errSQLiteFormat
	}
	walPageSize := int(binary.BigEndian.Uint32(wal[8:12]))
	if walPageSize != s.pageSize {
		return errSQLiteFormat
	}
	s0, s1 := sqliteWALChecksum(wal[0:24], 0, 0, bigEndian)
	if s0 != binary.BigEndian.Uint32(wal[24:28]) || s1 != binary.BigEndian.Uint32(wal[28:32]) {
		return nil
	}
	salt := make([]byte, 8)
	copy(salt, wal[16:24])
	s.walSalt = salt
	frameSize := 24 + s.pageSize
	pending := make(map[uint32][]byte)
	committed := make(map[uint32][]byte)
	committedCount := s.pageCount
	for offset := 32; offset+frameSize <= len(wal); offset += frameSize {
		hdr := wal[offset : offset+24]
		if !bytes.Equal(hdr[8:16], salt) {
			break
		}
		frameData := wal[offset+24 : offset+frameSize]
		s0, s1 = sqliteWALChecksum(hdr[0:8], s0, s1, bigEndian)
		s0, s1 = sqliteWALChecksum(frameData, s0, s1, bigEndian)
		if s0 != binary.BigEndian.Uint32(hdr[16:20]) || s1 != binary.BigEndian.Uint32(hdr[20:24]) {
			break
		}
		pageNo := binary.BigEndian.Uint32(hdr[0:4])
		if pageNo == 0 {
			break
		}
		commitPages := binary.BigEndian.Uint32(hdr[4:8])
		copied := make([]byte, s.pageSize)
		copy(copied, frameData)
		pending[pageNo] = copied
		if commitPages > 0 {
			for k, v := range pending {
				if k <= commitPages {
					committed[k] = v
				}
			}
			for k := range committed {
				if k > commitPages {
					delete(committed, k)
				}
			}
			committedCount = commitPages
			clear(pending)
		}
	}
	if len(committed) > 0 {
		s.walPages = committed
		s.pageCount = committedCount
	}
	return nil
}

func (s *sqliteSnapshot) page(pageNo uint32) ([]byte, error) {
	if pageNo == 0 || pageNo > s.pageCount {
		return nil, errSQLiteFormat
	}
	if walPage, ok := s.walPages[pageNo]; ok {
		return walPage, nil
	}
	if cached, ok := s.pageCache[pageNo]; ok {
		return cached, nil
	}
	start := int64(pageNo-1) * int64(s.pageSize)
	if start < 0 || start+int64(s.pageSize) > s.dbFileSize {
		return nil, errSQLiteFormat
	}
	buf := make([]byte, s.pageSize)
	if _, err := s.dbFile.ReadAt(buf, start); err != nil {
		clear(buf)
		return nil, errSQLiteFormat
	}
	if len(s.pageCache) >= sqliteMaxCachedPages {
		for k, p := range s.pageCache {
			clear(p)
			delete(s.pageCache, k)
		}
	}
	s.pageCache[pageNo] = buf
	return buf, nil
}

func (s *sqliteSnapshot) verifyStable() error {
	if err := checkNoActiveRollbackJournal(s.dbPath); err != nil {
		return err
	}
	info, err := os.Lstat(s.dbPath)
	if err != nil || !info.Mode().IsRegular() || info.Size() != s.dbFileSize || info.ModTime().UnixNano() != s.dbModTime {
		return errSQLiteFormat
	}
	walInfo, err := os.Lstat(s.walPath)
	if os.IsNotExist(err) {
		if s.walExists {
			return errSQLiteFormat
		}
		return nil
	}
	if err != nil || !walInfo.Mode().IsRegular() {
		return errSQLiteFormat
	}
	if !s.walExists || walInfo.Size() != s.walSize || walInfo.ModTime().UnixNano() != s.walModTime {
		return errSQLiteFormat
	}
	if len(s.walSalt) == 8 && walInfo.Size() >= 24 {
		wf, err := os.Open(s.walPath)
		if err != nil {
			return errSQLiteFormat
		}
		var hdr [24]byte
		_, rerr := wf.ReadAt(hdr[:], 0)
		wf.Close()
		if rerr != nil || !bytes.Equal(hdr[16:24], s.walSalt) {
			return errSQLiteFormat
		}
	}
	return nil
}

func (s *sqliteSnapshot) close() {
	for _, p := range s.walPages {
		clear(p)
	}
	for _, p := range s.pageCache {
		clear(p)
	}
	clear(s.walSalt)
	if s.dbFile != nil {
		s.dbFile.Close()
		s.dbFile = nil
	}
}

func (s *sqliteSnapshot) loadSchema() error {
	rows := 0
	return s.scanTableBTree(1, 0, make(map[uint32]bool), func(_ int64, values []sqliteValue) (bool, error) {
		rows++
		if rows > sqliteMaxTableRows {
			return false, errSQLiteFormat
		}
		if len(values) < 5 {
			return true, nil
		}
		kind, ok1 := values[0].text()
		name, ok2 := values[1].text()
		rootPage, ok3 := values[3].integer()
		sqlText, _ := values[4].text()
		if !ok1 || !ok2 || kind != "table" || !ok3 || rootPage <= 0 || len(sqlText) > 16384 {
			return true, nil
		}
		trimmed := strings.TrimSpace(sqlText)
		if !strings.HasPrefix(strings.ToUpper(trimmed), "CREATE TABLE") {
			return true, nil
		}
		cols, err := parseSQLiteCreateTableColumns(trimmed)
		if err != nil {
			return false, err
		}
		s.tables[name] = sqliteTableSchema{
			name:     name,
			rootPage: uint32(rootPage),
			sql:      trimmed,
			columns:  cols,
		}
		return true, nil
	})
}

func (s *sqliteSnapshot) table(name string) (sqliteTableSchema, bool) {
	tbl, ok := s.tables[name]
	return tbl, ok
}

type sqliteKeyFilter struct {
	colIdx int
	target string
}

func (s *sqliteSnapshot) scanTable(name string, limit int, fn func(map[string]sqliteValue) (bool, error)) error {
	return s.scanTableWithFilter(name, limit, nil, fn)
}

func (s *sqliteSnapshot) scanTableByTextKey(name, keyCol, targetKey string, fn func(map[string]sqliteValue) (bool, error)) error {
	tbl, ok := s.tables[name]
	if !ok || len(tbl.columns) == 0 {
		return errSQLiteFormat
	}
	keyIdx := -1
	wantCol := strings.ToLower(keyCol)
	for i, col := range tbl.columns {
		if col.name == wantCol {
			keyIdx = i
			break
		}
	}
	if keyIdx < 0 {
		return errSQLiteFormat
	}
	return s.scanTableWithFilter(name, 0, &sqliteKeyFilter{colIdx: keyIdx, target: targetKey}, fn)
}

func (s *sqliteSnapshot) scanTableWithFilter(name string, limit int, filter *sqliteKeyFilter, fn func(map[string]sqliteValue) (bool, error)) error {
	tbl, ok := s.tables[name]
	if !ok || len(tbl.columns) == 0 {
		return errSQLiteFormat
	}
	count := 0
	return s.scanTableBTreeFiltered(tbl.rootPage, 0, make(map[uint32]bool), filter, func(rowID int64, raw []sqliteValue) (bool, error) {
		count++
		if count > sqliteMaxTableRows {
			return false, errSQLiteFormat
		}
		row := make(map[string]sqliteValue, len(tbl.columns))
		for idx, col := range tbl.columns {
			var val sqliteValue
			if idx < len(raw) {
				val = raw[idx]
			}
			if col.isRowIDAlias && val.isNull() {
				val = sqliteValue{kind: sqliteInt, i64: rowID}
			}
			row[col.name] = val
		}
		cont, err := fn(row)
		if err != nil || !cont {
			return false, err
		}
		if limit > 0 && count >= limit {
			return false, nil
		}
		return true, nil
	})
}

func (s *sqliteSnapshot) scanTableBTree(pageNo uint32, depth int, visited map[uint32]bool, fn func(int64, []sqliteValue) (bool, error)) error {
	return s.scanTableBTreeFiltered(pageNo, depth, visited, nil, fn)
}

func (s *sqliteSnapshot) scanTableBTreeFiltered(pageNo uint32, depth int, visited map[uint32]bool, filter *sqliteKeyFilter, fn func(int64, []sqliteValue) (bool, error)) error {
	if depth > sqliteMaxTreeDepth || visited[pageNo] {
		return errSQLiteFormat
	}
	visited[pageNo] = true
	page, err := s.page(pageNo)
	if err != nil {
		return err
	}
	hdrOffset := 0
	if pageNo == 1 {
		hdrOffset = 100
	}
	if hdrOffset+8 > s.usableSize {
		return errSQLiteFormat
	}
	pageType := page[hdrOffset]
	cellCount := int(binary.BigEndian.Uint16(page[hdrOffset+3 : hdrOffset+5]))
	switch pageType {
	case 0x05: // Table interior B-tree page
		if hdrOffset+12+cellCount*2 > s.usableSize {
			return errSQLiteFormat
		}
		rightChild := binary.BigEndian.Uint32(page[hdrOffset+8 : hdrOffset+12])
		ptrBase := hdrOffset + 12
		for i := 0; i < cellCount; i++ {
			cellOff := int(binary.BigEndian.Uint16(page[ptrBase+i*2 : ptrBase+i*2+2]))
			if cellOff < hdrOffset+12 || cellOff+5 > s.usableSize {
				return errSQLiteFormat
			}
			leftChild := binary.BigEndian.Uint32(page[cellOff : cellOff+4])
			if _, _, ok := sqliteVarint(page[cellOff+4 : s.usableSize]); !ok {
				return errSQLiteFormat
			}
			if err := s.scanTableBTreeFiltered(leftChild, depth+1, visited, filter, fn); err != nil {
				return err
			}
		}
		return s.scanTableBTreeFiltered(rightChild, depth+1, visited, filter, fn)
	case 0x0d: // Table leaf B-tree page
		if hdrOffset+8+cellCount*2 > s.usableSize {
			return errSQLiteFormat
		}
		ptrBase := hdrOffset + 8
		for i := 0; i < cellCount; i++ {
			cellOff := int(binary.BigEndian.Uint16(page[ptrBase+i*2 : ptrBase+i*2+2]))
			if cellOff < hdrOffset+8 || cellOff >= s.usableSize {
				return errSQLiteFormat
			}
			rowID, payload, skipped, err := s.readLeafCellFiltered(page, cellOff, filter)
			if err != nil {
				return err
			}
			if skipped {
				continue
			}
			values, err := decodeSQLiteRecord(payload)
			clear(payload)
			if err != nil {
				return err
			}
			cont, err := fn(rowID, values)
			if err != nil || !cont {
				return err
			}
		}
		return nil
	default:
		return errSQLiteFormat
	}
}

func inspectLocalTextColumn(local []byte, colIdx int) (string, bool) {
	if len(local) == 0 || colIdx < 0 {
		return "", false
	}
	hdrSizeU64, pos, ok := sqliteVarint(local)
	if !ok || int(hdrSizeU64) < pos || int(hdrSizeU64) > len(local) {
		return "", false
	}
	hdrEnd := int(hdrSizeU64)
	bodyPos := hdrEnd
	for i := 0; i <= colIdx && pos < hdrEnd; i++ {
		st, n, ok := sqliteVarint(local[pos:hdrEnd])
		if !ok {
			return "", false
		}
		pos += n
		var width int
		switch {
		case st == 0 || st == 8 || st == 9:
			width = 0
		case st >= 1 && st <= 6:
			widths := [...]int{0, 1, 2, 3, 4, 6, 8}
			width = widths[st]
		case st == 7:
			width = 8
		case st >= 12 && st%2 == 0:
			width = int((st - 12) / 2)
		case st >= 13 && st%2 == 1:
			width = int((st - 13) / 2)
		default:
			return "", false
		}
		if bodyPos+width > len(local) {
			return "", false
		}
		if i == colIdx {
			if st >= 13 && st%2 == 1 {
				return string(local[bodyPos : bodyPos+width]), true
			}
			return "", true
		}
		bodyPos += width
	}
	return "", false
}

func (s *sqliteSnapshot) readLeafCellFiltered(page []byte, offset int, filter *sqliteKeyFilter) (int64, []byte, bool, error) {
	payloadSizeU64, n1, ok := sqliteVarint(page[offset:s.usableSize])
	if !ok {
		return 0, nil, false, errSQLiteFormat
	}
	pos := offset + n1
	rowIDU64, n2, ok := sqliteVarint(page[pos:s.usableSize])
	if !ok {
		return 0, nil, false, errSQLiteFormat
	}
	pos += n2
	u := s.usableSize
	x := u - 35
	m := ((u - 12) * 32 / 255) - 23
	local := int(payloadSizeU64)
	if payloadSizeU64 > uint64(x) {
		k := m + int((payloadSizeU64-uint64(m))%uint64(u-4))
		if k <= x {
			local = k
		} else {
			local = m
		}
	}
	if local < 0 || pos+local > u {
		return 0, nil, false, errSQLiteFormat
	}
	localSlice := page[pos : pos+local]
	if filter != nil {
		if text, decoded := inspectLocalTextColumn(localSlice, filter.colIdx); decoded && text != filter.target {
			return 0, nil, true, nil
		}
	}
	if payloadSizeU64 > sqliteMaxCellPayload {
		return 0, nil, false, errSQLiteFormat
	}
	total := int(payloadSizeU64)
	out := make([]byte, 0, total)
	out = append(out, localSlice...)
	if total > local {
		if pos+local+4 > u {
			return 0, nil, false, errSQLiteFormat
		}
		overflowPage := binary.BigEndian.Uint32(page[pos+local : pos+local+4])
		seenOverflow := make(map[uint32]bool)
		for len(out) < total {
			if overflowPage == 0 || seenOverflow[overflowPage] {
				return 0, nil, false, errSQLiteFormat
			}
			seenOverflow[overflowPage] = true
			ovPage, err := s.page(overflowPage)
			if err != nil {
				return 0, nil, false, errSQLiteFormat
			}
			nextPage := binary.BigEndian.Uint32(ovPage[0:4])
			chunk := u - 4
			need := total - len(out)
			if need < chunk {
				chunk = need
			}
			out = append(out, ovPage[4:4+chunk]...)
			overflowPage = nextPage
		}
	}
	return int64(rowIDU64), out, false, nil
}

func sqliteVarint(buf []byte) (uint64, int, bool) {
	var v uint64
	for i := 0; i < len(buf) && i < 9; i++ {
		b := buf[i]
		if i == 8 {
			v = (v << 8) | uint64(b)
			return v, 9, true
		}
		v = (v << 7) | uint64(b&0x7f)
		if b&0x80 == 0 {
			return v, i + 1, true
		}
	}
	return 0, 0, false
}

func decodeSQLiteRecord(payload []byte) ([]sqliteValue, error) {
	if len(payload) == 0 {
		return nil, errSQLiteFormat
	}
	hdrSizeU64, pos, ok := sqliteVarint(payload)
	if !ok || hdrSizeU64 > uint64(len(payload)) || int(hdrSizeU64) < pos {
		return nil, errSQLiteFormat
	}
	hdrEnd := int(hdrSizeU64)
	var serials []uint64
	for pos < hdrEnd {
		st, n, ok := sqliteVarint(payload[pos:hdrEnd])
		if !ok {
			return nil, errSQLiteFormat
		}
		serials = append(serials, st)
		pos += n
	}
	if pos != hdrEnd {
		return nil, errSQLiteFormat
	}
	bodyPos := hdrEnd
	values := make([]sqliteValue, len(serials))
	for i, st := range serials {
		switch {
		case st == 0:
			values[i] = sqliteValue{kind: sqliteNull}
		case st >= 1 && st <= 6:
			widths := [...]int{0, 1, 2, 3, 4, 6, 8}
			w := widths[st]
			if bodyPos+w > len(payload) {
				return nil, errSQLiteFormat
			}
			values[i] = sqliteValue{kind: sqliteInt, i64: decodeSignedBigEndian(payload[bodyPos : bodyPos+w])}
			bodyPos += w
		case st == 7:
			if bodyPos+8 > len(payload) {
				return nil, errSQLiteFormat
			}
			bits := binary.BigEndian.Uint64(payload[bodyPos : bodyPos+8])
			values[i] = sqliteValue{kind: sqliteFloat, f64: math.Float64frombits(bits)}
			bodyPos += 8
		case st == 8:
			values[i] = sqliteValue{kind: sqliteInt, i64: 0}
		case st == 9:
			values[i] = sqliteValue{kind: sqliteInt, i64: 1}
		case st >= 12 && st%2 == 0:
			n := int((st - 12) / 2)
			if bodyPos+n > len(payload) {
				return nil, errSQLiteFormat
			}
			cp := make([]byte, n)
			copy(cp, payload[bodyPos:bodyPos+n])
			values[i] = sqliteValue{kind: sqliteBlob, bytes: cp}
			bodyPos += n
		case st >= 13 && st%2 == 1:
			n := int((st - 13) / 2)
			if bodyPos+n > len(payload) {
				return nil, errSQLiteFormat
			}
			cp := make([]byte, n)
			copy(cp, payload[bodyPos:bodyPos+n])
			values[i] = sqliteValue{kind: sqliteText, bytes: cp}
			bodyPos += n
		default:
			return nil, errSQLiteFormat
		}
	}
	return values, nil
}

func decodeSignedBigEndian(b []byte) int64 {
	var u uint64
	if len(b) > 0 && b[0]&0x80 != 0 {
		u = ^uint64(0)
	}
	for _, x := range b {
		u = (u << 8) | uint64(x)
	}
	return int64(u)
}

func parseSQLiteCreateTableColumns(sqlText string) ([]sqliteColumn, error) {
	openIdx := strings.IndexByte(sqlText, '(')
	closeIdx := strings.LastIndexByte(sqlText, ')')
	if openIdx < 0 || closeIdx <= openIdx {
		return nil, errSQLiteFormat
	}
	inner := sqlText[openIdx+1 : closeIdx]
	parts := splitTopLevelSQL(inner)
	var cols []sqliteColumn
	for _, raw := range parts {
		def := strings.TrimSpace(raw)
		if def == "" {
			continue
		}
		name, rest, ok := nextSQLToken(def)
		if !ok {
			return nil, errSQLiteFormat
		}
		upperName := strings.ToUpper(name)
		if upperName == "CONSTRAINT" || upperName == "PRIMARY" || upperName == "UNIQUE" || upperName == "CHECK" || upperName == "FOREIGN" {
			continue
		}
		upperRest := strings.Join(strings.Fields(strings.ToUpper(rest)), " ")
		isRowID := strings.HasPrefix(upperRest, "INTEGER PRIMARY KEY") && !strings.HasPrefix(upperRest, "INTEGER PRIMARY KEY DESC")
		cols = append(cols, sqliteColumn{name: strings.ToLower(name), isRowIDAlias: isRowID})
	}
	if len(cols) == 0 {
		return nil, errSQLiteFormat
	}
	return cols, nil
}

func splitTopLevelSQL(s string) []string {
	var parts []string
	depth := 0
	start := 0
	var quote byte
	for i := 0; i < len(s); i++ {
		c := s[i]
		if quote != 0 {
			if c == quote {
				quote = 0
			}
			continue
		}
		switch c {
		case '\'', '"', '`':
			quote = c
		case '[':
			quote = ']'
		case '(':
			depth++
		case ')':
			if depth > 0 {
				depth--
			}
		case ',':
			if depth == 0 {
				parts = append(parts, s[start:i])
				start = i + 1
			}
		}
	}
	parts = append(parts, s[start:])
	return parts
}

func nextSQLToken(s string) (string, string, bool) {
	s = strings.TrimSpace(s)
	if s == "" {
		return "", "", false
	}
	switch s[0] {
	case '"', '`', '\'':
		q := s[0]
		end := strings.IndexByte(s[1:], q)
		if end < 0 {
			return "", "", false
		}
		return s[1 : 1+end], s[2+end:], true
	case '[':
		end := strings.IndexByte(s[1:], ']')
		if end < 0 {
			return "", "", false
		}
		return s[1 : 1+end], s[2+end:], true
	default:
		i := 0
		for i < len(s) && (s[i] == '_' || (s[i] >= 'a' && s[i] <= 'z') || (s[i] >= 'A' && s[i] <= 'Z') || (s[i] >= '0' && s[i] <= '9')) {
			i++
		}
		if i == 0 {
			return "", "", false
		}
		return s[:i], s[i:], true
	}
}
