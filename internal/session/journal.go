package session

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"os"
	"time"
)

func decodeHeader(line []byte) (Header, error) {
	var header Header
	if err := decodeStrict(line, &header); err != nil {
		return Header{}, fmt.Errorf("%w: %v", ErrCorrupt, err)
	}
	if header.Format != Format {
		return Header{}, fmt.Errorf("%w: unexpected format", ErrCorrupt)
	}
	if header.Version != Version {
		return Header{}, fmt.Errorf("%w: %d", ErrUnsupportedVersion, header.Version)
	}
	if !validID(header.ID) {
		return Header{}, fmt.Errorf("%w: header", ErrCorrupt)
	}
	if err := parseTime(header.Created); err != nil {
		return Header{}, fmt.Errorf("%w: %v", ErrCorrupt, err)
	}
	return header, nil
}

func readBoundedLine(reader *bufio.Reader, limit int) ([]byte, error) {
	var line []byte
	for {
		chunk, err := reader.ReadSlice('\n')
		if len(line)+len(chunk) > limit+1 {
			return nil, ErrRecordTooLarge
		}
		line = append(line, chunk...)
		switch err {
		case nil:
			return line, nil
		case bufio.ErrBufferFull:
			continue
		case io.EOF:
			if len(line) == 0 {
				return nil, io.EOF
			}
			return nil, ErrTruncated
		default:
			return nil, err
		}
	}
}

func decodeRecord(line []byte, expectedSeq uint64, expectedPrev string) (Record, error) {
	var record Record
	if err := decodeStrict(line, &record); err != nil {
		return Record{}, fmt.Errorf("%w: record %d: %v", ErrCorrupt, expectedSeq, err)
	}
	if record.Seq != expectedSeq || record.Prev != expectedPrev {
		return Record{}, fmt.Errorf("%w: sequence or chain mismatch at record %d", ErrCorrupt, expectedSeq)
	}
	if err := parseTime(record.Time); err != nil {
		return Record{}, fmt.Errorf("%w: record %d: %v", ErrCorrupt, expectedSeq, err)
	}
	if record.Type != "turn" && record.Type != "compact" && record.Type != "retained" {
		return Record{}, fmt.Errorf("%w: record %d: unknown type", ErrCorrupt, expectedSeq)
	}
	if len(record.Data) == 0 || record.Data[0] != '{' {
		return Record{}, fmt.Errorf("%w: record %d: invalid data", ErrCorrupt, expectedSeq)
	}
	want := recordChecksum(record.Seq, record.Prev, record.Type, record.Time, record.Data)
	if record.Checksum != want {
		return Record{}, fmt.Errorf("%w: record %d: checksum mismatch", ErrCorrupt, expectedSeq)
	}
	if err := decodePayload(record.Type, record.Data); err != nil {
		return Record{}, fmt.Errorf("%w: record %d: %v", ErrCorrupt, expectedSeq, err)
	}
	return record, nil
}

func readJournalFile(path string) (Journal, error) {
	file, err := os.Open(path)
	if err != nil {
		return Journal{}, err
	}
	defer file.Close()
	reader := bufio.NewReaderSize(file, 4096)
	headerLine, err := readBoundedLine(reader, MaxRecordBytes)
	if err != nil {
		if errors.Is(err, io.EOF) {
			return Journal{}, fmt.Errorf("%w: missing header", ErrCorrupt)
		}
		return Journal{}, err
	}
	if len(headerLine) == 0 || headerLine[len(headerLine)-1] != '\n' {
		return Journal{}, fmt.Errorf("%w: incomplete header", ErrTruncated)
	}
	headerBytes := headerLine[:len(headerLine)-1]
	header, err := decodeHeader(headerBytes)
	if err != nil {
		return Journal{}, err
	}
	journal := Journal{Header: header, HeaderHash: hashBytes(headerBytes)}
	prev := journal.HeaderHash
	var seq uint64
	for {
		line, err := readBoundedLine(reader, MaxRecordBytes)
		if errors.Is(err, io.EOF) {
			return journal, nil
		}
		if err != nil {
			return Journal{}, err
		}
		if len(line) == 0 || line[len(line)-1] != '\n' {
			return Journal{}, fmt.Errorf("%w: incomplete record", ErrTruncated)
		}
		raw := line[:len(line)-1]
		record, err := decodeRecord(raw, seq+1, prev)
		if err != nil {
			return Journal{}, err
		}
		journal.Records = append(journal.Records, record)
		seq = record.Seq
		prev = record.Checksum
	}
}

func readHeaderFile(path string) (Header, error) {
	file, err := os.Open(path)
	if err != nil {
		return Header{}, err
	}
	defer file.Close()
	reader := bufio.NewReaderSize(file, 4096)
	line, err := readBoundedLine(reader, MaxRecordBytes)
	if err != nil {
		return Header{}, err
	}
	if len(line) == 0 || line[len(line)-1] != '\n' {
		return Header{}, fmt.Errorf("%w: incomplete header", ErrTruncated)
	}
	return decodeHeader(line[:len(line)-1])
}

func formatTime(now func() time.Time) string {
	if now == nil {
		now = time.Now
	}
	return now().UTC().Format(time.RFC3339Nano)
}
