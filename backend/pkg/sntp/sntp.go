// Package sntp reads the current time from an NTP server with a single SNTP request (RFC 4330).
package sntp

import (
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"net"
	"time"
)

const (
	packetSize      = 48
	clientRequest   = 0x23 // version 4, client mode
	serverMode      = 4
	unsynchronized  = 3 // leap indicator of a server whose own clock is not set
	maxStratum      = 15
	originateOffset = 24
	transmitOffset  = 40
	ntpToUnix       = 2208988800
)

// Query returns the time of server, which is a host name or address, with half the round trip added.
// It does not depend on the local clock being right.
func Query(ctx context.Context, server string, timeout time.Duration) (time.Time, error) {
	dialer := net.Dialer{Timeout: timeout}
	conn, err := dialer.DialContext(ctx, "udp", net.JoinHostPort(server, "123"))
	if err != nil {
		return time.Time{}, fmt.Errorf("sntp: failed to reach %s: %w", server, err)
	}
	defer func() { _ = conn.Close() }()
	stop := context.AfterFunc(ctx, func() { _ = conn.Close() })
	defer stop()

	if deadline, ok := ctx.Deadline(); ok {
		timeout = min(timeout, time.Until(deadline))
	}
	return exchange(conn, timeout)
}

func exchange(conn net.Conn, timeout time.Duration) (time.Time, error) {
	request := make([]byte, packetSize)
	request[0] = clientRequest
	sent := time.Now()
	// The server echoes this back, which ties the reply to this request.
	cookie := uint64(sent.UnixNano())
	binary.BigEndian.PutUint64(request[transmitOffset:], cookie)

	if err := conn.SetDeadline(sent.Add(timeout)); err != nil {
		return time.Time{}, fmt.Errorf("sntp: failed to set the deadline: %w", err)
	}
	if _, err := conn.Write(request); err != nil {
		return time.Time{}, fmt.Errorf("sntp: failed to send the request: %w", err)
	}
	reply := make([]byte, packetSize)
	n, err := conn.Read(reply)
	if err != nil {
		return time.Time{}, fmt.Errorf("sntp: no reply: %w", err)
	}
	roundTrip := time.Since(sent)

	stratum := reply[1]
	transmit := binary.BigEndian.Uint64(reply[transmitOffset:])
	if n < packetSize || reply[0]&0x07 != serverMode || reply[0]>>6 == unsynchronized || stratum == 0 || stratum > maxStratum ||
		binary.BigEndian.Uint64(reply[originateOffset:]) != cookie || transmit == 0 {
		return time.Time{}, errors.New("sntp: unusable reply")
	}

	seconds := int64(transmit >> 32)
	if seconds < 1<<31 {
		seconds += 1 << 32 // the NTP seconds counter wraps in 2036
	}
	nanos := (int64(transmit&0xffffffff) * int64(time.Second)) >> 32
	return time.Unix(seconds-ntpToUnix, nanos).Add(roundTrip / 2), nil
}
