package core

import (
	"crypto/rand"
	"encoding/binary"
	"net/http"
	"strconv"
	"time"
)

func newHongguoDeviceID() string {
	var random [8]byte
	if _, err := rand.Read(random[:]); err != nil {
		return strconv.FormatInt(time.Now().UnixNano(), 10)
	}
	return strconv.FormatUint(1_000_000_000_000_000_000+binary.BigEndian.Uint64(random[:])%8_000_000_000_000_000_000, 10)
}

func signHongguoRequest(request *http.Request, body []byte, now time.Time) {
	nonce, err := newHongguoCommentNonce()
	if err != nil {
		binary.LittleEndian.PutUint64(nonce[:8], uint64(now.UnixNano()))
		nonce[8] = byte(now.Unix())
		nonce[9] = byte(now.Unix() >> 8)
		nonce[10] = byte(now.Unix() >> 16)
	}
	query := request.URL.Query()
	appID := firstNonEmpty(query.Get("aid"), "8662")
	version := firstNonEmpty(query.Get("version_name"), "7.3.5.32")
	signHongguoWithParams(request, body, nonce, now, appID, version, false)
}
